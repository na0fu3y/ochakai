package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// boundsService is a service over the shared test database, for the
// tests here that write only under their own Unique prefix.
func boundsService(t *testing.T) (context.Context, *Service) {
	t.Helper()
	ctx := context.Background()
	s, err := store.New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	return ctx, &Service{Store: s, Log: slog.New(slog.DiscardHandler)}
}

// privateService is a service over a database of its own, for what the
// shared one cannot isolate: the policy, turns, and files.
func privateService(t *testing.T, name string, cfg *config.Config) (context.Context, *Service) {
	t.Helper()
	ctx := context.Background()
	s, err := store.New(ctx, testdb.Private(t, name), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	return ctx, &Service{Store: s, Log: slog.New(slog.DiscardHandler), Config: cfg}
}

func isInvalid(err error) bool {
	_, ok := errors.AsType[*InvalidInputError](err)
	return ok
}

func draft(id string) *domain.Knowledge {
	return &domain.Knowledge{Type: domain.TypeMetrics, ID: id, Title: "t", Status: domain.StatusDraft, Body: "本文。\n"}
}

// If-Match names a version of a concept that exists (design docs 0030,
// 0064), so a conditional PUT on a free id is a 404 and creates nothing —
// and the dry run says the same. An unconditional one creates, and the
// dry run says it would.
func TestConditionalWriteOnAFreeIdCreatesNothingIntegration(t *testing.T) {
	ctx, svc := boundsService(t)
	run := testdb.Unique(t, "svcit-ifmatch-free-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	id := run + "/metric"
	version := "deadbeef"

	if _, _, _, err := svc.Plan(ctx, draft(id), actor, &version); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a conditional plan on a free id = %v, want ErrNotFound", err)
	}
	out, created, changed, err := svc.Plan(ctx, draft(id), actor, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !created || !changed || out == nil || out.ContentHash == "" {
		t.Errorf("a plan on a free id answered created=%v changed=%v (%+v), want a create", created, changed, out)
	}
	if _, err := svc.Get(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the plan wrote: %v", err)
	}

	if _, _, _, err := svc.Put(ctx, draft(id), actor, &version); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a conditional put on a free id = %v, want ErrNotFound", err)
	}
	if _, err := svc.Get(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the refused conditional put created the concept: %v", err)
	}
	if _, created, _, err := svc.Put(ctx, draft(id), actor, nil); err != nil || !created {
		t.Errorf("an unconditional put on a free id = created %v, %v; want a create", created, err)
	}
}

// The root is not a directory a move can name, as the source or as the
// destination (addressing.md: a directory move names one under the root).
func TestMovePrefixRefusesTheRootOnEitherSideIntegration(t *testing.T) {
	ctx, svc := boundsService(t)
	run := testdb.Unique(t, "svcit-moveroot-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	if _, err := svc.Create(ctx, draft(run+"/dir/a"), actor); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{run + "/dir", ""}, {"", run + "/elsewhere"}, {run + "/dir", "/"}} {
		if _, err := svc.MovePrefix(ctx, c[0], c[1], actor); !isInvalid(err) {
			t.Errorf("MovePrefix(%q, %q) = %v, want invalid input", c[0], c[1], err)
		}
	}
	if _, err := svc.Get(ctx, run+"/dir/a"); err != nil {
		t.Errorf("a refused move moved something: %v", err)
	}
}

// The free-form notes are bounded in characters (docs/spec/loop.md), as
// the OpenAPI maxLength a client validates against counts them: exactly
// the bound is kept, one character more is a 400 and nothing is
// recorded. The usage a report answers with is the concept's own after
// the report.
func TestNotesAreBoundedInCharactersIntegration(t *testing.T) {
	ctx, svc := boundsService(t)
	run := testdb.Unique(t, "svcit-notes-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	id := run + "/metric"
	if _, err := svc.Create(ctx, draft(id), actor); err != nil {
		t.Fatal(err)
	}
	// Japanese, so the bound is seen to be characters: 2000 of them is
	// 6000 bytes, three times what a byte bound would let through.
	full := strings.Repeat("あ", maxOutcomeNote)
	if _, err := svc.ReportOutcome(ctx, id, domain.EventFailed, full+"い"); !isInvalid(err) {
		t.Errorf("a note one character over = %v, want invalid input", err)
	}
	u, err := svc.ReportOutcome(ctx, id, domain.EventFailed, full)
	if err != nil {
		t.Fatalf("a note of exactly %d characters: %v", maxOutcomeNote, err)
	}
	if u.Failed != 1 || u.Worked != 0 {
		t.Errorf("the report answered worked=%d failed=%d, want the one failed report it recorded", u.Worked, u.Failed)
	}
	if len(u.Reports) != 1 || u.Reports[0].Note != full {
		t.Errorf("the answer did not carry the note it kept: %+v", u.Reports)
	}
	if u, err := svc.ReportOutcome(ctx, id, domain.EventWorked, ""); err != nil || u.Worked != 1 || u.Failed != 1 {
		t.Errorf("a second report answered %+v, %v; want worked=1 failed=1", u, err)
	}

	reason := strings.Repeat("理", maxRejectionNote)
	if err := svc.Delete(ctx, id, actor, nil, reason+"由"); !isInvalid(err) {
		t.Errorf("a rejection note one character over = %v, want invalid input", err)
	}
	if _, err := svc.Get(ctx, id); err != nil {
		t.Fatalf("the refused rejection deleted the concept: %v", err)
	}
	if err := svc.Delete(ctx, id, actor, nil, reason); err != nil {
		t.Errorf("a rejection note of exactly %d characters: %v", maxRejectionNote, err)
	}
}

// A turn kept from outside is refused rather than cut (design doc 0144
// §2), and the bound itself is kept whole.
func TestKeptTurnSQLAtTheBoundIntegration(t *testing.T) {
	ctx, svc := privateService(t, "turnsql", nil)
	ctx = httpauth.WithActor(ctx, domain.Actor{Kind: domain.ActorHuman, Name: "asker@example.co.jp"})
	sql := strings.Repeat("x", maxTurnSQL)
	if _, err := svc.KeepAgentTurn(ctx, TurnIn{Asked: "q", Read: []string{}, SQL: sql + "x"}); !isInvalid(err) {
		t.Errorf("sql one byte over = %v, want invalid input", err)
	}
	got, err := svc.KeepAgentTurn(ctx, TurnIn{Asked: "q", Read: []string{}, SQL: sql})
	if err != nil {
		t.Fatalf("sql of exactly %d bytes: %v", maxTurnSQL, err)
	}
	if got.ProposedSQL != sql {
		t.Errorf("the kept sql is %d bytes, want %d", len(got.ProposedSQL), len(sql))
	}
}

// The floor under the policy (design doc 0109 §3): on a deployment that
// names no administrator, the first rule is refused as a request the
// deployment cannot take (400) — nobody could undo it — whether the
// configuration is empty or absent. Writing the empty policy there is no
// rule at all, and lands.
func TestFirstRuleNeedsAnAdministratorIntegration(t *testing.T) {
	rule := []domain.AccessRule{{Prefix: "growth", Principal: domain.AnyPrincipal}}
	for _, c := range []struct {
		name string
		cfg  *config.Config
	}{{"no administrators", &config.Config{}}, {"no configuration", nil}} {
		t.Run(c.name, func(t *testing.T) {
			ctx, svc := privateService(t, "noadmin", c.cfg)
			actor := domain.Actor{Kind: domain.ActorHuman, Name: "ops@example.co.jp"}
			ctx = httpauth.WithActor(ctx, actor)
			if _, _, err := svc.SetPolicy(ctx, rule, actor, nil); !isInvalid(err) {
				t.Errorf("the first rule with nobody to undo it = %v, want invalid input", err)
			}
			if got, err := svc.Policy(ctx); err != nil || len(got.Rules) != 0 {
				t.Errorf("the refusal left %d rule(s), %v", len(got.Rules), err)
			}
			stored, version, err := svc.SetPolicy(ctx, nil, actor, nil)
			if err != nil {
				t.Fatalf("writing the empty policy: %v", err)
			}
			if len(stored) != 0 || version == "" {
				t.Errorf("the empty policy answered %d rule(s) and version %q", len(stored), version)
			}
		})
	}
}

// A prefix administrator's refusal names the rule it refused, and the
// root by the name the rest of the surface gives it — "/" — rather than
// as an empty string a reader cannot see.
func TestPrefixAdminRefusalNamesTheRootIntegration(t *testing.T) {
	f := newAccessFixture(t)
	lead := domain.Actor{Kind: domain.ActorHuman, Name: "lead@example.co.jp"}
	leadCtx := httpauth.WithActor(context.Background(), lead)
	v, err := f.svc.Policy(f.adminCtx)
	if err != nil {
		t.Fatal(err)
	}
	rules, version := v.Rules, v.Version
	rules = append(rules, domain.AccessRule{Prefix: f.prefix + "/growth", Principal: domain.PrincipalOf(lead), MayAdmin: true})
	if _, _, err := f.svc.SetPolicy(f.adminCtx, rules, f.admin, &version); err != nil {
		t.Fatal(err)
	}
	lv, err := f.svc.Policy(leadCtx)
	if err != nil {
		t.Fatal(err)
	}
	root := domain.AccessRule{Principal: domain.PrincipalOf(lead), MayWrite: true}
	_, _, err = f.svc.SetPolicy(leadCtx, append(lv.Rules, root), lead, &lv.Version)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("a root rule from a prefix administrator = %v, want ErrForbidden", err)
	}
	if !strings.Contains(err.Error(), `"/"`) {
		t.Errorf("the refusal does not name the root as \"/\": %v", err)
	}
}

// A listing reads one row past the page to tell a full page from the
// last (design doc 0050 §2.1): a listing exactly the limit long hands
// out no cursor, and one row longer does.
func TestAListingExactlyTheLimitLongHasNoCursorIntegration(t *testing.T) {
	ctx, svc := boundsService(t)
	run := testdb.Unique(t, "svcit-listlimit-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	for _, n := range []string{"a", "b"} {
		if _, err := svc.Create(ctx, draft(run+"/"+n), actor); err != nil {
			t.Fatal(err)
		}
	}
	f := store.Filter{Prefixes: []string{run}}
	page, err := svc.SearchOrList(ctx, "", "", "", f, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Hits) != 2 || page.Cursor != "" {
		t.Errorf("a listing of exactly the limit = %d hit(s), cursor %q; want 2 and no cursor", len(page.Hits), page.Cursor)
	}
	page, err = svc.SearchOrList(ctx, "", "", "", f, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Hits) != 1 || page.Cursor == "" {
		t.Errorf("a listing one longer than the limit = %d hit(s), cursor %q; want 1 and a cursor", len(page.Hits), page.Cursor)
	}
}

// A directory's description is shown where the directory is listed
// (decision 0154): browsing its parent carries it.
func TestBrowseShowsDirectoryDescriptionsIntegration(t *testing.T) {
	ctx, svc := boundsService(t)
	run := testdb.Unique(t, "svcit-browsedesc-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	for _, id := range []string{run + "/described/a", run + "/plain/b"} {
		if _, err := svc.Create(ctx, draft(id), actor); err != nil {
			t.Fatal(err)
		}
	}
	set := map[string]string{run + "/described": "売上の定義"}
	if err := svc.Store.KeepIndex(ctx, set, nil, actor); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = svc.Store.KeepIndex(context.Background(), map[string]string{run + "/described": ""}, nil, actor)
	})
	lvl, err := svc.Browse(ctx, run, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range lvl.Dirs {
		got[d.Name] = d.Description
	}
	if len(got) != 2 || got["described"] != "売上の定義" || got["plain"] != "" {
		t.Errorf("directories = %v, want described with its description and plain with none", got)
	}
}

// The stats window: days counts back from now — an outcome reported now
// falls inside one day — the bound itself is accepted, and the turns are
// counted in the same window.
func TestStatsWindowCountsBackFromNowIntegration(t *testing.T) {
	ctx, svc := privateService(t, "statswin", nil)
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test@example.co.jp"}
	ctx = httpauth.WithActor(ctx, actor)
	if _, err := svc.Create(ctx, draft("metrics/a"), actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReportOutcome(ctx, "metrics/a", domain.EventWorked, ""); err != nil {
		t.Fatal(err)
	}
	if id, _ := svc.RecordAgentTurn(ctx, store.NewAgentTurn{Asked: "q", Latest: "q"}); id == "" {
		t.Fatal("the turn was not kept")
	}
	for _, days := range []int{1, maxStatsWindow} {
		st, err := svc.Stats(ctx, days, nil)
		if err != nil {
			t.Fatalf("Stats(%d): %v", days, err)
		}
		if st.WindowDays != days {
			t.Errorf("Stats(%d) answered window %d", days, st.WindowDays)
		}
		if st.Outcomes.Worked != 1 {
			t.Errorf("Stats(%d) counted %d worked report(s), want the one made now", days, st.Outcomes.Worked)
		}
		if st.Agent == nil || st.Agent.Turns == nil || st.Agent.Turns.Count != 1 {
			t.Errorf("Stats(%d) agent = %+v, want the one turn kept now", days, st.Agent)
		}
	}
}

// A deployment with somewhere for file bytes says files are on, and then
// has no variable to name.
func TestStatsSaysFilesAreOnWithABlobStoreIntegration(t *testing.T) {
	ctx, svc := privateService(t, "statsfiles", nil)
	svc.Store.UseBlobStore(svc.Store.PostgresBlobs())
	st, err := svc.Stats(ctx, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Files == nil || !st.Files.Enabled || st.Files.Variable != "" {
		t.Errorf("files = %+v, want enabled and no variable", st.Files)
	}
}

// The agent's variable is the operator's half of the answer (design doc
// 0131's rule for files, applied to the agent): a caller who holds the
// whole bundle is told it, a scoped caller is not.
func TestStatsNamesTheAgentVariableOnlyToAnAdministratorIntegration(t *testing.T) {
	f := newAccessFixture(t)
	for _, c := range []struct {
		name    string
		ctx     context.Context
		wantVar string
	}{
		{"administrator", f.adminCtx, "OCHAKAI_AGENT"},
		{"scoped caller", f.readCt, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := f.svc.Stats(c.ctx, 1, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Agent == nil || got.Agent.Enabled || got.Agent.Variable != c.wantVar {
				t.Errorf("agent = %+v, want disabled with variable %q", got.Agent, c.wantVar)
			}
		})
	}
}

// A `.md` with no `type` is not a concept (OKF SPEC §3.2) and is stored as
// the file it is, at the path it was written to, whether it has no
// frontmatter or a frontmatter without a type (decision 0162).
func TestAMarkdownFileWithoutATypeIsStoredAsAFileIntegration(t *testing.T) {
	ctx, svc := privateService(t, "mdfile", nil)
	svc.Store.UseBlobStore(svc.Store.PostgresBlobs())
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	for p, body := range map[string]string{
		"docs/README.md": "# 読んでください\n",
		"docs/notes.md":  "---\ntitle: メモ\n---\n\n本文。\n",
	} {
		att, created, err := svc.PutFile(ctx, p, []byte(body), actor)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if !created || att.Path != p {
			t.Errorf("%s: created=%v path=%q", p, created, att.Path)
		}
		if _, data, err := svc.GetFile(ctx, p); err != nil || string(data) != body {
			t.Errorf("%s read back as %q, %v", p, data, err)
		}
		if _, err := svc.Get(ctx, strings.TrimSuffix(p, ".md")); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s became a concept: %v", p, err)
		}
	}
}
