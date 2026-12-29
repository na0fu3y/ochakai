// Package agent is ochakai's own data agent (design doc 0142): a
// generative model that reads the knowledge base through the same service
// every face calls, as the person who asked, and answers — citing what it
// read and whether a person confirmed it. It rules on nothing.
//
// It answers, proposes a query for the person to run, and writes drafts
// for a person to rule on (0142 §3). It never replaces a concept, and a
// draft it writes is recorded as the agent's, on behalf of the person who
// asked — never as theirs.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/llm"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/service"
	"github.com/na0fu3y/ochakai/internal/store"
)

// Message is one turn of the conversation as the caller holds it. The
// server keeps no conversation: a call carries everything it needs, the
// rule MCP's transport already follows (design doc 0118).
type Message struct {
	Role string `json:"role"` // "user" or "agent"
	Text string `json:"text"`
}

// Answer is what one call returns: the agent's reply, and the concepts it
// read to write it, in the order it read them.
//
// SQL is present when the agent stopped to ask for a query to be run.
// It is a proposal: the server runs nothing (design doc 0142 §4). The
// person who asked reads it, runs it as themselves if they choose, and
// sends what came back as their next message.
//
// Turn names the kept shape of this turn (design doc 0142 §6), which the
// person who asked judges with POST /api/v1/agent/turns/{id}. Absent when
// it could not be kept.
//
// Drafts names the concepts the agent wrote in this turn, each a new
// draft awaiting a person's ruling.
//
// Revisions are changes the agent proposed to drafts nobody has ruled on
// — a seeded table's empty description, most often — which it does not
// write: the person who asked applies each one, and the server writes
// the document kept with the turn (design doc 0149).
type Answer struct {
	Text      string               `json:"text"`
	Read      []string             `json:"read"`
	SQL       *Proposal            `json:"sql,omitempty"`
	Drafts    []string             `json:"drafts,omitempty"`
	Revisions []store.TurnRevision `json:"revisions,omitempty"`
	Turn      string               `json:"turn,omitempty"`
}

// Proposal is one query the agent asks the person to run.
type Proposal struct {
	Query   string `json:"query"`
	Purpose string `json:"purpose"`
}

// Limits on what one call may carry and spend. A conversation longer
// than this is one the caller should start again; a turn that needs more
// tool rounds than this is one that is looping.
const (
	maxMessages  = 40
	maxTextBytes = 64 << 10
	maxRounds    = 16
	timeout      = 4 * time.Minute
	// maxResultBytes bounds one tool result handed back to the model: a
	// long concept is cut rather than spent whole out of the context.
	maxResultBytes = 24 << 10
	// maxDrafts bounds what one turn may write. A person rules on each
	// draft one at a time, and the triage procedure asks for five at most
	// a round for the same reason.
	maxDrafts = 5
)

// ErrOff is the answer on a deployment that has no agent.
var ErrOff = service.Unsupportedf("this deployment has no agent: set OCHAKAI_AGENT to turn it on (design doc 0142)")

// Run answers the last message of msgs, and keeps the turn's shape.
//
// A dry run answers the same way and writes nothing: no draft, no turn
// kept, and no usage event or miss for what it read (design doc 0146). It is how a kept question is replayed —
// the replay is a measurement of the loop, and a measurement that fed
// the loop's own counts, or queued drafts for a person, would be
// measuring itself.
func Run(ctx context.Context, svc *service.Service, msgs []Message, dryRun bool) (*Answer, error) {
	return Watch(ctx, svc, msgs, dryRun, func(Step) {})
}

// Step is one thing the agent did on the way to its answer: Kind is
// "search" with the Query it searched for, or "read" or "draft" with the
// ID. Reads and drafts are the ones the answer lists, as they happen —
// what the person asking may not read is never a step (decision 0171).
type Step struct {
	Kind  string `json:"-"`
	Query string `json:"query,omitempty"`
	ID    string `json:"id,omitempty"`
}

// Watch is Run, telling step what the agent does as it does it. The
// answer's text is not among the steps: until the last round is in, it may
// still be asked for again or turn out to be a proposal.
func Watch(ctx context.Context, svc *service.Service, msgs []Message, dryRun bool, step func(Step)) (*Answer, error) {
	if dryRun {
		ctx = service.Unmeasured(ctx)
	}
	ans, err := answer(ctx, svc, msgs, dryRun, step)
	if err != nil || svc.Store == nil || dryRun {
		return ans, err
	}
	sql := ""
	if ans.SQL != nil {
		sql = ans.SQL.Query
	}
	ans.Turn = svc.RecordAgentTurn(ctx, firstAsked(msgs), msgs[len(msgs)-1].Text, ans.Read, sql, ans.Drafts, ans.Revisions)
	if ans.Turn == "" {
		// A proposal is applied through its turn; one that could not be
		// kept cannot be applied, so it is not offered as if it could.
		ans.Revisions = nil
	}
	return ans, nil
}

// firstAsked is the conversation's opening question — what a comparison
// set wants, where the latest message may be a query's result.
func firstAsked(msgs []Message) string {
	for _, m := range msgs {
		if m.Role == "user" {
			return m.Text
		}
	}
	return ""
}

func answer(ctx context.Context, svc *service.Service, msgs []Message, dryRun bool, step func(Step)) (*Answer, error) {
	if svc.Model == nil {
		return nil, ErrOff
	}
	contents, err := validate(msgs)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	r := &run{svc: svc, step: step, read: []string{}, seen: map[string]bool{}}
	if err := r.command(ctx, msgs, contents); err != nil {
		return nil, err
	}
	if err := r.attach(ctx, msgs, contents); err != nil {
		return nil, err
	}
	catalog, err := r.catalog(ctx)
	if err != nil {
		return nil, err
	}
	// Every agent may propose a query. Whether the page in front can run
	// it is the page's business — `ochakai ui` runs it itself, the team
	// web UI needs an OAuth client, and anything else shows the SQL for
	// the person to run (design doc 0142 §4) — so the model is not told
	// which it is talking to.
	//
	// It may write drafts unless the deployment writes nothing: a
	// read-only one answers but does not write (0142 §5), and the tool is
	// left out rather than offered and refused.
	sys, all := system+systemSQL, append(append([]llm.Tool(nil), tools...), proposeSQL)
	switch {
	case dryRun:
		sys += systemReplay
	case svc.Config == nil || !svc.Config.ReadOnly:
		sys += systemDraft
		all = append(all, writeDraft, proposeRevision)
	default:
		sys += systemNoDraft
	}
	sys += catalog
	// The model does not know what day it is, and a note that says when
	// something was checked is only as good as its date: on a real run it
	// wrote "as of 2024-05-15" for a count taken on 2026-09-25.
	sys += "\n\n今日は " + now().UTC().Format("2006-01-02") + "(UTC)である。確かめた日付を書くときは、この日付を使う。"
	req := llm.Request{System: sys, Contents: contents, Tools: all}
	retried := false
	for range maxRounds {
		turn, err := svc.Model.Generate(ctx, req)
		if errors.Is(err, llm.ErrNoAnswer) && !retried {
			retried = true // the same stumble, reported as no candidate at all
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("the agent could not answer: %w", err)
		}
		calls := turn.Calls()
		if p := proposal(calls); p != nil {
			// The turn ends here, whatever else the model asked for in
			// it: the next step is the person's.
			text := strings.TrimSpace(turn.Text())
			if text == "" {
				text = p.Purpose
			}
			return &Answer{Text: text, Read: r.read, SQL: p, Drafts: r.drafts, Revisions: r.revisions}, nil
		}
		if len(calls) == 0 {
			text := strings.TrimSpace(turn.Text())
			if text == "" {
				// A turn with neither text nor a call is the model
				// stumbling, not answering (seen on a real run after
				// reading a job log): ask once more before failing the
				// person's question with it.
				if !retried {
					retried = true
					continue
				}
				return nil, fmt.Errorf("the agent could not answer (finish reason %q): %w", turn.FinishReason, llm.ErrNoAnswer)
			}
			// A query written into the text instead of proposed runs
			// nowhere, and a conversation with automatic runs agreed
			// stops at it. The model does this after seeing its own
			// earlier proposals, which travel back in its messages as
			// fenced SQL; the answer is read as the proposal it meant.
			if p, rest := sqlInText(text); p != nil {
				return &Answer{Text: rest, Read: r.read, SQL: p, Drafts: r.drafts, Revisions: r.revisions}, nil
			}
			return &Answer{Text: text, Read: r.read, Drafts: r.drafts, Revisions: r.revisions}, nil
		}
		answers := make([]llm.Part, 0, len(calls))
		for _, c := range calls {
			answers = append(answers, llm.Part{FunctionResponse: &llm.FunctionResponse{
				Name: c.Name, Response: r.call(ctx, c),
			}})
		}
		req.Contents = append(req.Contents, turn.Content, llm.Content{Role: "user", Parts: answers})
	}
	return nil, fmt.Errorf("the agent did not finish within %d rounds of reading", maxRounds)
}

// now is the clock the system prompt reads today's date from; a variable
// so tests can hold it still.
var now = time.Now

// sqlFence finds a fenced sql block, the way the web UI sends a
// proposal back in the agent's own message.
var sqlFence = regexp.MustCompile("(?s)```sql\\s*\\n(.*?)\\n?```")

// sqlInText reads the last fenced SQL block of an answer as the proposal
// the model meant to make, when it is a read — SELECT or WITH — and
// returns the text without it. Anything else stays text.
func sqlInText(text string) (*Proposal, string) {
	all := sqlFence.FindAllStringSubmatchIndex(text, -1)
	if len(all) == 0 {
		return nil, text
	}
	m := all[len(all)-1]
	q := strings.TrimSpace(text[m[2]:m[3]])
	head := strings.ToUpper(strings.Fields(q + " x")[0])
	if head != "SELECT" && head != "WITH" {
		return nil, text
	}
	rest := strings.TrimSpace(text[:m[0]] + text[m[1]:])
	return &Proposal{Query: q, Purpose: rest}, rest
}

// proposal is the first propose_sql call in a turn, or nil. A call with
// no query is not a proposal; the model is told so by the loop going on.
func proposal(calls []llm.FunctionCall) *Proposal {
	for _, c := range calls {
		if c.Name != proposeSQL.Name {
			continue
		}
		a := args(c.Args)
		if q := a.str("query"); q != "" {
			return &Proposal{Query: q, Purpose: a.str("purpose")}
		}
	}
	return nil
}

func validate(msgs []Message) ([]llm.Content, error) {
	if len(msgs) == 0 {
		return nil, service.Invalidf("messages is empty: send at least the question")
	}
	if len(msgs) > maxMessages {
		return nil, service.Invalidf("messages has %d turns; at most %d — start a new conversation", len(msgs), maxMessages)
	}
	total := 0
	contents := make([]llm.Content, 0, len(msgs))
	for i, m := range msgs {
		role := ""
		switch m.Role {
		case "user":
			role = "user"
		case "agent":
			role = "model"
		default:
			return nil, service.Invalidf("messages[%d].role is %q; it is user or agent", i, m.Role)
		}
		if strings.TrimSpace(m.Text) == "" {
			return nil, service.Invalidf("messages[%d].text is empty", i)
		}
		total += len(m.Text)
		contents = append(contents, llm.Content{Role: role, Parts: []llm.Part{{Text: m.Text}}})
	}
	if total > maxTextBytes {
		return nil, service.Invalidf("messages carry %d bytes of text; at most %d", total, maxTextBytes)
	}
	if msgs[len(msgs)-1].Role != "user" {
		return nil, service.Invalidf("the last message is the agent's; the last one is the question to answer")
	}
	return contents, nil
}

// run is one call's state: what it has read, for the answer's `read`,
// and what it has written, for its `drafts`.
type run struct {
	svc       *service.Service
	step      func(Step)
	read      []string
	seen      map[string]bool
	drafts    []string
	revisions []store.TurnRevision
}

// call runs one tool and returns what the model is handed back. A tool's
// failure is an answer too — the model can recover from "not found" by
// searching again — so errors travel as {"error": ...} rather than ending
// the turn.
func (r *run) call(ctx context.Context, c llm.FunctionCall) map[string]any {
	out, err := r.dispatch(ctx, c)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	if len(b) > maxResultBytes {
		return map[string]any{"result": cut(string(b), maxResultBytes), "truncated": true}
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"result": v}
}

func (r *run) dispatch(ctx context.Context, c llm.FunctionCall) (any, error) {
	a := args(c.Args)
	switch c.Name {
	case "search_concepts":
		q := a.str("query")
		if q == "" {
			return nil, errors.New("search_concepts needs a query")
		}
		r.step(Step{Kind: "search", Query: q})
		page, err := r.svc.SearchOrList(ctx, q, "", "", a.filter(), a.int("limit", 8))
		if err != nil {
			return nil, err
		}
		return page.Hits, nil
	case "list_concepts":
		sort := a.str("sort")
		if sort == "" {
			return nil, fmt.Errorf("list_concepts needs sort (%s)", strings.Join(domain.ListSorts, ", "))
		}
		page, err := r.svc.SearchOrList(ctx, "", sort, "", a.filter(), a.int("limit", 20))
		if err != nil {
			return nil, err
		}
		return page.Hits, nil
	case "get_concept":
		v, err := r.get(ctx, a.str("id"))
		if err != nil {
			return nil, err
		}
		out, _ := fitView(v)
		return out, nil
	case "get_stats":
		return r.svc.Stats(ctx, a.int("days", 30), nil)
	case "get_usage":
		return r.svc.Usage(ctx, a.str("id"))
	case "list_turns":
		return r.svc.AgentTurns(ctx, a.str("verdict"), a.bool("keep"), a.int("limit", 30))
	case "write_draft":
		return r.writeDraft(ctx, a.str("id"), a.str("document"))
	case "propose_revision":
		return r.proposeRevision(ctx, a.str("id"), a.str("document"))
	case "read_log":
		doc, err := r.svc.LogDocument(ctx, a.str("prefix"), a.int("limit", 200))
		if err != nil {
			return nil, err
		}
		return map[string]string{"log": string(doc)}, nil
	}
	return nil, fmt.Errorf("no tool named %q", c.Name)
}

// get reads one concept as the person who asked, and notes it as read.
func (r *run) get(ctx context.Context, id string) (domain.View, error) {
	k, err := r.svc.Get(ctx, id)
	if err != nil {
		return domain.View{}, err
	}
	if !r.seen[k.ID] {
		r.seen[k.ID] = true
		r.read = append(r.read, k.ID)
		r.step(Step{Kind: "read", ID: k.ID})
	}
	return okf.ViewOf(k)
}

// writeDraft creates one draft (design doc 0142 §3). It only ever
// creates: an id that is taken is refused with what holds it, so the
// agent proposes beside a concept rather than over it — the guard MCP's
// put_concept applies to a ruled concept, applied here to every one.
//
// The draft is the agent's, on behalf of the person who asked:
// process:ochakai via their principal, using this build. The write is
// still made in the person's scope, so an access policy narrows what
// the agent may write exactly as it narrows what they may (0109).
func (r *run) writeDraft(ctx context.Context, id, document string) (any, error) {
	if len(r.drafts) >= maxDrafts {
		return nil, fmt.Errorf("this turn has written %d drafts, the most one turn may; say in the answer what else you would have written", maxDrafts)
	}
	if id == "" || document == "" {
		return nil, errors.New("write_draft needs an id and a document")
	}
	d, notes, err := okf.Parse([]byte(document))
	if err != nil {
		return nil, err
	}
	k := d.Knowledge
	k.ID = id
	switch k.Status {
	case "", domain.StatusDraft:
		k.Status = domain.StatusDraft
	default:
		return nil, fmt.Errorf("the document says status: %s; the agent writes drafts only — leave status out or write draft", k.Status)
	}
	if k.Type == domain.TypeSkills {
		return nil, service.ErrAgentWritesNoSkill
	}
	created, err := r.svc.CreateKeepingCurated(ctx, &k, r.svc.AgentActor(ctx))
	if err != nil {
		return nil, err
	}
	r.drafts = append(r.drafts, created.ID)
	r.step(Step{Kind: "draft", ID: created.ID})
	out := map[string]any{"id": created.ID, "status": created.Status}
	if len(notes) > 0 {
		out["notes"] = notes
	}
	return out, nil
}

// proposeRevision keeps one change to a draft nobody has ruled on, for
// the person who asked to apply (design doc 0149). Nothing is written
// here: the proposal travels in the answer and is kept with the turn,
// with the content hash it was made against, so a draft that moves
// before it is applied refuses it rather than losing the edit.
func (r *run) proposeRevision(ctx context.Context, id, document string) (any, error) {
	if len(r.revisions) >= maxDrafts {
		return nil, fmt.Errorf("this turn has proposed %d revisions, the most one turn may; say in the answer what else you would change", maxDrafts)
	}
	if id == "" || document == "" {
		return nil, errors.New("propose_revision needs an id and a document")
	}
	id = domain.Normalize(id)
	for _, rv := range r.revisions {
		if rv.ID == id {
			return nil, fmt.Errorf("this turn already proposes a revision of %s; put everything into one document", id)
		}
	}
	// Asked of the concept as it is now, not of what this turn read: a
	// concept too long to hand over whole could not have been read whole
	// in an earlier turn either, and the model may propose from one.
	if read, err := r.svc.Get(ctx, id); err == nil {
		if v, err := okf.ViewOf(read); err == nil {
			if _, whole := fitView(v); !whole {
				return nil, fmt.Errorf("%s is longer than get_concept could hand you, so a revision copied from what you read would drop the part you did not see; put what you would add in the answer instead, for the person to write", id)
			}
		}
	}
	k, err := r.svc.RevisableDraft(ctx, id, document)
	if err != nil {
		return nil, err
	}
	cur, err := r.svc.Store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if lost := droppedRows(cur.Body, k.Body); len(lost) > 0 {
		shown := lost[:min(len(lost), 3)]
		return nil, fmt.Errorf("the revision drops %d table rows the draft has (%s): copy every row of the column table unchanged, and write what a row gets wrong under # 注意 instead", len(lost), strings.Join(shown, " / "))
	}
	// Kept in the canonical form rather than as the model wrote it: that
	// is the form a read renders, so the diff the person reads before
	// applying is the change the write makes — and not, say, a status
	// line the model left out that the write puts back.
	canon, err := okf.Canonical(k)
	if err != nil {
		return nil, err
	}
	r.revisions = append(r.revisions, store.TurnRevision{ID: id, Document: string(canon), Base: cur.ContentHash})
	// What the proposal changes, as parsed, so the model can see whether
	// it said what it meant to: on a real run it announced a description
	// and proposed a document without one.
	changed := []string{}
	if k.Title != cur.Title {
		changed = append(changed, "title")
	}
	if k.Description != cur.Description {
		changed = append(changed, "description")
	}
	if strings.TrimSpace(k.Body) != strings.TrimSpace(cur.Body) {
		changed = append(changed, "body")
	}
	if was, err := okf.Canonical(cur); err == nil && len(changed) == 0 && string(was) != string(canon) {
		changed = append(changed, "frontmatter")
	}
	out := map[string]any{"id": id, "proposed": true, "changes": changed, "description": k.Description,
		"note": "問うた人が差分を読んで適用するまで、何も変わらない。答えに、何を根拠に何を変えたかを書く。"}
	switch {
	case len(changed) == 0:
		out["warning"] = "今の draft と何も変わらない提案である。"
	case k.Description == "":
		out["warning"] = "description がまだ空である。frontmatter の description キーに一文を書くなら、もう一度 propose_revision する(同じ id は一度だけなので、この turn で出し直すことはできない — 答えにそう書く)。"
	}
	return out, nil
}

// fitView is what get_concept hands the model: the view whole when it
// fits in maxResultBytes, and otherwise the view with its document cut at a line.
//
// The cut used to be the generic one, over the marshalled JSON — which
// took summary, trust and linked_from with the document's tail, and gave
// the model no way to tell a wide table's last column from the cut. It
// then wrote joins on columns it guessed, and a revision it copied from
// the cut dropped the columns it never saw. Here everything but the
// document survives, the document ends on a whole line, and the model is
// told what it is missing.
func fitView(v domain.View) (any, bool) {
	budget := maxResultBytes
	if b, err := json.Marshal(v); err == nil && len(b) <= budget {
		return v, true
	}
	total := len(v.Document)
	doc := v.Document
	v.Document = ""
	out := map[string]any{
		"concept": v, "truncated": true, "total_bytes": total, "shown_bytes": 0,
		"note": "document が長すぎて途中までしか渡せていない(shown_bytes / total_bytes)。表の後ろの列は見えていないだけで、無いのではない。見えていない列の名前を推測で SQL に書かない — 要る列は INFORMATION_SCHEMA.COLUMNS を読む SELECT で確かめる。この concept の propose_revision はできない。",
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, false
	}
	room := budget - len(b) - 16 // the digits shown_bytes grows by
	whole := room
	shown := 0
	for _, line := range strings.SplitAfter(doc, "\n") {
		q, err := json.Marshal(line)
		if err != nil {
			break
		}
		if len(q)-2 > room {
			// A line longer than everything the view can carry would never
			// be shown whole by any cut, and ending on the line before it
			// showed nothing of it — a one-line SQL, a document with no
			// newline at all. That line alone is cut, at a rune, and the
			// note says so; a table row is never that long, so the rows
			// still end whole.
			if len(q)-2 > whole {
				const midLine = " 最後に見えている行は途中で切れている。"
				nq, _ := json.Marshal(midLine)
				if part := fitRunes(line, room-(len(nq)-2)); part != "" {
					shown += len(part)
					out["note"] = out["note"].(string) + midLine
				}
			}
			break
		}
		room -= len(q) - 2
		shown += len(line)
	}
	v.Document = doc[:shown]
	out["concept"], out["shown_bytes"] = v, shown
	return out, false
}

// fitRunes is the longest prefix of s, ending on a whole rune, whose
// JSON-escaped form takes at most room bytes.
func fitRunes(s string, room int) string {
	used := 0
	for i, r := range s {
		q, err := json.Marshal(string(r))
		if err != nil || used+len(q)-2 > room {
			return s[:i]
		}
		used += len(q) - 2
	}
	return s
}

// droppedRows are the markdown table rows of cur that next no longer
// has, compared cell by cell so re-padding a row does not count. A
// revision fills in what a draft does not say; the rows are what it
// already says, and a model copying a wide table abridges it.
func droppedRows(cur, next string) []string {
	have := map[string]bool{}
	for _, l := range tableLines(next) {
		have[tableRow(l)] = true
	}
	var lost []string
	for _, l := range tableLines(cur) {
		row := tableRow(l)
		if row == "" || strings.Trim(row, "|-: ") == "" || have[row] {
			continue
		}
		lost = append(lost, strings.TrimSpace(l))
	}
	return lost
}

// tableLines are the lines of a body outside its fenced code blocks: a
// `| grep` in a shell example is not a table row, and refusing a
// revision for editing one refused a fix to the example.
func tableLines(body string) []string {
	var out []string
	fence := ""
	for l := range strings.SplitSeq(body, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		case strings.HasPrefix(t, "```"), strings.HasPrefix(t, "~~~"):
			fence = t[:3]
		default:
			out = append(out, l)
		}
	}
	return out
}

// tableRow is a markdown table row with each cell trimmed, or "" for a
// line that is not one. The outer pipes are optional in GFM, so they are
// taken off before the cells are compared: a revision that closes a row
// with a pipe it lacked has not dropped it.
func tableRow(line string) string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "|") {
		return ""
	}
	line = strings.TrimPrefix(line, "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, "\\|") {
		line = strings.TrimSuffix(line, "|")
	}
	cells := strings.Split(line, "|")
	for i, c := range cells {
		cells[i] = strings.TrimSpace(c)
	}
	return "|" + strings.Join(cells, "|")
}

type args map[string]any

func (a args) str(k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

// int reads a number the model sent, which JSON decoding hands over as a
// float64, and falls back to def when it sent none.
func (a args) int(k string, def int) int {
	if f, ok := a[k].(float64); ok && f > 0 {
		return int(f)
	}
	return def
}

func (a args) bool(k string) bool {
	b, _ := a[k].(bool)
	return b
}

func (a args) filter() store.Filter {
	var f store.Filter
	if t := a.str("type"); t != "" {
		f.Types = []domain.Type{domain.Type(t)}
	}
	// Not trimmed, unlike the type: a status is matched exactly as its
	// producer wrote it, surrounding space included (decision 0166).
	if s, _ := a["status"].(string); s != "" {
		f.Statuses = []domain.Status{domain.Status(s)}
	}
	return f
}

// cut shortens s to at most n bytes without splitting a character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
