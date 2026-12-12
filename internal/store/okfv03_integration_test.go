package store

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// SPEC §5.5: a stale_after nobody can parse is never fresh. It is stored
// as a moment every now() is past, so it is in the stale_after feed —
// first, ahead of any real date — reads back as "malformed" rather than
// as a date nobody wrote, and a cursor resumes past it.
func TestIntegrationMalformedStaleAfterIsStale(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	run := testdb.Unique(t, "it-malformed-")
	actor := domain.Actor{Kind: "human", Name: "test"}
	create := func(name, doc string) string {
		d, _, err := okf.Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		k := d.Knowledge
		k.ID, k.Status = run+"/"+name, k.Lifecycle()
		k.CreatedBy, k.UpdatedBy = actor, actor
		if err := s.Create(ctx, &k, false); err != nil {
			t.Fatalf("create %s: %v", k.ID, err)
		}
		return k.ID
	}
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	dated := create("dated", "---\ntype: Insight\ntags: ["+run+"]\nstale_after: \""+past+"\"\n---\nb\n")
	bad := create("bad", "---\ntype: Insight\ntags: ["+run+"]\nstale_after: next quarter\n---\nb\n")

	feed, err := s.ListByStaleAfter(ctx, Filter{Tags: []string{run}}, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(feed))
	for i, k := range feed {
		ids[i] = k.ID
	}
	if want := []string{bad, dated}; !slices.Equal(ids, want) {
		t.Fatalf("stale feed = %v, want %v — the unreadable one first", ids, want)
	}
	if feed[0].StaleAfter != domain.StaleAfterMalformed {
		t.Errorf("stale_after read back as %q, want %q", feed[0].StaleAfter, domain.StaleAfterMalformed)
	}
	got, err := s.Get(ctx, bad)
	if err != nil {
		t.Fatal(err)
	}
	if got.StaleAfter != domain.StaleAfterMalformed || !strings.Contains(got.Doc, "stale_after: next quarter") {
		t.Errorf("get: stale_after %q, doc:\n%s", got.StaleAfter, got.Doc)
	}
	// A cursor positioned on the malformed row resumes after it.
	key := domain.StaleAfterMalformed
	rest, err := s.ListByStaleAfter(ctx, Filter{Tags: []string{run}}, &After{Keys: []*string{&key}, ID: bad}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 1 || rest[0].ID != dated {
		t.Errorf("after the malformed row: %v", rest)
	}
}

// SPEC §6.4: a path field that resolves to a concept is an edge, so the
// concept it names lists the one that names it among its backlinks.
func TestIntegrationPathFieldsAreBacklinks(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	run := testdb.Unique(t, "it-pathedge-")
	actor := domain.Actor{Kind: "human", Name: "test"}
	target := run + "/new metric"
	old := &domain.Knowledge{
		Type: domain.TypeMetrics, ID: run + "/old", Body: "b", Status: domain.StatusDeprecated,
		Attrs:     domain.Extra{domain.SupersededByKey: "./new%20metric.md"},
		CreatedBy: actor, UpdatedBy: actor,
	}
	old.Links = domain.DeriveLinks(old)
	if err := s.Create(ctx, old, false); err != nil {
		t.Fatal(err)
	}
	back, err := s.ListByAddress(ctx, Filter{LinksTo: target}, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 || back[0].ID != old.ID {
		t.Errorf("backlinks of %q = %v, want %s", target, back, old.ID)
	}
}

// Migration 0058's backfill reads what is already stored again: a row
// written before path fields were edges, and before an unreadable
// stale_after counted, gets both from its own document.
func TestIntegrationEdgeBackfill(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	run := testdb.Unique(t, "it-edgebackfill-")
	actor := domain.Actor{Kind: "human", Name: "test"}
	d, _, err := okf.Parse([]byte("---\ntype: Metric\nresource: ./target%20one.md\nstale_after: someday\n---\nb\n"))
	if err != nil {
		t.Fatal(err)
	}
	k := d.Knowledge
	k.ID, k.Status, k.CreatedBy, k.UpdatedBy = run+"/a", k.Lifecycle(), actor, actor
	if err := s.Create(ctx, &k, false); err != nil {
		t.Fatal(err)
	}
	// As an older release left it.
	if _, err := s.pool.Exec(ctx, `UPDATE object SET links='[]', stale_after=NULL WHERE id=$1`, k.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO edge_backfill (id) VALUES ($1) ON CONFLICT DO NOTHING`, k.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillEdges(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, k.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Link{{Target: run + "/target one", Text: "resource"}}
	if !slices.Equal(got.Links, want) || got.StaleAfter != domain.StaleAfterMalformed {
		t.Errorf("after the backfill: links %v, stale_after %q", got.Links, got.StaleAfter)
	}
	if got.ContentHash != k.ContentHash {
		t.Errorf("the backfill moved the content hash")
	}
}
