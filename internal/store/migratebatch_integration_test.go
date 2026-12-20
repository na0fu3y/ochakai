package store

import (
	"fmt"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// The backfills work through their lists a batch at a time, and every row
// of a batch is converted and struck off — not only the first, and not
// only the ones that needed a change. The single-row tests beside each
// backfill cannot tell those apart; three rows can.
func TestBackfillsConvertEveryRowOfABatchIntegration(t *testing.T) {
	ctx, s, _ := privateStore(t, "backfillbatch")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	ids := []string{"m/a", "m/b", "m/c"}
	for i, id := range ids {
		k := &domain.Knowledge{Type: domain.TypeMetrics, ID: id, Title: fmt.Sprintf("t%d", i),
			Status: domain.StatusStable, Body: fmt.Sprintf("See [x](/m/target%d.md).", i), CreatedBy: actor}
		k.Links = domain.LinksFromBody(id, k.Body)
		if err := s.Create(ctx, k, false); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := s.pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("documents", func(t *testing.T) {
		if _, err := s.pool.Exec(ctx, `UPDATE object SET doc = '', content_hash = '' WHERE id IS NOT NULL`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, `UPDATE knowledge_revision SET doc = '',
			snapshot = '{"type":"Metric","id":"m/x","title":"old"}' WHERE id IS NOT NULL`); err != nil {
			t.Fatal(err)
		}
		if err := s.backfillDocuments(ctx); err != nil {
			t.Fatal(err)
		}
		if n := count(`SELECT count(*) FROM object WHERE id IS NOT NULL AND (doc = '' OR content_hash = '')`); n != 0 {
			t.Errorf("%d concept(s) left without a document", n)
		}
		if n := count(`SELECT count(*) FROM knowledge_revision WHERE id IS NOT NULL AND doc = ''`); n != 0 {
			t.Errorf("%d revision(s) left without a document", n)
		}
	})

	t.Run("edges", func(t *testing.T) {
		if _, err := s.pool.Exec(ctx, `UPDATE object SET links = '[]' WHERE id IS NOT NULL`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO edge_backfill (id) SELECT id FROM object WHERE id IS NOT NULL
			ON CONFLICT DO NOTHING`); err != nil {
			t.Fatal(err)
		}
		if err := s.backfillEdges(ctx); err != nil {
			t.Fatal(err)
		}
		if n := count(`SELECT count(*) FROM object WHERE id IS NOT NULL AND links = '[]'`); n != 0 {
			t.Errorf("%d concept(s) left with no links derived", n)
		}
		if n := count(`SELECT count(*) FROM edge_backfill`); n != 0 {
			t.Errorf("%d id(s) left on the edge list", n)
		}
	})

	t.Run("prefixed keys", func(t *testing.T) {
		// The middle one carries nothing to rename, and is struck off the
		// list all the same.
		for _, id := range []string{"m/a", "m/c"} {
			doc := "---\ntype: Metric\ntitle: t\nstatus: deprecated\nstatus_note: 古い\n---\n\n本文。\n"
			if _, err := s.pool.Exec(ctx, `UPDATE object SET doc = $2 WHERE id = $1`, id, doc); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO prefixed_key_backfill (id) SELECT id FROM object WHERE id IS NOT NULL
			ON CONFLICT DO NOTHING`); err != nil {
			t.Fatal(err)
		}
		if err := s.backfillPrefixedKeys(ctx); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"m/a", "m/c"} {
			var doc string
			if err := s.pool.QueryRow(ctx, `SELECT doc FROM object WHERE id = $1`, id).Scan(&doc); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(doc, "\nx-ochakai-status-note: 古い\n") {
				t.Errorf("%s was not renamed:\n%s", id, doc)
			}
		}
		if n := count(`SELECT count(*) FROM prefixed_key_backfill`); n != 0 {
			t.Errorf("%d id(s) left on the rename list", n)
		}
	})
}

// A base made at the migration that records a base's birth is one this
// binary made, not one that predates it (design doc 0147 §1.2): the
// comparison is strict at the boundary.
func TestPredatesGlobalEmbeddingAtTheBoundaryIntegration(t *testing.T) {
	ctx, s, _ := privateStore(t, "birthedge")
	for _, c := range []struct {
		born string
		want bool
	}{
		{birthRecorded, false},
		{"0052_the_one_before.sql", true},
		{"0054_the_one_after.sql", false},
	} {
		if _, err := s.pool.Exec(ctx, `UPDATE base_birth SET migration = $1`, c.born); err != nil {
			t.Fatal(err)
		}
		got, err := s.PredatesGlobalEmbedding(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("a base born at %s predates global embedding = %v, want %v", c.born, got, c.want)
		}
	}
}
