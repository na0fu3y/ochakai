package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/llm"
	"github.com/na0fu3y/ochakai/internal/service"
)

// scripted answers each Generate with the next turn it was given, and
// records the requests it saw.
type scripted struct {
	turns []*llm.Turn
	seen  []llm.Request
}

func (s *scripted) Name() string { return "scripted" }

func (s *scripted) Generate(_ context.Context, req llm.Request) (*llm.Turn, error) {
	s.seen = append(s.seen, req)
	if len(s.turns) == 0 {
		return nil, errors.New("script ran out")
	}
	t := s.turns[0]
	s.turns = s.turns[1:]
	return t, nil
}

func text(s string) *llm.Turn {
	return &llm.Turn{Content: llm.Content{Role: "model", Parts: []llm.Part{{Text: s}}}}
}

func call(name string, a map[string]any) *llm.Turn {
	return &llm.Turn{Content: llm.Content{Role: "model", Parts: []llm.Part{
		{FunctionCall: &llm.FunctionCall{Name: name, Args: a}}}}}
}

func TestADeploymentWithoutAModelSaysSo(t *testing.T) {
	_, err := Run(context.Background(), &service.Service{}, []Message{{Role: "user", Text: "hi"}}, false)
	var unsupported *service.UnsupportedError
	if !errors.As(err, &unsupported) || !strings.Contains(err.Error(), "OCHAKAI_AGENT") {
		t.Errorf("err = %v, want the unsupported error naming OCHAKAI_AGENT", err)
	}
}

func TestMessagesAreChecked(t *testing.T) {
	svc := &service.Service{Model: &scripted{}}
	for name, msgs := range map[string][]Message{
		"empty":      nil,
		"bad role":   {{Role: "system", Text: "x"}},
		"blank text": {{Role: "user", Text: "  "}},
		"agent last": {{Role: "user", Text: "q"}, {Role: "agent", Text: "a"}},
		"too long":   {{Role: "user", Text: strings.Repeat("あ", maxTextBytes)}},
		"too many":   make([]Message, maxMessages+1),
	} {
		_, err := Run(context.Background(), svc, msgs, false)
		if _, ok := errors.AsType[*service.InvalidInputError](err); !ok {
			t.Errorf("%s: err = %v, want invalid input", name, err)
		}
	}
}

func TestTheConversationReachesTheModelWithItsRoles(t *testing.T) {
	m := &scripted{turns: []*llm.Turn{text("答え")}}
	ans, err := Run(context.Background(), &service.Service{Model: m}, []Message{
		{Role: "user", Text: "売上は?"}, {Role: "agent", Text: "どの期間?"}, {Role: "user", Text: "先月"},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Text != "答え" || len(ans.Read) != 0 {
		t.Errorf("answer = %+v", ans)
	}
	got := m.seen[0].Contents
	if len(got) != 3 || got[0].Role != "user" || got[1].Role != "model" || got[2].Role != "user" {
		t.Errorf("roles = %+v", got)
	}
	if m.seen[0].System == "" || len(m.seen[0].Tools) == 0 {
		t.Error("the model was not handed the system instruction and the tools")
	}
}

// A tool the model misnames is an answer it can recover from, not the end
// of the turn; the answer goes back as a function response.
func TestAToolFailureGoesBackToTheModel(t *testing.T) {
	m := &scripted{turns: []*llm.Turn{call("drop_table", nil), call("search_concepts", map[string]any{}), text("ok")}}
	if _, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{`no tool named "drop_table"`, "needs a query"} {
		last := m.seen[i+1].Contents[len(m.seen[i+1].Contents)-1]
		resp := last.Parts[0].FunctionResponse
		if last.Role != "user" || resp == nil || !strings.Contains(resp.Response["error"].(string), want) {
			t.Errorf("round %d: handed back %+v, want an error containing %q", i+1, last, want)
		}
	}
}

// The reads write nothing: the agent's one write is write_draft, kept
// apart so a deployment that writes nothing can leave it out (design doc
// 0142 §3, §5).
func TestNoReadWrites(t *testing.T) {
	for _, tl := range tools {
		for _, verb := range []string{"put", "write", "delete", "verify", "reject", "report", "move"} {
			if strings.Contains(tl.Name, verb) {
				t.Errorf("tool %s looks like a write", tl.Name)
			}
		}
	}
}

func TestALoopingModelIsStopped(t *testing.T) {
	turns := make([]*llm.Turn, maxRounds+1)
	for i := range turns {
		turns[i] = call("no_such_tool", nil)
	}
	_, err := Run(context.Background(), &service.Service{Model: &scripted{turns: turns}}, []Message{{Role: "user", Text: "q"}}, false)
	if err == nil || !strings.Contains(err.Error(), "rounds") {
		t.Errorf("err = %v, want the round limit", err)
	}
}

func TestCutKeepsCharactersWhole(t *testing.T) {
	if got := cut("あいう", 4); got != "あ" {
		t.Errorf("cut = %q", got)
	}
}

// A wide table cut to fit still carries who confirmed it and what links
// at it, ends on a whole row, and says that it was cut — the model that
// saw only the first columns used to write joins on the ones it guessed.
func TestAWideConceptIsCutAtALineAndSaysSo(t *testing.T) {
	var doc strings.Builder
	doc.WriteString("---\ntype: BigQuery Table\n---\n\n| Column | Type |\n|---|---|\n")
	for i := range 2000 {
		fmt.Fprintf(&doc, "| `col_%04d` | STRING |\n", i)
	}
	v := domain.View{ID: "tables/shop/wide", Document: doc.String(),
		LinkedFrom: []domain.Backlink{{ID: "insights/wide-joins"}}}
	out, whole := fitView(v)
	if whole {
		t.Fatal("a 2,000-column table fit whole")
	}
	b, _ := json.Marshal(out)
	if len(b) > maxResultBytes {
		t.Errorf("the fitted view is %d bytes, over %d", len(b), maxResultBytes)
	}
	m := out.(map[string]any)
	got := m["concept"].(domain.View)
	if !strings.HasSuffix(got.Document, "|\n") || m["shown_bytes"] != len(got.Document) || m["total_bytes"] != len(v.Document) {
		t.Errorf("cut mid-line or miscounted: shown %v of %v, ends %q", m["shown_bytes"], m["total_bytes"], got.Document[max(0, len(got.Document)-20):])
	}
	if len(got.LinkedFrom) != 1 || !strings.Contains(m["note"].(string), "INFORMATION_SCHEMA") {
		t.Errorf("lost linked_from or the note: %+v", m)
	}

	small := domain.View{ID: "tables/shop/orders", Document: "---\ntype: BigQuery Table\n---\n"}
	if out, whole := fitView(small); !whole || out.(domain.View).Document != small.Document {
		t.Errorf("a short concept was not handed back whole: %+v", out)
	}
}

func TestARevisionMayNotDropAColumn(t *testing.T) {
	cur := "Projected.\n\n| Column | Type |\n|---|---|\n| `id` | INT64 |\n| `user_id` | STRING |\n"
	kept := "# 注意\n\nuser_id は STRING。\n\n| Column | Type |\n|:--|:--|\n| `id` | INT64 |\n|  `user_id` | STRING |  \n"
	if lost := droppedRows(cur, kept); len(lost) != 0 {
		t.Errorf("a revision that keeps every row lost %v", lost)
	}
	abridged := "| Column | Type |\n|---|---|\n| `id` | INT64 |\n| … | |\n"
	if lost := droppedRows(cur, abridged); len(lost) != 1 || !strings.Contains(lost[0], "user_id") {
		t.Errorf("lost = %v, want the user_id row", lost)
	}
}

// A proposal ends the turn and comes back as one: the server runs
// nothing, the person decides (design doc 0142 §4). No OAuth client is
// configured here — that is what lets the team web UI run a proposal,
// not what lets the agent make one.
func TestAProposalEndsTheTurn(t *testing.T) {
	svc := &service.Service{}
	m := &scripted{turns: []*llm.Turn{call("propose_sql", map[string]any{"query": "SELECT 1", "purpose": "確かめる"})}}
	svc.Model = m
	ans, err := Run(context.Background(), svc, []Message{{Role: "user", Text: "q"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if ans.SQL == nil || ans.SQL.Query != "SELECT 1" || ans.Text != "確かめる" {
		t.Errorf("answer = %+v", ans)
	}
	if !strings.Contains(m.seen[0].System, "propose_sql") {
		t.Error("the model was not told it may propose SQL")
	}
}

// A read-only deployment answers but does not write (design doc 0142 §5):
// the model is not offered the tool, and is told to put the text in the
// answer instead.
func TestAReadOnlyDeploymentOffersNoWrite(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		m := &scripted{turns: []*llm.Turn{text("ok")}}
		svc := &service.Service{Model: m, Config: &config.Config{ReadOnly: readOnly}}
		if _, err := Run(context.Background(), svc, []Message{{Role: "user", Text: "q"}}, false); err != nil {
			t.Fatal(err)
		}
		offered := slices.ContainsFunc(m.seen[0].Tools, func(tl llm.Tool) bool { return tl.Name == writeDraft.Name })
		if offered == readOnly {
			t.Errorf("read-only %v: write_draft offered = %v", readOnly, offered)
		}
		if told := strings.Contains(m.seen[0].System, "このデプロイではできない"); told != readOnly {
			t.Errorf("read-only %v: told it cannot write = %v", readOnly, told)
		}
		if !strings.HasPrefix(m.seen[0].System, system+systemSQL) {
			t.Errorf("read-only %v: the rules for answering are gone from the system prompt", readOnly)
		}
	}
}

// What the model is handed back for a write that cannot happen: the
// refusal, so it can say so, and nothing in drafts.
func TestAWriteThatCannotHappenIsAnAnswer(t *testing.T) {
	m := &scripted{turns: []*llm.Turn{
		call("write_draft", map[string]any{"id": "a/b"}),
		call("write_draft", map[string]any{"id": "a/b", "document": "---\ntype: Metric\nstatus: deprecated\n---\nx\n"}),
		call("write_draft", map[string]any{"id": "a/b", "document": "---\ntype: Skill\n---\nx\n"}),
		text("書けませんでした"),
	}}
	ans, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"needs an id and a document", "drafts only", "does not write a Skill"} {
		resp := m.seen[i+1].Contents[len(m.seen[i+1].Contents)-1].Parts[0].FunctionResponse
		if e, _ := resp.Response["error"].(string); !strings.Contains(e, want) {
			t.Errorf("write %d handed back %v, want %q", i+1, resp.Response, want)
		}
	}
	if len(ans.Drafts) != 0 {
		t.Errorf("drafts = %v", ans.Drafts)
	}
}

func TestADryRunWritesNothing(t *testing.T) {
	m := &scripted{turns: []*llm.Turn{text("答え")}}
	svc := &service.Service{Model: m, Config: &config.Config{}}
	ans, err := Run(context.Background(), svc, []Message{{Role: "user", Text: "q"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Turn != "" {
		t.Errorf("a dry run kept turn %q", ans.Turn)
	}
	for _, tool := range m.seen[0].Tools {
		if tool.Name == writeDraft.Name {
			t.Error("a dry run was offered write_draft: it would queue drafts for a person")
		}
	}
	if !slices.ContainsFunc(m.seen[0].Tools, func(tl llm.Tool) bool { return tl.Name == proposeSQL.Name }) {
		t.Error("a dry run must still propose SQL: it answers as it otherwise would")
	}
	if !strings.Contains(m.seen[0].System, "何も書き込まれない") {
		t.Error("the model was not told nothing is written")
	}
	if !strings.HasPrefix(m.seen[0].System, system+systemSQL) {
		t.Error("a dry run was told only that nothing is written: it answers by the same rules")
	}
}

// A query the model wrote into its answer instead of proposing becomes
// the proposal (a real run stopped there with automatic runs agreed);
// anything that is not a read stays text.
func TestSQLWrittenInTheAnswerIsReadAsTheProposal(t *testing.T) {
	m := &scripted{turns: []*llm.Turn{text("status の分布を確かめる\n\n```sql\nSELECT status, COUNT(*) FROM `p.d.orders` GROUP BY status\n```")}}
	ans, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if ans.SQL == nil || !strings.HasPrefix(ans.SQL.Query, "SELECT status") || strings.Contains(ans.Text, "```") {
		t.Errorf("answer = %+v", ans)
	}
	for _, body := range []string{"```sql\nDELETE FROM t\n```", "SQL は書かない", "```\nSELECT 1\n```"} {
		if p, _ := sqlInText(body); p != nil {
			t.Errorf("%q read as a proposal", body)
		}
	}
}

// The model is told today's date, so a note says when it checked.
func TestTheModelIsToldTodaysDate(t *testing.T) {
	defer func(f func() time.Time) { now = f }(now)
	now = func() time.Time { return time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC) }
	m := &scripted{turns: []*llm.Turn{text("答え")}}
	if _, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.seen[0].System, "今日は 2026-09-25") {
		t.Error("the system prompt does not carry today's date")
	}
}

// An empty turn is asked again once before it fails the question.
func TestAnEmptyTurnIsAskedAgainOnce(t *testing.T) {
	empty := &llm.Turn{Content: llm.Content{Role: "model"}}
	m := &scripted{turns: []*llm.Turn{empty, text("答え")}}
	ans, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false)
	if err != nil || ans.Text != "答え" {
		t.Fatalf("ans = %+v, err = %v", ans, err)
	}
	m = &scripted{turns: []*llm.Turn{empty, empty}}
	if _, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false); !errors.Is(err, llm.ErrNoAnswer) {
		t.Errorf("two empty turns: err = %v, want ErrNoAnswer", err)
	}
}

// TestQueryHistoryIsTheAskersOwn pins that the agent counts only the
// asking person's own jobs. JOBS_BY_PROJECT would put other people's SQL
// into drafts that everyone who reads the base can see, whatever view
// the asker happens to be allowed.
func TestQueryHistoryIsTheAskersOwn(t *testing.T) {
	if !strings.Contains(systemDraft, "INFORMATION_SCHEMA.JOBS_BY_USER") {
		t.Error("the query-history procedure does not read JOBS_BY_USER")
	}
	if strings.Contains(systemDraft, "INFORMATION_SCHEMA.JOBS_BY_PROJECT") {
		t.Error("the query-history procedure reads JOBS_BY_PROJECT")
	}
}

// A line longer than everything the view can carry — a one-line SQL, a
// document with no newline — is shown as far as it fits, cut at a rune,
// rather than not at all; a cut that ends between lines showed the
// frontmatter of the one and nothing of the other.
func TestALineLongerThanTheViewIsShownAsFarAsItFits(t *testing.T) {
	for name, doc := range map[string]string{
		"one long line after the frontmatter": "---\ntype: Attested Computation\n---\nSELECT " + strings.Repeat("col_x, ", 5000),
		"no newline at all":                   strings.Repeat("あ", 12000),
	} {
		v := domain.View{ID: "computations/wide", Document: doc}
		out, whole := fitView(v)
		if whole {
			t.Fatalf("%s: fit whole", name)
		}
		b, _ := json.Marshal(out)
		if len(b) > maxResultBytes {
			t.Errorf("%s: %d bytes, over %d", name, len(b), maxResultBytes)
		}
		m := out.(map[string]any)
		got := m["concept"].(domain.View).Document
		if len(got) < maxResultBytes/4 || !utf8.ValidString(got) || m["shown_bytes"] != len(got) {
			t.Errorf("%s: shown %d bytes (valid UTF-8 %v)", name, len(got), utf8.ValidString(got))
		}
		if !strings.Contains(m["note"].(string), "途中で切れている") {
			t.Errorf("%s: the note does not say the last line is cut: %s", name, m["note"])
		}
	}
}

// GFM's outer pipes are optional, and a code fence is not a table: a
// revision that closes a row with a pipe, or edits a shell example that
// pipes, has dropped no row.
func TestARowIsTheSameRowWithOrWithoutItsOuterPipe(t *testing.T) {
	cur := "| Column | Type\n|---|---\n| `user_id` | STRING\n\n```sh\nbq ls | grep orders\n```\n"
	next := "| Column | Type |\n|---|---|\n| `user_id` | STRING |\n\n```sh\nbq ls | grep -i orders\n```\n"
	if lost := droppedRows(cur, next); len(lost) != 0 {
		t.Errorf("rows reported dropped: %q", lost)
	}
	if lost := droppedRows(cur, "| Column | Type |\n|---|---|\n"); len(lost) != 1 {
		t.Errorf("a dropped row went unnoticed: %q", lost)
	}
}
