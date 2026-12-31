package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/store"
)

// TestEveryWriteIsRefusedOnARealTargetIntegration is design doc 0109 §6's
// exhaustiveness check, in the shape TestReadOnlyRefusesEveryWrite uses:
// the write methods are found by reflection rather than written out, so
// a write added later cannot land without either being guarded or being
// named below with the reason it is not.
//
// Its targets are real. An earlier walk passed a concept id to every
// string, so a write whose store call answers 404 for a missing target —
// DeleteFile handed a path no file holds, a file write on a test database
// with no blob store — passed whether or not its own check was there. A 404 is the answer the boundary hides behind (design doc 0109
// §4), and it is also what a missing row says; only a target that exists
// can tell the two apart.
//
// So every write here is aimed at addresses that hold something — a
// concept, a concept beneath it, and a file — in three places: a subtree
// the caller cannot read (the refusal is the 404, and nothing changes), a
// subtree the caller can read and not write (the refusal is the 403,
// which no missing row produces, and nothing changes), and a subtree the
// caller may write, where the same call must not answer 404 — the control
// that proves the target the first two were refused on was really there.
func TestEveryWriteIsRefusedOnARealTargetIntegration(t *testing.T) {
	f := newAccessFixture(t)
	s := f.svc.Store
	s.UseBlobStore(s.PostgresBlobs())

	skip := map[string]string{
		"Get": "read", "Search": "read", "SearchOrList": "read", "Revisions": "read",
		"Usage": "read", "Browse": "read", "Stats": "read", "IndexDocument": "read",
		"LogDocument": "read", "LogRows": "read", "ObjectHistory": "read",
		"GetFile": "read", "GetFileMeta": "read", "FillFiles": "read", "Close": "read",
		"HoldsFile": "read", "HoldsObject": "read",
		"Policy": "read", "RequireAdmin": "read",
		"SetPolicy":       "whole bundle, TestPolicyBelongsToAdministratorsIntegration",
		"Reembed":         "whole bundle, TestPolicyBelongsToAdministratorsIntegration",
		"ReportOutcome":   "a read grant by decision (0109 §4)",
		"RecordAgentTurn": "the caller's own measurement (0142 §6)", "AgentTurns": "read",
		"AgentTurnPage": "read", "AgentActor": "writes nothing",
		"KeepAgentTurn": "TestKeptTurnReadsOnlyWhatTheCallerCanIntegration",
		// Judging writes the caller's own turn; what it reports goes
		// through ReportOutcome's read check, which
		// TestJudgingReportsNothingOutsideTheScopeIntegration holds.
		"JudgeAgentTurn": "the caller's own turn", "DeleteAgentTurn": "the caller's own turn",
		"CheckConversation": "read",
	}
	// Read-gated by design (0134): a subtree's archive belongs to whoever
	// may read it, so the readable subtree answers yes.
	readGated := map[string]bool{"MayArchive": true}

	const revised = "---\ntype: Metric\ntitle: revised\nstatus: draft\n---\n\nrevised\n"
	type target struct{ id, child, file, turn string }
	seed := func(t *testing.T, dir, method string) target {
		t.Helper()
		tg := target{id: f.prefix + "/" + dir + "/" + strings.ToLower(method)}
		tg.child, tg.file = tg.id+"/child", tg.id+"/data.csv"
		// Drafts, so the control of a revision reaches the write itself.
		for _, id := range []string{tg.id, tg.child} {
			k := &domain.Knowledge{Type: "Metric", ID: id, Title: id, Status: domain.StatusDraft, Body: "body\n"}
			if _, err := f.svc.Create(f.adminCtx, k, f.admin); err != nil {
				t.Fatalf("seeding %s: %v", id, err)
			}
		}
		if _, _, err := f.svc.PutFile(f.adminCtx, tg.file, []byte("a,b\n1,2\n"), f.admin); err != nil {
			t.Fatalf("seeding %s: %v", tg.file, err)
		}
		if method == "Purge" {
			// A purge takes a tombstone; a live concept is not one.
			if err := f.svc.Delete(f.adminCtx, tg.id, f.admin, nil, ""); err != nil {
				t.Fatal(err)
			}
		}
		cur, err := s.Get(context.Background(), tg.child)
		if err != nil {
			t.Fatal(err)
		}
		// The turn is the reader's own, so it is the scope and not the
		// asker check that answers (the child: the id may be a tombstone).
		tg.turn, _ = f.svc.RecordAgentTurn(f.readCt, store.NewAgentTurn{Asked: "q", Latest: "q",
			Revisions: []store.TurnRevision{{ID: tg.child, Document: revised, Base: cur.ContentHash}}})
		if tg.turn == "" {
			t.Fatal("the turn was not kept")
		}
		return tg
	}
	args := func(m reflect.Method, tg target) []reflect.Value {
		strs := []string{tg.id, tg.id + "-moved"}
		switch {
		case strings.HasSuffix(m.Name, "File"):
			strs = []string{tg.file}
		case m.Name == "ApplyAgentRevision":
			strs = []string{tg.turn, tg.child}
		case m.Name == "RevisableDraft":
			strs = []string{tg.id, revised}
		}
		ty := m.Type
		in := make([]reflect.Value, ty.NumIn()-1)
		n := 0
		for j := range in {
			switch p := ty.In(j + 1); p {
			case reflect.TypeFor[context.Context]():
				in[j] = reflect.ValueOf(f.readCt)
			case reflect.TypeFor[string]():
				in[j] = reflect.ValueOf(strs[min(n, len(strs)-1)])
				n++
			case reflect.TypeFor[[]byte]():
				in[j] = reflect.ValueOf([]byte("bytes"))
			case reflect.TypeFor[domain.Actor]():
				in[j] = reflect.ValueOf(f.reader)
			case reflect.TypeFor[*domain.Knowledge]():
				in[j] = reflect.ValueOf(&domain.Knowledge{Type: "Metric", ID: tg.id, Title: "x"})
			default:
				in[j] = reflect.Zero(p)
			}
		}
		return in
	}
	call := func(m reflect.Method, in []reflect.Value) (bool, error) {
		out := reflect.ValueOf(f.svc).MethodByName(m.Name).Call(in)
		if len(out) == 0 || out[len(out)-1].Type() != reflect.TypeFor[error]() {
			return false, nil
		}
		err, _ := out[len(out)-1].Interface().(error)
		return true, err
	}
	// What a refused write must leave as it was: the three objects, and
	// nothing at the address a move would have written.
	type state struct{ id, child, file, moved string }
	snapshot := func(tg target) state {
		ctx := context.Background()
		var st state
		k, err := s.Get(ctx, tg.id)
		if errors.Is(err, store.ErrNotFound) {
			k, err = s.GetTombstone(ctx, tg.id)
		}
		if err == nil {
			st.id = k.ContentHash + "|" + string(k.Status) + "|" + string(k.Ruling())
		}
		if k, err := s.Get(ctx, tg.child); err == nil {
			st.child = k.ContentHash + "|" + string(k.Ruling())
		}
		if a, err := s.GetFileMeta(ctx, tg.file); err == nil {
			st.file = a.SHA256
		}
		if _, err := s.Get(ctx, tg.id+"-moved"); err == nil {
			st.moved = "present"
		}
		return st
	}

	ty := reflect.TypeOf(f.svc)
	walked := 0
	for m := range ty.Methods() {
		if _, ok := skip[m.Name]; ok {
			continue
		}
		t.Run(m.Name, func(t *testing.T) {
			for _, side := range []struct {
				dir      string
				want     error
				readable bool
			}{{"personnel", store.ErrNotFound, false}, {"glossary", ErrForbidden, true}} {
				tg := seed(t, side.dir, m.Name)
				before := snapshot(tg)
				ok, err := call(m, args(m, tg))
				if !ok {
					t.Fatalf("%s returns no error; say in the skip list why it is not a write", m.Name)
				}
				switch {
				case readGated[m.Name] && side.readable:
					if err != nil {
						t.Errorf("in a readable subtree: %v, want the read grant to suffice", err)
					}
				case err == nil:
					t.Errorf("in %s: wrote outside the caller's write scope and returned no error", side.dir)
				case side.readable && !errors.Is(err, ErrForbidden):
					// No missing row answers 403, so this is the one
					// answer only the scope check can give.
					t.Errorf("in the readable %s: %v, want ErrForbidden", side.dir, err)
				case !errors.Is(err, side.want):
					t.Errorf("in the hidden %s: %v, want ErrNotFound", side.dir, err)
				}
				if after := snapshot(tg); after != before {
					t.Errorf("in %s: the refused call changed what is stored: %+v -> %+v", side.dir, before, after)
				}
			}
			// The control: the same call inside the caller's grant must
			// find its target, or the refusals above prove nothing.
			tg := seed(t, "growth", m.Name)
			_, err := call(m, args(m, tg))
			if errors.Is(err, store.ErrNotFound) || errors.Is(err, ErrForbidden) {
				t.Errorf("inside the grant: %v — the target the walk aims at is missing; seed one, or the refusals outside are vacuous", err)
			}
		})
		walked++
	}
	if walked < 15 {
		t.Errorf("only %d write methods were walked; the reflection is finding fewer than it should", walked)
	}
}

// Judging an answer reports against what it read, and a report takes a
// read grant (0109 §4): a concept the turn named that the asker cannot
// read gets no outcome, and the verdict stands without it.
func TestJudgingReportsNothingOutsideTheScopeIntegration(t *testing.T) {
	f := newAccessFixture(t)
	before, err := f.svc.Usage(f.adminCtx, f.theirs)
	if err != nil {
		t.Fatal(err)
	}
	turn, _ := f.svc.RecordAgentTurn(f.readCt, store.NewAgentTurn{Asked: "q", Latest: "q", Read: []string{f.theirs, f.mine}})
	if turn == "" {
		t.Fatal("the turn was not kept")
	}
	res, err := f.svc.JudgeAgentTurn(f.readCt, turn, Judgment{Verdict: "good"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Reported) != 1 || res.Reported[0] != f.mine {
		t.Errorf("reported %v, want only %s", res.Reported, f.mine)
	}
	after, err := f.svc.Usage(f.adminCtx, f.theirs)
	if err != nil {
		t.Fatal(err)
	}
	if after.Worked != before.Worked {
		t.Errorf("a concept outside the asker's scope gained a worked report: %d -> %d", before.Worked, after.Worked)
	}
}
