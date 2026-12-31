package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// privateStore is a migrated store over a database of its own, for what
// a prefix in the shared one cannot isolate: whole-table tallies, the
// pruning that deletes by age across every row, and files, whose bytes
// other packages' export scans would otherwise meet.
func privateStore(t *testing.T, name string) (context.Context, *Store, string) {
	t.Helper()
	ctx := context.Background()
	url := testdb.Private(t, name)
	s, err := New(ctx, url, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	return ctx, s, url
}

// A file's history is its own ledger (design doc 0046 §3.1): deleting it
// leaves a delete revision naming who did it, on top of the create — the
// removal is an event about the object, not the end of its record. And a
// file is named by its last segment, however deep it sits.
func TestFileDeleteIsRecordedAndNestedFilesAreNamedIntegration(t *testing.T) {
	ctx, s, _ := privateStore(t, "filerev")
	s.UseBlobStore(s.PostgresBlobs())
	writer := domain.Actor{Kind: domain.ActorHuman, Name: "writer"}
	remover := domain.Actor{Kind: domain.ActorHuman, Name: "remover"}
	p := "sales/2026/q1/orders.csv"

	att, _, err := s.PutFile(ctx, p, "text/csv", []byte("a,b\n"), writer)
	if err != nil {
		t.Fatal(err)
	}
	if att.Name != "orders.csv" {
		t.Errorf("PutFile named it %q, want orders.csv", att.Name)
	}
	meta, err := s.GetFileMeta(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "orders.csv" || meta.Path != p {
		t.Errorf("GetFileMeta = name %q path %q", meta.Name, meta.Path)
	}

	if err := s.DeleteFile(ctx, p, remover); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFile(ctx, p, remover); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting it again = %v, want ErrNotFound", err)
	}
	revs, err := s.ListRevisionsAt(ctx, p, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 2 || revs[0].Change != "delete" || revs[0].ChangedBy.Name != remover.Name ||
		revs[1].Change != "create" || revs[1].ChangedBy.Name != writer.Name {
		t.Errorf("the file's history = %+v, want delete by remover on top of create by writer", revs)
	}
}

// An export cannot carry files from a deployment with nowhere to read
// their bytes, and says so rather than writing an archive whose index
// names files it does not hold. A base with no files exports fine.
func TestExportFileMetaWithoutABlobStoreIntegration(t *testing.T) {
	ctx, s, url := privateStore(t, "exportnoblob")
	bare, err := New(ctx, url, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bare.Close)

	snap, err := bare.BeginExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if files, err := snap.FileMeta(ctx, ""); err != nil || len(files) != 0 {
		t.Errorf("a base with no files = %d file(s), %v; want none and no error", len(files), err)
	}
	snap.Close(ctx)

	s.UseBlobStore(s.PostgresBlobs())
	if _, _, err := s.PutFile(ctx, "data/x.csv", "text/csv", []byte("a\n"), domain.Actor{Kind: domain.ActorHuman, Name: "t"}); err != nil {
		t.Fatal(err)
	}
	snap, err = bare.BeginExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close(ctx)
	if _, err := snap.FileMeta(ctx, ""); !errors.Is(err, ErrNoBlobStore) {
		t.Errorf("files with no blob store = %v, want ErrNoBlobStore", err)
	}
}

// A level exactly the cap wide is one whole page — not truncated, and no
// cursor onto nothing (docs/spec/addressing.md; design doc 0050 §2.1) —
// and the files of a level are capped and paged the way its concepts are.
func TestBrowseCapIsExactIntegration(t *testing.T) {
	ctx, s, _ := privateStore(t, "browsecap")
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO object (path, id, type, title, description, body, status,
		                    created_by_kind, created_by_name, updated_by_kind, updated_by_name)
		SELECT 'full/' || to_char(n, 'FM0000') || '.md', 'full/' || to_char(n, 'FM0000'),
		       'Metric', '', '', '', 'stable', 'human', 't', 'human', 't'
		  FROM generate_series(1, $1::int) n`, MaxBrowseEntries); err != nil {
		t.Fatal(err)
	}
	insertFiles := func(dir string, n int) {
		t.Helper()
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO object (path, type, title, body, blob_hash, size, media_type,
			                    created_by_kind, created_by_name, updated_by_kind, updated_by_name)
			SELECT $1 || '/' || to_char(n, 'FM0000') || '.csv', '', '', '', 'h', 1, 'text/csv',
			       'human', 't', 'human', 't'
			  FROM generate_series(1, $2::int) n`, dir, n); err != nil {
			t.Fatal(err)
		}
	}
	insertFiles("files", MaxBrowseEntries)
	insertFiles("morefiles", MaxBrowseEntries+1)

	lvl, err := s.Browse(ctx, "full/", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lvl.Concepts) != MaxBrowseEntries || lvl.Truncated || lvl.MoreConcepts {
		t.Errorf("a level of exactly %d concepts = %d, truncated=%v more=%v; want all of them on one page",
			MaxBrowseEntries, len(lvl.Concepts), lvl.Truncated, lvl.MoreConcepts)
	}

	lvl, err = s.Browse(ctx, "files/", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lvl.Files) != MaxBrowseEntries || lvl.Truncated || lvl.MoreFiles {
		t.Errorf("a level of exactly %d files = %d, truncated=%v more=%v; want all of them on one page",
			MaxBrowseEntries, len(lvl.Files), lvl.Truncated, lvl.MoreFiles)
	}
	if lvl.Files[0].Name != "0001.csv" {
		t.Errorf("first file named %q, want 0001.csv", lvl.Files[0].Name)
	}

	lvl, err = s.Browse(ctx, "morefiles/", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lvl.Files) != MaxBrowseEntries || !lvl.Truncated || !lvl.MoreFiles || lvl.MoreConcepts {
		t.Fatalf("a level of %d files = %d, truncated=%v moreFiles=%v moreConcepts=%v",
			MaxBrowseEntries+1, len(lvl.Files), lvl.Truncated, lvl.MoreFiles, lvl.MoreConcepts)
	}
	last := lvl.Files[len(lvl.Files)-1].Path
	next, err := s.Browse(ctx, "morefiles/", &BrowseAfter{Files: &last}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Files) != 1 || next.MoreFiles || next.Files[0].Path <= last {
		t.Errorf("the next page of files = %+v, want the one file after %s", next.Files, last)
	}
}

// Raw events, misses, the drop counts and the agent's turns are kept 180
// days (docs/spec/loop.md) — older ones are pruned and newer ones are
// not — while the running totals survive the prune.
func TestRawEventsArePrunedAfter180DaysIntegration(t *testing.T) {
	ctx, s, _ := privateStore(t, "prune")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "t"}
	k := &domain.Knowledge{Type: domain.TypeMetrics, ID: "m/a", Title: "a", Status: domain.StatusDraft, CreatedBy: actor}
	if err := s.Create(ctx, k, false); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO knowledge_event (knowledge_id, event, actor_kind, actor_name, at) VALUES
		   ('m/a', 'fetched', 'human', 't', now() - interval '181 days'),
		   ('m/a', 'fetched', 'human', 't', now() - interval '179 days')`,
		`INSERT INTO search_miss (query, normalized, actor_kind, actor_name, at) VALUES
		   ('old', 'old', 'human', 't', now() - interval '181 days'),
		   ('new', 'new', 'human', 't', now() - interval '179 days')`,
		`INSERT INTO usage_drop (at, events, misses) VALUES
		   (now() - interval '181 days', 1, 0), (now() - interval '179 days', 1, 0)`,
	} {
		if _, err := s.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, age := range []string{"181 days", "179 days"} {
		id, err := s.RecordAgentTurn(ctx, NewAgentTurn{Actor: actor, Asked: "q", Latest: "q"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, `UPDATE agent_turn SET at = now() - $2::interval WHERE id = $1`, id, age); err != nil {
			t.Fatal(err)
		}
	}

	// A conversation is the asker's to delete and has no age (decision 0176).
	conv, err := s.RecordAgentTurn(ctx, NewAgentTurn{Actor: actor, Conversation: "c", Asked: "q", Latest: "q"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE agent_turn SET at = now() - interval '900 days' WHERE id = $1`, conv); err != nil {
		t.Fatal(err)
	}

	// Recording the turns pruned already — before they were aged — and a
	// prune runs at most once a day, so the clock is wound back to let
	// the next deliberate write prune again.
	s.lastEventPrune.Store(0)
	if err := s.RecordOutcome(ctx, domain.EventWorked, actor, "m/a", ""); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{
		// The recent fetch and the outcome just reported.
		"knowledge_event": 2, "search_miss": 1, "usage_drop": 1, "(SELECT * FROM agent_turn WHERE conversation = '') loose": 1,
	} {
		var n int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s holds %d row(s) after the prune, want %d", table, n, want)
		}
		var old int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE at < now() - interval '180 days'`).Scan(&old); err != nil {
			t.Fatal(err)
		}
		if old != 0 {
			t.Errorf("%s kept %d row(s) older than 180 days", table, old)
		}
	}
	if _, err := s.AgentTurn(ctx, conv); err != nil {
		t.Errorf("a turn of a conversation went with the prune: %v", err)
	}
}

// What a flush could not write is counted, and the count reaches the
// table the stats read (design doc 0029 §3.1, migration 0038): a batch of
// misses that fails is counted as dropped misses even when there are no
// events to write beside it, and a failing batch of events as events.
// The misses fail on their own and do not take the events with them.
func TestFailedFlushesAreCountedIntegration(t *testing.T) {
	ctx, s, _ := privateStore(t, "drops")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "t"}
	// A NUL is the one byte PostgreSQL text refuses, so it fails the
	// batch it is in and nothing else.
	for _, q := range []string{"bad\x00one", "bad\x00two"} {
		if err := s.RecordMiss(ctx, q, q, actor); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.FlushUsage(ctx); err == nil {
		t.Fatal("a batch of misses PostgreSQL refuses flushed without an error")
	}
	drops := func() (events, misses int64) {
		t.Helper()
		if err := s.pool.QueryRow(ctx, `SELECT COALESCE(sum(events), 0), COALESCE(sum(misses), 0) FROM usage_drop`).
			Scan(&events, &misses); err != nil {
			t.Fatal(err)
		}
		return events, misses
	}
	if e, m := drops(); e != 0 || m != 2 {
		t.Errorf("after a failed batch of misses, usage_drop says events=%d misses=%d; want 0 and 2", e, m)
	}

	k := &domain.Knowledge{Type: domain.TypeMetrics, ID: "m/a", Title: "a", Status: domain.StatusDraft, CreatedBy: actor}
	if err := s.Create(ctx, k, false); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEvents(ctx, domain.EventFetched, actor, []string{"m/a", "m/\x00", "m/a"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordMiss(ctx, "fine", "fine", actor); err != nil {
		t.Fatal(err)
	}
	if err := s.FlushUsage(ctx); err == nil {
		t.Fatal("a batch of events PostgreSQL refuses flushed without an error")
	}
	if e, m := drops(); e != 3 || m != 2 {
		t.Errorf("after a failed batch of events, usage_drop says events=%d misses=%d; want 3 and 2", e, m)
	}
	var kept int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM search_miss WHERE query = 'fine'`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 1 {
		t.Errorf("the miss beside a failed batch of events was not kept (%d row(s))", kept)
	}
}

// The concept tallies sum every group a key appears in — stable is
// reached through two tiers here — and count the concepts created since
// the window opened; the review trend is absent on a base nobody has
// ruled on and eight weeks long once somebody has (docs/spec/loop.md).
func TestStatsTalliesSumAcrossGroupsIntegration(t *testing.T) {
	ctx, s, _ := privateStore(t, "stattally")
	author := domain.Actor{Kind: domain.ActorHuman, Name: "author"}
	for _, k := range []*domain.Knowledge{
		{Type: domain.TypeMetrics, ID: "m/draft", Title: "d", Status: domain.StatusDraft, CreatedBy: author},
		{Type: domain.TypeMetrics, ID: "m/human", Title: "h", Status: domain.StatusStable, CreatedBy: author},
		{Type: domain.TypeMetrics, ID: "m/machine", Title: "m", Status: domain.StatusStable, CreatedBy: author},
	} {
		if err := s.Create(ctx, k, false); err != nil {
			t.Fatal(err)
		}
	}
	hour := time.Now().Add(-time.Hour)
	st, err := s.Stats(ctx, hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Review.Weekly != nil {
		t.Errorf("a base nobody has ruled on has a review trend: %+v", st.Review.Weekly)
	}

	if _, err := s.Verify(ctx, "m/human", domain.Actor{Kind: domain.ActorHuman, Name: "reviewer"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(ctx, "m/machine", domain.Actor{Kind: domain.ActorProcess, Name: "canary"}, nil); err != nil {
		t.Fatal(err)
	}
	st, err = s.Stats(ctx, hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := st.Concepts
	if c.Total != 3 || c.Created != 3 {
		t.Errorf("total=%d created=%d, want 3 and 3", c.Total, c.Created)
	}
	if c.Status[string(domain.StatusDraft)] != 1 || c.Status[string(domain.StatusStable)] != 2 {
		t.Errorf("status = %v, want draft 1 and stable 2", c.Status)
	}
	if c.Trust[string(domain.TrustHuman)] != 1 || c.Trust[string(domain.TrustMachine)] != 1 ||
		c.Trust[string(domain.TrustUnverified)] != 1 {
		t.Errorf("trust = %v, want one of each tier", c.Trust)
	}
	if len(st.Review.Weekly) != domain.ReviewTrendWeeks || st.Review.Verifications != 2 {
		t.Errorf("review = %d week(s), %d verification(s); want %d and 2",
			len(st.Review.Weekly), st.Review.Verifications, domain.ReviewTrendWeeks)
	}

	st, err = s.Stats(ctx, time.Now().Add(time.Hour), nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Concepts.Total != 3 || st.Concepts.Created != 0 {
		t.Errorf("a window opening after every create: total=%d created=%d, want 3 and 0",
			st.Concepts.Total, st.Concepts.Created)
	}
}
