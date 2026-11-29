package store

import (
	"context"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A status OKF does not define is the producer's word (SPEC §5.4,
// decision 0163): the column holds it as written, a filter finds it by
// that spelling, the tally counts it under it, and nothing that keys on
// one exact value — the drafts queue, curation — reads it as that
// value. The migration that dropped the column's check also restores
// the value for a row an earlier import had indexed as draft.
func TestIntegrationAStatusIsKeptAsWritten(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	// A run-unique status as well as a run-unique id: the tally below is
	// of the whole instance, which other packages share (CONTRIBUTING).
	unique := testdb.Unique(t, "it-rawstatus")
	status := domain.Status("retired " + unique)
	k := &domain.Knowledge{Type: domain.TypeMetrics, ID: unique + "/old", Status: status,
		CreatedBy: domain.Actor{Kind: domain.ActorHuman, Name: "tanaka"}}
	if err := s.Create(ctx, k, false); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, k.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != status || got.Curated() {
		t.Errorf("stored status = %q curated = %v, want %q and not curated", got.Status, got.Curated(), status)
	}

	scoped := Filter{Prefixes: []string{unique}}
	for _, tc := range []struct {
		status domain.Status
		want   int
	}{{status, 1}, {domain.StatusDraft, 0}, {domain.StatusStable, 0}, {domain.StatusDeprecated, 0}} {
		f := scoped
		f.Statuses = []domain.Status{tc.status}
		rows, err := s.ListByAddress(ctx, f, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != tc.want {
			t.Errorf("status=%q matched %d rows, want %d", tc.status, len(rows), tc.want)
		}
	}

	qc, err := s.QueueCounts(ctx, scoped)
	if err != nil {
		t.Fatal(err)
	}
	if qc.Drafts != 0 {
		t.Errorf("drafts queue = %d: a value OKF does not define is not a draft", qc.Drafts)
	}

	st, err := s.Stats(ctx, k.CreatedAt.AddDate(0, 0, -1), []string{unique})
	if err != nil {
		t.Fatal(err)
	}
	if st.Concepts.Status[string(status)] != 1 || st.Concepts.Status[string(domain.StatusStable)] != 0 ||
		st.Concepts.Status[string(domain.StatusDraft)] != 0 {
		t.Errorf("status tally = %v, want this concept under its own spelling", st.Concepts.Status)
	}

	// What 0.32.0 and earlier left behind: the document kept the value,
	// the column said draft. Migration 0059's backfill reads it back.
	if _, err := s.pool.Exec(ctx, `UPDATE object SET status = 'draft' WHERE id = $1`, k.ID); err != nil {
		t.Fatal(err)
	}
	mig, err := migrationFS.ReadFile("migrations/0059_a_status_is_the_producers_word.sql")
	if err != nil {
		t.Fatal(err)
	}
	backfill := string(mig)[strings.Index(string(mig), "UPDATE object"):]
	if _, err := s.pool.Exec(ctx, backfill); err != nil {
		t.Fatal(err)
	}
	got, err = s.Get(ctx, k.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != status || !got.UpdatedAt.Equal(k.UpdatedAt) {
		t.Errorf("after the backfill: status = %q updated_at = %v, want %q and %v unchanged",
			got.Status, got.UpdatedAt, status, k.UpdatedAt)
	}
}

// What 0059 could not restore (decision 0166): a value the parser then
// read as draft — more than one line, over 128 bytes — and a quoted one
// whose surrounding space it trimmed. Migration 0062 reads each back
// from the frontmatter index, which always held it exactly, and leaves
// a row whose column already agrees alone.
func TestIntegrationAnyStatusIsRestoredFromTheDocument(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	unique := testdb.Unique(t, "it-anystatus")
	for _, tc := range []struct {
		name   string
		status domain.Status
		column string // what an earlier release indexed
	}{
		{"lines", "in\nreview\n", "draft"},
		{"long", domain.Status(strings.Repeat("x", 300)), "draft"},
		{"spaces", "  retired  ", "retired"},
		{"agrees", domain.StatusDraft, string(domain.StatusDraft)},
	} {
		k := &domain.Knowledge{Type: domain.TypeMetrics, ID: unique + "/" + tc.name, Status: tc.status,
			CreatedBy: domain.Actor{Kind: domain.ActorHuman, Name: "tanaka"}}
		if err := s.Create(ctx, k, false); err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, `UPDATE object SET status = $2 WHERE id = $1`, k.ID, tc.column); err != nil {
			t.Fatal(err)
		}
		mig, err := migrationFS.ReadFile("migrations/0062_any_status_okf_permits.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, string(mig)[strings.Index(string(mig), "UPDATE object"):]); err != nil {
			t.Fatal(err)
		}
		got, err := s.Get(ctx, k.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != tc.status || !got.UpdatedAt.Equal(k.UpdatedAt) {
			t.Errorf("%s: after the backfill status = %q updated_at = %v, want %q and %v unchanged",
				tc.name, got.Status, got.UpdatedAt, tc.status, k.UpdatedAt)
		}
	}
}
