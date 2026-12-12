package store

import (
	"context"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A type is the producer's string as written (decision 0167): the column
// keeps a block scalar's lines and final break, a quoted value's
// surrounding space and a value past 128 bytes, and a type filter still
// finds each one the way FoldType spells the question — case and
// surrounding space folded, lines kept. Migration 0063 reads a type an
// earlier write trimmed back out of the frontmatter index.
func TestIntegrationATypeIsKeptAsWritten(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	unique := testdb.Unique(t, "it-rawtype")
	long := domain.Type(strings.Repeat("型", 100)) // 300 bytes
	for _, tc := range []struct {
		name   string
		typ    domain.Type
		asked  domain.Type // a spelling the filter must find it by
		column string      // what an earlier release indexed
	}{
		{"lines", "Data\nContract\n", "data\ncontract", "Data\nContract"},
		{"spaces", "  Runbook 　", "RUNBOOK", "Runbook"},
		{"long", long, " " + long + "\n", string(long)},
		{"agrees", domain.TypeMetrics, "metric", string(domain.TypeMetrics)},
	} {
		k := &domain.Knowledge{Type: tc.typ, ID: unique + "/" + tc.name,
			CreatedBy: domain.Actor{Kind: domain.ActorHuman, Name: "tanaka"}}
		if err := s.Create(ctx, k, false); err != nil {
			t.Fatal(err)
		}
		got, err := s.Get(ctx, k.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Type != tc.typ {
			t.Errorf("%s: stored type = %q, want %q", tc.name, got.Type, tc.typ)
		}
		rows, err := s.ListByAddress(ctx, Filter{Prefixes: []string{unique}, Types: []domain.Type{tc.asked}}, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].ID != k.ID {
			t.Errorf("%s: type=%q matched %d rows, want only %s", tc.name, tc.asked, len(rows), k.ID)
		}

		if _, err := s.pool.Exec(ctx, `UPDATE object SET type = $2 WHERE id = $1`, k.ID, tc.column); err != nil {
			t.Fatal(err)
		}
		mig, err := migrationFS.ReadFile("migrations/0063_any_type_okf_permits.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, string(mig)[strings.Index(string(mig), "UPDATE object"):]); err != nil {
			t.Fatal(err)
		}
		got, err = s.Get(ctx, k.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Type != tc.typ || !got.UpdatedAt.Equal(k.UpdatedAt) {
			t.Errorf("%s: after the backfill type = %q updated_at = %v, want %q and %v unchanged",
				tc.name, got.Type, got.UpdatedAt, tc.typ, k.UpdatedAt)
		}
	}
}
