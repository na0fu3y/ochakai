package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/embed"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// TestVerificationStandsUntilTheContentMovesIntegration pins design doc
// 0138 end to end: the trust tier is derived from the verifications that
// stand — the rows at or after the last meaningful change — so an edit or
// a move returns a confirmed concept to unverified, the edited queue
// holds it, and a re-verification takes it back out. The ledger itself
// never shrinks: what lapses is the claim about the current content.
func TestVerificationStandsUntilTheContentMovesIntegration(t *testing.T) {
	ctx := context.Background()
	svc := newIntegrationService(t, ctx)
	human := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer@example.co.jp"}

	prefix := uid(t, "standit")
	id := prefix + "/metric"
	filter := store.Filter{Prefixes: []string{prefix}}
	edited := func() int64 {
		t.Helper()
		q, err := svc.Store.QueueCounts(ctx, filter)
		if err != nil {
			t.Fatalf("QueueCounts: %v", err)
		}
		return q.Edited
	}
	trust := func(id string) domain.Trust {
		t.Helper()
		k, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatalf("Get(%s): %v", id, err)
		}
		return k.Trust
	}

	entry := func(body string) *domain.Knowledge {
		return &domain.Knowledge{Type: domain.TypeMetrics, ID: id, Title: "売上", Body: body}
	}
	if _, err := svc.Create(ctx, entry("受注合計。"), human); err != nil {
		t.Fatal(err)
	}
	// A never-verified neighbour: unverified, but with no ledger row it
	// belongs in no queue — the edited queue is "confirmed once, not as
	// it stands", not "unverified".
	if _, err := svc.Create(ctx, &domain.Knowledge{
		Type: domain.TypeInsights, ID: prefix + "/note", Body: "未検証のまま。"}, human); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Verify(ctx, id, human, nil); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got := trust(id); got != domain.TrustHuman {
		t.Fatalf("after verify: trust = %s, want %s", got, domain.TrustHuman)
	}
	if n := edited(); n != 0 {
		t.Fatalf("after verify: edited queue = %d, want 0", n)
	}

	// An edit replaces the confirmed content, so the confirmation no
	// longer stands: the tier lapses, the ledger row stays, and the
	// concept enters the edited queue.
	if _, _, err := svc.Update(ctx, entry("受注合計。返品は差し引く。"), human, nil); err != nil {
		t.Fatalf("Update: %v", err)
	}
	k, err := svc.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if k.Trust != domain.TrustUnverified {
		t.Errorf("after edit: trust = %s, want %s", k.Trust, domain.TrustUnverified)
	}
	if len(k.Verifications) != 1 {
		t.Errorf("after edit: ledger = %d rows, want the history kept", len(k.Verifications))
	}
	if n := edited(); n != 1 {
		t.Errorf("after edit: edited queue = %d, want 1 (the neighbour has no ledger row)", n)
	}

	// The trust filter answers in the same derivation: the lapsed concept
	// is unverified now, and the edited queue is its non-null-verified_at
	// prefix of the verification-age listing.
	hits, err := svc.SearchOrList(ctx, "", "verified_at", "",
		store.Filter{Prefixes: []string{prefix}, Trust: []domain.Trust{domain.TrustUnverified}}, 10)
	if err != nil {
		t.Fatalf("SearchOrList: %v", err)
	}
	if len(hits.Hits) != 2 || hits.Hits[0].ID != id || hits.Hits[0].VerifiedAt == nil {
		t.Errorf("trust=unverified listing = %+v, want the lapsed concept first with its verified_at, then the tail", hits.Hits)
	}

	// The stats tally shares the derivation (a tally that disagreed with
	// the filter would be worse than none).
	st, err := svc.Store.Stats(ctx, time.Now().Add(-time.Hour), []string{prefix})
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if st.Concepts.Trust[string(domain.TrustHuman)] != 0 ||
		st.Concepts.Trust[string(domain.TrustUnverified)] != 2 {
		t.Errorf("stats trust after edit = %v, want 0 human-reviewed / 2 unverified", st.Concepts.Trust)
	}
	if st.Queues.Edited != 1 {
		t.Errorf("stats queues.edited = %d, want the feed's own count", st.Queues.Edited)
	}

	// Re-verifying the current content restores the tier and empties the
	// queue — the loop's exit.
	if _, err := svc.Verify(ctx, id, human, nil); err != nil {
		t.Fatalf("re-verify: %v", err)
	}
	if got := trust(id); got != domain.TrustHuman {
		t.Errorf("after re-verify: trust = %s, want %s", got, domain.TrustHuman)
	}
	if n := edited(); n != 0 {
		t.Errorf("after re-verify: edited queue = %d, want 0", n)
	}
}

// TestMoveLapsesVerificationsIntegration pins the move half of design doc
// 0138: a move reassigns who the content stands by (design doc 0036
// §3.3), so the moved concept's verifications no longer stand — and
// neither do a referrer's, whose body the move rewrote.
func TestMoveLapsesVerificationsIntegration(t *testing.T) {
	ctx := context.Background()
	svc := newIntegrationService(t, ctx)
	human := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer@example.co.jp"}

	prefix := uid(t, "mvlapse")
	metric, referrer := prefix+"/metric", prefix+"/insight"
	for _, k := range []*domain.Knowledge{
		{Type: domain.TypeMetrics, ID: metric, Title: "売上", Body: "受注合計。"},
		{Type: domain.TypeInsights, ID: referrer, Title: "読み方",
			Body: "[売上](/" + metric + ".md) の注意点。"},
	} {
		if _, err := svc.Create(ctx, k, human); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{metric, referrer} {
		if _, err := svc.Verify(ctx, id, human, nil); err != nil {
			t.Fatalf("Verify(%s): %v", id, err)
		}
	}

	movedTo := prefix + "/net-revenue"
	if _, err := svc.Move(ctx, metric, movedTo, human); err != nil {
		t.Fatalf("Move: %v", err)
	}
	for _, id := range []string{movedTo, referrer} {
		k, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatalf("Get(%s): %v", id, err)
		}
		if k.Trust != domain.TrustUnverified {
			t.Errorf("%s after the move: trust = %s, want %s (the move rewrote its content)",
				id, k.Trust, domain.TrustUnverified)
		}
		if len(k.Verifications) == 0 {
			t.Errorf("%s after the move: ledger emptied, want the history kept", id)
		}
	}
	q, err := svc.Store.QueueCounts(ctx, store.Filter{Prefixes: []string{prefix}})
	if err != nil {
		t.Fatal(err)
	}
	if q.Edited != 2 {
		t.Errorf("edited queue after the move = %d, want both lapsed concepts", q.Edited)
	}
}

// TestVerifyStandsOnSkewedClocksIntegration pins the clamp in
// store.Verify: content_changed_at is stamped from the application clock
// and the verification from the database's, and a database running
// behind must not record a fresh verification that fails the standing
// comparison it exists to pass. The test writes a content change dated
// in the near future — a stand-in for the skew — and verifies.
func TestVerifyStandsOnSkewedClocksIntegration(t *testing.T) {
	ctx := context.Background()
	svc := newIntegrationService(t, ctx)
	human := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer@example.co.jp"}

	id := uid(t, "skewit")
	if _, err := svc.Create(ctx, &domain.Knowledge{
		Type: domain.TypeMetrics, ID: id, Title: "clock", Body: "v1"}, human); err != nil {
		t.Fatal(err)
	}
	// Push content_changed_at ahead of any clock the database will read.
	conn, err := pgx.Connect(ctx, testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx,
		`UPDATE object SET content_changed_at = now() + interval '2 seconds' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Verify(ctx, id, human, nil); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	k, err := svc.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if k.Trust != domain.TrustHuman {
		t.Errorf("verification under clock skew does not stand: trust = %s, want %s",
			k.Trust, domain.TrustHuman)
	}
}

// TestVerifyPublishesADraftIntegration pins decision 0157: verifying a
// draft publishes it as stable — as an edit by the verifier, with the
// writer's bytes kept — and the verification stands for what is served.
// The review queue used to verify and then edit the status, which is a
// content change after the verification, so an accepted draft came out
// stable and unverified and landed in the edited queue.
func TestVerifyPublishesADraftIntegration(t *testing.T) {
	ctx := context.Background()
	svc := newIntegrationService(t, ctx)
	agent := domain.Actor{Kind: domain.ActorProcess, Name: "analysis-agent"}
	human := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer@example.co.jp"}

	prefix := uid(t, "publish")
	id := prefix + "/metric"
	doc := "---\ntype: Metric\n# the window is still open\nstatus: draft\ntitle: リピート購入率\n---\n\n以前にも買った客の割合。\n"
	d, _, err := okf.Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	k := d.Knowledge
	k.ID = id
	if _, err := svc.Create(ctx, &k, agent); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Verify(ctx, id, human, nil)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.Status != domain.StatusStable || got.Trust != domain.TrustHuman {
		t.Fatalf("after verify: status %s, trust %s; want stable, %s", got.Status, got.Trust, domain.TrustHuman)
	}
	if !strings.Contains(got.Doc, "# the window is still open\nstatus: stable\n") {
		t.Errorf("the document was rebuilt rather than edited in place:\n%s", got.Doc)
	}
	if got.CreatedBy != agent {
		t.Errorf("created_by = %v, want the drafting agent kept", got.CreatedBy)
	}
	q, err := svc.Store.QueueCounts(ctx, store.Filter{Prefixes: []string{prefix}})
	if err != nil {
		t.Fatal(err)
	}
	if q.Edited != 0 || q.Drafts != 0 {
		t.Errorf("queues after verify: drafts %d, edited %d; want both empty", q.Drafts, q.Edited)
	}

	// A re-check of a stable concept edits nothing: the ETag stays put.
	again, err := svc.Verify(ctx, id, human, nil)
	if err != nil {
		t.Fatalf("re-verify: %v", err)
	}
	if again.ContentHash != got.ContentHash {
		t.Errorf("re-verifying a stable concept moved its content hash")
	}
}

// interleavingEmbedder runs *between the first time a document is
// embedded after it is set, then fails the embedding. Service.Update
// embeds synchronously once its write has landed, so this is where a test
// can put an edit between the two writes a draft verification makes
// without a hook in the code under test. The failure is one
// updateEmbedding already tolerates: the concept stays findable
// lexically.
type interleavingEmbedder struct{ between *func() }

func (e interleavingEmbedder) Model() string { return "interleaving" }

func (e interleavingEmbedder) Embed(_ context.Context, task embed.Task, _ []string) ([][]float32, error) {
	if f := *e.between; f != nil && task == embed.TaskDocument {
		*e.between = nil
		f()
	}
	return nil, errors.New("the interleaving embedder embeds nothing")
}

// TestVerifyPinsTheRulingToThePublishedDraftIntegration pins that a
// ruling on a draft is on the content its publishing edit stored, with
// or without If-Match. An edit by somebody else landing between the
// publish and the verification is content the verifier never saw (P1):
// the ruling fails with ErrConflict and the edit stands unverified, where
// it used to receive the human verification.
func TestVerifyPinsTheRulingToThePublishedDraftIntegration(t *testing.T) {
	ctx := context.Background()
	base := newIntegrationService(t, ctx)
	var between func()
	svc := &Service{Store: base.Store, Embedder: interleavingEmbedder{&between}, Log: slog.New(slog.DiscardHandler)}
	agent := domain.Actor{Kind: domain.ActorProcess, Name: "analysis-agent"}
	human := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer@example.co.jp"}
	editor := domain.Actor{Kind: domain.ActorHuman, Name: "editor@example.co.jp"}

	id := uid(t, "pinned") + "/metric"
	if _, err := svc.Create(ctx, &domain.Knowledge{
		Type: domain.TypeMetrics, ID: id, Title: "解約率", Status: domain.StatusDraft, Body: "当月の解約数 / 月初の契約数。",
	}, agent); err != nil {
		t.Fatal(err)
	}
	between = func() {
		if _, _, err := base.Update(ctx, &domain.Knowledge{
			Type: domain.TypeMetrics, ID: id, Title: "解約率", Status: domain.StatusStable, Body: "当月の解約数 / 月末の契約数。",
		}, editor, nil); err != nil {
			t.Errorf("the interleaved edit: %v", err)
		}
	}

	if _, err := svc.Verify(ctx, id, human, nil); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("Verify across an interleaved edit: %v, want ErrConflict", err)
	}
	if between != nil {
		t.Fatal("the publishing edit embedded nothing, so no edit was interleaved")
	}
	k, err := svc.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(k.Body, "月末") || k.UpdatedBy != editor {
		t.Fatalf("the interleaved edit is not what stands: updated_by %v, body %q", k.UpdatedBy, k.Body)
	}
	if len(k.Verifications) != 0 || k.Trust != domain.TrustUnverified {
		t.Errorf("content the verifier never saw: %d verifications, trust %s; want none, %s",
			len(k.Verifications), k.Trust, domain.TrustUnverified)
	}
}

// TestVerifyIfMatchIntegration pins the precondition a verification
// takes: a stale version records nothing, and on a draft it publishes
// nothing either, while the current version of a draft publishes and
// verifies it.
func TestVerifyIfMatchIntegration(t *testing.T) {
	ctx := context.Background()
	svc := newIntegrationService(t, ctx)
	writer := domain.Actor{Kind: domain.ActorProcess, Name: "analysis-agent"}
	human := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer@example.co.jp"}
	prefix := uid(t, "verifyifmatch")

	// write creates id, or edits it once it exists, and returns the
	// version stored.
	write := func(id string, status domain.Status, body string) string {
		t.Helper()
		k := &domain.Knowledge{Type: domain.TypeMetrics, ID: id, Title: "粗利", Status: status, Body: body}
		if _, err := svc.Get(ctx, id); errors.Is(err, store.ErrNotFound) {
			if _, err := svc.Create(ctx, k, writer); err != nil {
				t.Fatal(err)
			}
		} else if _, _, err := svc.Update(ctx, k, writer, nil); err != nil {
			t.Fatal(err)
		}
		got, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return got.ContentHash
	}

	t.Run("a stale version of a stable concept records nothing", func(t *testing.T) {
		id := prefix + "/stable"
		stale := write(id, domain.StatusStable, "売上 - 原価。")
		current := write(id, domain.StatusStable, "売上 - 売上原価。")
		if _, err := svc.Verify(ctx, id, human, &stale); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("Verify with a stale If-Match: %v, want ErrConflict", err)
		}
		k, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(k.Verifications) != 0 || k.ContentHash != current {
			t.Errorf("a refused ruling: %d verifications, version moved %v; want none, unmoved",
				len(k.Verifications), k.ContentHash != current)
		}
	})

	t.Run("the current version of a draft publishes and verifies it", func(t *testing.T) {
		id := prefix + "/draft-current"
		current := write(id, domain.StatusDraft, "売上 - 原価。")
		k, err := svc.Verify(ctx, id, human, &current)
		if err != nil {
			t.Fatalf("Verify with the current If-Match: %v", err)
		}
		if k.Status != domain.StatusStable || k.Trust != domain.TrustHuman {
			t.Errorf("after verify: status %s, trust %s; want stable, %s", k.Status, k.Trust, domain.TrustHuman)
		}
	})

	t.Run("a stale version of a draft publishes nothing", func(t *testing.T) {
		id := prefix + "/draft-stale"
		stale := write(id, domain.StatusDraft, "売上 - 原価。")
		current := write(id, domain.StatusDraft, "売上 - 売上原価。")
		if _, err := svc.Verify(ctx, id, human, &stale); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("Verify with a stale If-Match: %v, want ErrConflict", err)
		}
		k, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if k.Status != domain.StatusDraft || k.ContentHash != current || len(k.Verifications) != 0 {
			t.Errorf("a refused ruling on a draft: status %s, version moved %v, %d verifications; want draft, unmoved, none",
				k.Status, k.ContentHash != current, len(k.Verifications))
		}
	})
}
