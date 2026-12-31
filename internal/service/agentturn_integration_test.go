package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A verdict is the asker's, once, and becomes the asker's own outcome
// reports — worked for everything a good answer read, failed only for
// what a bad one was blamed on (design doc 0142 §3, §6).
func TestAgentTurnsAreJudgedByWhoAskedIntegration(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := store.New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Log: slog.New(slog.DiscardHandler)}
	run := testdb.Unique(t, "svcit-turn-")
	asker := domain.Actor{Kind: domain.ActorHuman, Name: run + "@example.com"}
	askerCtx := httpauth.WithActor(ctx, asker)
	ids := []string{run + "/a", run + "/b"}
	for _, id := range ids {
		if err := s.Create(ctx, &domain.Knowledge{Type: domain.TypeInsights, ID: id, Title: id, Status: domain.StatusDraft, CreatedBy: asker}, false); err != nil {
			t.Fatal(err)
		}
	}

	good, _ := svc.RecordAgentTurn(askerCtx, store.NewAgentTurn{Asked: "売上は?", Latest: "売上は?", Read: ids})
	bad, _ := svc.RecordAgentTurn(askerCtx, store.NewAgentTurn{Asked: "粗利は?", Latest: "粗利は?", Read: ids, SQL: "SELECT 1"})
	if good == "" || bad == "" {
		t.Fatal("a turn was not kept")
	}

	// Somebody else is told the turn is not there.
	stranger := httpauth.WithActor(ctx, domain.Actor{Kind: domain.ActorHuman, Name: "stranger@example.com"})
	if _, err := svc.JudgeAgentTurn(stranger, good, Judgment{Verdict: "good"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a stranger's verdict: err = %v, want not found", err)
	}

	res, err := svc.JudgeAgentTurn(askerCtx, good, Judgment{Verdict: "good"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Reported, ids) || res.Turn.Verdict != "good" {
		t.Errorf("good verdict = %+v", res)
	}
	if _, err := svc.JudgeAgentTurn(askerCtx, good, Judgment{Verdict: "bad"}); err == nil {
		t.Error("a turn was judged twice")
	}

	// Blame outside what the answer read is refused; blame inside it is
	// the only thing that gets a failed report.
	if _, err := svc.JudgeAgentTurn(askerCtx, bad, Judgment{Verdict: "bad", Blame: []string{"elsewhere"}}); err == nil {
		t.Error("blame on a concept the answer did not read was accepted")
	}
	res, err = svc.JudgeAgentTurn(askerCtx, bad, Judgment{Verdict: "bad", Note: "返品を引いていない", Blame: ids[:1]})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Reported, ids[:1]) {
		t.Errorf("reported = %v, want only the blamed concept", res.Reported)
	}
	a, _ := s.Usage(ctx, ids[0])
	b, _ := s.Usage(ctx, ids[1])
	if a.Worked != 1 || a.Failed != 1 || b.Worked != 1 || b.Failed != 0 {
		t.Errorf("usage a=%+v b=%+v; want a worked+failed, b worked only", a, b)
	}

	// The asker reads their turns back, which is what the agent's
	// triage reads — and only their own, though this deployment has no
	// access policy and other tests' turns share the database.
	kept, err := svc.AgentTurns(askerCtx, "good", 100)
	if err != nil {
		t.Fatal(err)
	}
	var sawGood bool
	for _, k := range kept {
		if k.Actor != domain.PrincipalOf(asker) {
			t.Errorf("the asker reads %s's turn %s", k.Actor, k.ID)
		}
		sawGood = sawGood || k.ID == good
		if k.ID == bad {
			t.Error("a turn judged bad is listed as good")
		}
	}
	if !sawGood {
		t.Errorf("kept turns miss %s: %+v", good, kept)
	}
}

// A turn some other agent answered is kept as the caller's, says which
// agent answered, is judged the same way, and is read back a page at a
// time (design doc 0144).
func TestTurnsFromAnyAgentIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Log: slog.New(slog.DiscardHandler), Config: &config.Config{Version: "v9.9.9"}}
	run := testdb.Unique(t, "svcit-anyturn-")
	asker := domain.Actor{Kind: domain.ActorHuman, Name: run + "@example.com"}
	ids := []string{run + "/a", run + "/b"}
	for _, id := range ids {
		if err := s.Create(ctx, &domain.Knowledge{Type: domain.TypeInsights, ID: id, Title: id, Status: domain.StatusDraft, CreatedBy: asker}, false); err != nil {
			t.Fatal(err)
		}
	}
	// The application's agent answered; the application forwards the
	// person it answered and names itself.
	app := asker
	app.Via, app.Producer = "process:app@example.iam.gserviceaccount.com", "insightflow/1.4.0"
	appCtx := httpauth.WithActor(ctx, app)

	kept, err := svc.KeepAgentTurn(appCtx, TurnIn{Asked: "先月の売上は?", Read: []string{ids[0], ids[1], ids[0]}, SQL: "SELECT 1"})
	if err != nil {
		t.Fatal(err)
	}
	if kept.Actor != domain.PrincipalOf(asker) || kept.Via != app.Via || kept.Producer != app.Producer {
		t.Errorf("kept turn is by %q via %q from %q; want the forwarded person, the app, and its producer", kept.Actor, kept.Via, kept.Producer)
	}
	if kept.Latest != kept.Asked || !slices.Equal(kept.Read, ids) || kept.ProposedSQL != "SELECT 1" {
		t.Errorf("kept turn = %+v; want asked twice, read once each, the sql", kept)
	}

	// What cannot be kept whole is refused, not cut.
	for name, in := range map[string]TurnIn{
		"no question":       {Read: []string{}},
		"a long question":   {Asked: strings.Repeat("あ", 400), Read: []string{}},
		"no read":           {Asked: "q"},
		"too many reads":    {Asked: "q", Read: make([]string, maxTurnRead+1)},
		"a long query":      {Asked: "q", Read: []string{}, SQL: strings.Repeat("x", maxTurnSQL+1)},
		"a missing concept": {Asked: "q", Read: []string{run + "/missing"}},
	} {
		if _, err := svc.KeepAgentTurn(appCtx, in); !errors.As(err, new(*InvalidInputError)) {
			t.Errorf("%s: err = %v, want invalid input", name, err)
		}
	}

	// The deployment's own agent's turns say they are its own, whatever
	// the caller claimed to be.
	own, _ := svc.RecordAgentTurn(appCtx, store.NewAgentTurn{Asked: "粗利は?", Latest: "粗利は?", Read: ids[:1]})
	ownTurn, err := s.AgentTurn(ctx, own)
	if err != nil {
		t.Fatal(err)
	}
	if ownTurn.Producer != "ochakai/v9.9.9" {
		t.Errorf("own agent's turn producer = %q, want ochakai/v9.9.9", ownTurn.Producer)
	}

	// Judged by the person it was kept for, into their own reports.
	askerCtx := httpauth.WithActor(ctx, asker)
	res, err := svc.JudgeAgentTurn(askerCtx, kept.ID, Judgment{Verdict: "good"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Reported, ids) {
		t.Errorf("reported = %v, want %v", res.Reported, ids)
	}

	goodOnly, err := svc.AgentTurnPage(askerCtx, "good", 100, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(goodOnly.Turns, func(tr store.AgentTurn) bool { return tr.ID == kept.ID }) {
		t.Errorf("verdict=good misses the kept turn %s", kept.ID)
	}
	for name, call := range map[string]func() error{
		"a verdict nobody gives":  func() error { _, err := svc.AgentTurnPage(askerCtx, "meh", 0, ""); return err },
		"a limit over 100":        func() error { _, err := svc.AgentTurnPage(askerCtx, "", 101, ""); return err },
		"a cursor not handed out": func() error { _, err := svc.AgentTurnPage(askerCtx, "", 0, "bm9wZQ"); return err },
	} {
		if err := call(); !errors.As(err, new(*InvalidInputError)) {
			t.Errorf("%s: err = %v, want invalid input", name, err)
		}
	}
}

// A revision the agent proposed is written only when the person who
// asked applies it, as the agent's on their behalf, and only while the
// draft is still the unruled draft it was proposed against (design doc
// 0149).
func TestAProposedRevisionIsAppliedByWhoAskedIntegration(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := store.New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Log: slog.New(slog.DiscardHandler), Config: &config.Config{Version: "v9"}}
	run := testdb.Unique(t, "svcit-rev-")
	asker := domain.Actor{Kind: domain.ActorHuman, Name: run + "@example.com"}
	askerCtx := httpauth.WithActor(ctx, asker)
	id := run + "/orders"
	if err := s.Create(ctx, &domain.Knowledge{Type: domain.TypeTables, ID: id, Title: "orders", Status: domain.StatusDraft, CreatedBy: asker}, false); err != nil {
		t.Fatal(err)
	}
	doc := "---\ntype: BigQuery Table\ntitle: orders\ndescription: 注文一件が一行。キャンセルも残る。\n---\n\n# 注意\n\n- キャンセルは status で見分ける(問うた人の言葉)\n"
	k, err := svc.RevisableDraft(askerCtx, id, doc)
	if err != nil {
		t.Fatalf("an unruled draft is revisable: %v", err)
	}
	cur, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	turn, _ := svc.RecordAgentTurn(askerCtx, store.NewAgentTurn{Asked: "orders を説明して", Latest: "orders を説明して",
		Read: []string{id}, Revisions: []store.TurnRevision{{ID: id, Document: doc, Base: cur.ContentHash}}})
	if turn == "" || k.Description == "" {
		t.Fatal("the turn was not kept, or the revision did not parse")
	}

	stranger := httpauth.WithActor(ctx, domain.Actor{Kind: domain.ActorHuman, Name: "stranger@example.com"})
	if _, err := svc.ApplyAgentRevision(stranger, turn, id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a stranger applied it: err = %v, want not found", err)
	}
	if _, err := svc.ApplyAgentRevision(askerCtx, turn, run+"/other"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a concept the turn proposed nothing for: err = %v, want not found", err)
	}

	got, err := svc.ApplyAgentRevision(askerCtx, turn, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "注文一件が一行。キャンセルも残る。" || got.Status != domain.StatusDraft {
		t.Errorf("applied = %q, %s", got.Description, got.Status)
	}
	if by := got.UpdatedBy; by.Kind != domain.ActorProcess || by.Name != "ochakai" || !strings.Contains(by.Via, asker.Name) {
		t.Errorf("recorded as %+v, want process:ochakai via the asker", by)
	}

	// Applied once, the base no longer holds: a second press overwrites
	// nothing.
	if _, err := svc.ApplyAgentRevision(askerCtx, turn, id); !errors.Is(err, store.ErrConflict) {
		t.Errorf("a second apply: err = %v, want a conflict", err)
	}

	// A ruling closes the draft to proposals.
	if _, err := svc.Verify(ctx, id, asker, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RevisableDraft(askerCtx, id, doc); err == nil {
		t.Error("a verified concept was revisable")
	}
}

// A turn is readable by the person who asked and nobody else, judged or
// not (decision 0174): not the principals OCHAKAI_ADMINS names, and not on
// a deployment with no access policy either, where every caller otherwise
// reads the whole bundle. So is judging it.
func TestTurnsAreTheAskersAloneIntegration(t *testing.T) {
	ctx := context.Background()
	// A database of its own: the names asking here are not unique to
	// this test, and in the shared one they may hold other tests' turns.
	s, err := store.New(ctx, testdb.Private(t, "turns"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if p, err := s.AccessPolicy(ctx); err != nil || p.Active {
		t.Fatalf("policy = %+v, %v; this test is about a deployment with none", p, err)
	}
	as := func(name string) context.Context {
		return httpauth.WithActor(ctx, domain.Actor{Kind: domain.ActorHuman, Name: name})
	}
	alice, bob, ops := as("alice@example.co.jp"), as("bob@example.co.jp"), as("ops@example.co.jp")
	// Who dev mode, and the sandbox, take every caller to be (httpauth).
	anonymous := as("anonymous")

	withAdmins := &Service{Store: s, Log: slog.New(slog.DiscardHandler),
		Config: &config.Config{Admins: []string{"human:ops@example.co.jp"}}}
	noAdmins := &Service{Store: s, Log: slog.New(slog.DiscardHandler), Config: &config.Config{}}

	turns := map[string][]string{}
	for _, k := range []struct {
		ctx  context.Context
		by   string
		asks []string
	}{
		{alice, "human:alice@example.co.jp", []string{"売上は?", "粗利は?"}},
		{bob, "human:bob@example.co.jp", []string{"解約率は?"}},
		{anonymous, "human:anonymous", []string{"ARR は?"}},
	} {
		for _, q := range k.asks {
			kept, err := withAdmins.KeepAgentTurn(k.ctx, TurnIn{Asked: q, Read: []string{}})
			if err != nil {
				t.Fatal(err)
			}
			turns[k.by] = append(turns[k.by], kept.ID)
		}
	}

	sorted := func(ids []string) []string {
		ids = slices.Clone(ids)
		slices.Sort(ids)
		return ids
	}
	read := func(svc *Service, who context.Context) []string {
		t.Helper()
		page, err := svc.AgentTurnPage(who, "", 100, "")
		if err != nil {
			t.Fatal(err)
		}
		// The agent's own tool reads under the same rule.
		listed, err := svc.AgentTurns(who, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(listed) != len(page.Turns) {
			t.Errorf("list_turns reads %d turns and the REST page %d; they are one rule", len(listed), len(page.Turns))
		}
		var ids []string
		for _, tr := range page.Turns {
			ids = append(ids, tr.ID)
		}
		return sorted(ids)
	}

	everyoneReadsTheirOwn := func(when string) {
		t.Helper()
		for _, c := range []struct {
			name string
			svc  *Service
			who  context.Context
			want []string
		}{
			{"a named administrator", withAdmins, ops, nil},
			{"somebody else, beside an administrator", withAdmins, alice, turns["human:alice@example.co.jp"]},
			{"somebody else who asked once", withAdmins, bob, turns["human:bob@example.co.jp"]},
			{"the dev-mode human", withAdmins, anonymous, turns["human:anonymous"]},
			{"the would-be administrator, with nobody named", noAdmins, ops, nil},
			{"somebody, with nobody named", noAdmins, alice, turns["human:alice@example.co.jp"]},
		} {
			if got := read(c.svc, c.who); !slices.Equal(got, sorted(c.want)) {
				t.Errorf("%s, %s reads %v, want %v", when, c.name, got, sorted(c.want))
			}
		}
	}
	everyoneReadsTheirOwn("before a verdict")

	// Somebody else's turn is not there to judge, for an administrator
	// too.
	theirs := turns["human:alice@example.co.jp"][0]
	for name, who := range map[string]context.Context{"the administrator": ops, "another person": bob} {
		if _, err := withAdmins.JudgeAgentTurn(who, theirs, Judgment{Verdict: "good"}); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s judging alice's turn: err = %v, want not found", name, err)
		}
	}
	if tr, err := s.AgentTurn(ctx, theirs); err != nil || tr.Verdict != "" {
		t.Errorf("alice's turn after the refusals = %+v, %v; want it unjudged", tr, err)
	}
	if _, err := withAdmins.JudgeAgentTurn(alice, theirs, Judgment{Verdict: "good"}); err != nil {
		t.Errorf("alice judging her own turn: %v", err)
	}
	everyoneReadsTheirOwn("after a good verdict")
}

// A conversation is its asker's: nobody else goes on with it or deletes
// it, and one deleted while an answer was being written is not brought
// back by that answer (decision 0176).
func TestAConversationIsItsAskersIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Log: slog.New(slog.DiscardHandler)}
	as := func(who string) context.Context {
		return httpauth.WithActor(ctx, domain.Actor{Kind: domain.ActorHuman, Name: testdb.Unique(t, who) + "@example.com"})
	}
	asker, stranger := as("asker"), as("stranger")

	long := strings.Repeat("売上", 1000)
	first, conversation := svc.RecordAgentTurn(asker, store.NewAgentTurn{Asked: long, Latest: long, Answer: "答え"})
	if first == "" || conversation == "" {
		t.Fatal("the turn was not kept")
	}
	// An earlier turn, kept from outside: it has no conversation, and "" is
	// not the name of one.
	loose, err := s.RecordAgentTurn(ctx, store.NewAgentTurn{Actor: httpauth.Actor(asker), Asked: "q", Latest: "q"})
	if err != nil {
		t.Fatal(err)
	}
	if kept, err := s.AgentTurn(ctx, first); err != nil || kept.Latest != long || len(kept.Asked) > maxTurnText {
		t.Errorf("kept latest of %d bytes and asked of %d (%v); want the message whole and the heading cut", len(kept.Latest), len(kept.Asked), err)
	}

	if err := svc.CheckConversation(asker, conversation); err != nil {
		t.Errorf("the asker's own conversation: %v", err)
	}
	for name, err := range map[string]error{
		"a stranger going on with it": svc.CheckConversation(stranger, conversation),
		"a stranger deleting it":      svc.DeleteAgentTurn(stranger, first),
		"the conversation of none":    svc.CheckConversation(asker, ""),
		"an id that is no uuid":       svc.DeleteAgentTurn(asker, "x"),
	} {
		if !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s: err = %v, want not found", name, err)
		}
	}

	if err := svc.DeleteAgentTurn(asker, first); err != nil {
		t.Fatal(err)
	}
	if id, c := svc.RecordAgentTurn(asker, store.NewAgentTurn{Conversation: conversation, Asked: "q", Latest: "q"}); id != "" || c != "" {
		t.Errorf("an answer brought the deleted conversation back: turn %q in %q", id, c)
	}
	if _, err := s.AgentTurn(ctx, loose); err != nil {
		t.Errorf("a turn of no conversation went with it: %v", err)
	}
	if err := svc.DeleteAgentTurn(asker, loose); err != nil {
		t.Errorf("deleting a turn of no conversation: %v", err)
	}
}

func TestCheckTurnJob(t *testing.T) {
	at := time.Now()
	for name, tc := range map[string]struct {
		job *store.TurnJob
		ok  bool
	}{
		"none":        {nil, true},
		"whole":       {&store.TurnJob{Project: "p", Location: "US", ID: "j", At: at}, true},
		"no location": {&store.TurnJob{Project: "p", ID: "j", At: at}, true},
		"no id":       {&store.TurnJob{Project: "p", At: at}, false},
		"no time":     {&store.TurnJob{Project: "p", ID: "j"}, false},
		"too long":    {&store.TurnJob{Project: "p", ID: strings.Repeat("j", maxJobField+1), At: at}, false},
	} {
		if err := CheckTurnJob(tc.job); (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok = %v", name, err, tc.ok)
		}
	}
}
