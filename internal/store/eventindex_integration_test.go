package store

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// TestRecentCountsSkipSearchHits pins what migration 0064 bought: the
// recent counts the usage feeds rank by walk only the events they count,
// not every search hit the concept collected in the window.
//
// A search records a hit for each id it returns, so on a base with real
// search traffic nearly every row in knowledge_event is one, and the
// lateral visited each of them and its heap page to count the two events
// the FILTERs keep. The feeds slowed down with search traffic rather than
// with the queue (issue 1070). Reading the plan's row count is the test:
// a timing would pass on a fast machine and say nothing.
func TestRecentCountsSkipSearchHits(t *testing.T) {
	ctx := context.Background()
	s := newSearchStore(t, ctx)
	run := testdb.Unique(t, "evidx")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}

	busy, quiet := run+"/busy", run+"/quiet"
	for _, id := range []string{busy, quiet} {
		k := &domain.Knowledge{
			Type: domain.TypeInsights, ID: id, Title: id, Body: "b",
			Status: domain.StatusDraft, CreatedBy: actor,
		}
		if err := s.Create(ctx, k, false); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	// The shape of the reported base: search hits spread through the
	// window and outnumbering everything else by fifty to one, a few
	// fetches and failures among them, and a worked report nothing ranks
	// on. The quiet concept was fetched more, so it leads the feed.
	const hits = 4000
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO knowledge_event (knowledge_id, event, actor_kind, actor_name, at)
		SELECT $1, 'search_hit', 'human', 'test',
		       now() - make_interval(secs => g * 1800)
		  FROM generate_series(1, $2::int) g`, busy, hits); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		id, event string
		n         int
	}{
		{busy, domain.EventFetched, 5}, {busy, domain.EventFailed, 2}, {busy, domain.EventWorked, 1},
		{quiet, domain.EventFetched, 9},
	} {
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO knowledge_event (knowledge_id, event, actor_kind, actor_name, at)
			SELECT $1, $2, 'human', 'test', now() - make_interval(days => g)
			  FROM generate_series(1, $3::int) g`, e.id, e.event, e.n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.pool.Exec(ctx, `ANALYZE knowledge_event`); err != nil {
		t.Fatal(err)
	}

	// The lateral exactly as the feeds join it, for the one concept.
	q := `EXPLAIN (ANALYZE, TIMING OFF, COSTS OFF) SELECT r.fetches, r.failed FROM object k` +
		fmt.Sprintf(recentLateral, 2) + ` WHERE k.id = $1`
	rows, err := s.pool.Query(ctx, q, busy, recentWindow())
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(lines, "\n")

	// PostgreSQL 17 prints `actual rows=7`, 18 prints `actual rows=7.00`.
	m := regexp.MustCompile(`knowledge_event_target_no_hits[^\n]*\(actual rows=([\d.]+) loops=1\)`).
		FindStringSubmatch(plan)
	if m == nil {
		t.Fatalf("the recent counts do not reach knowledge_event_target_no_hits; the plan was:\n%s\n"+
			"migration 0064 exists so this walk stops reading every search hit", plan)
	}
	got, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatalf("unreadable row count %q in:\n%s", m[1], plan)
	}
	if int(got) != 7 {
		t.Errorf("the index returned %v rows for a concept with 5 fetches and 2 failures among %d search hits; "+
			"want 7\n%s", got, hits, plan)
	}

	// And the counts are the ones the FILTERs gave before: naming the
	// events narrows the walk, not the answer.
	u, err := s.Usage(ctx, busy)
	if err != nil {
		t.Fatal(err)
	}
	if u.Recent.Fetches != 5 || u.Recent.Failed != 2 {
		t.Errorf("recent usage = %d fetches, %d failed; want 5 and 2", u.Recent.Fetches, u.Recent.Failed)
	}
	feed, err := s.ListByUsage(ctx, Filter{Prefixes: []string{run}}, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(feed) != 2 || feed[0].ID != quiet || feed[1].ID != busy {
		t.Fatalf("usage feed = %v; want %s then %s", hitIDs(feed), quiet, busy)
	}
	if r := feed[1].Usage.Recent; r.Fetches != 5 || r.Failed != 2 {
		t.Errorf("the feed's recent usage for %s = %d fetches, %d failed; want 5 and 2", busy, r.Fetches, r.Failed)
	}
}

func hitIDs(hits []domain.SearchHit) []string {
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	return ids
}
