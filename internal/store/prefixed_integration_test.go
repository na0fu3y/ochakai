package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// Migration 0060 (decision 0164): a base's own documents move onto the
// x-ochakai- names — the stored claim block and status note, and in each
// revision the keys this instance appended — with the hash, the
// frontmatter index and the claim in attrs following the bytes. And the
// export form of what it produced still round-trips as unchanged.
func TestBackfillPrefixedKeys(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	id := testdb.Unique(t, "it-prefixed-") + "/revenue"
	k := &domain.Knowledge{Type: domain.TypeMetrics, ID: id, Title: "売上",
		Status: domain.StatusDeprecated, StatusNote: "置き換え済み", Body: "受注合計。", CreatedBy: actor}
	if err := s.Create(ctx, k, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(ctx, `DELETE FROM object WHERE id = $1`, id)
		_, _ = s.pool.Exec(ctx, `DELETE FROM knowledge_revision WHERE id = $1`, id)
	})

	// The row as the previous release stored it.
	const old = "---\n# 財務の定義\ntype: Metric\ntitle: 売上\nstatus: deprecated\nstatus_note: 置き換え済み\n" +
		"received:\n    generated:\n        at: \"2026-07-01T00:00:00Z\"\n        by: human:sato@example.co.jp\n" +
		"---\n\n受注合計。\n"
	const oldRev = "---\ntype: Metric\ntitle: 売上\n" +
		"generated:\n    by: process:sa\n    via: human:test\n    producer: cli/1\n    at: \"2026-07-01T00:00:00Z\"\n" +
		"created_by: human:test\n---\n\n受注合計。\n"
	attrs, _ := json.Marshal(map[string]any{"received": map[string]any{
		"generated": map[string]any{"at": "2026-07-01T00:00:00Z", "by": "human:sato@example.co.jp"}}})
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE object SET doc = $2, attrs = $3, content_hash = 'old' WHERE id = $1`, []any{id, old, attrs}},
		{`UPDATE knowledge_revision SET doc = $2 WHERE id = $1`, []any{id, oldRev}},
		{`INSERT INTO prefixed_key_backfill (id) VALUES ($1) ON CONFLICT DO NOTHING`, []any{id}},
		{`INSERT INTO prefixed_key_revision_backfill (path, rev)
		  SELECT path, rev FROM knowledge_revision WHERE id = $1 ON CONFLICT DO NOTHING`, []any{id}},
	} {
		if _, err := s.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.backfillPrefixedKeys(ctx); err != nil {
		t.Fatal(err)
	}

	var doc, hash string
	var fm, gotAttrs map[string]any
	if err := s.pool.QueryRow(ctx,
		`SELECT doc, content_hash, frontmatter, attrs FROM object WHERE id = $1`, id).
		Scan(&doc, &hash, &fm, &gotAttrs); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(old, "\nstatus_note:", "\nx-ochakai-status-note:", 1),
		"\nreceived:", "\nx-ochakai-received:", 1)
	if doc != want {
		t.Errorf("stored document:\n--- want ---\n%s\n--- got ---\n%s", want, doc)
	}
	if sum := sha256.Sum256([]byte(doc)); hash != hex.EncodeToString(sum[:]) {
		t.Errorf("content_hash = %q, not the hash of the stored bytes", hash)
	}
	if fm[okf.ClaimKey] == nil || fm["received"] != nil || fm[okf.StatusNoteKey] == nil {
		t.Errorf("frontmatter index did not follow the document: %v", fm)
	}
	if gotAttrs[okf.ClaimKey] == nil || gotAttrs["received"] != nil {
		t.Errorf("attrs did not follow the document: %v", gotAttrs)
	}

	revs, err := s.ListRevisions(ctx, id, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) == 0 {
		t.Fatal("no revision")
	}
	for _, w := range []string{"\n    x-ochakai-via: human:test\n", "\n    x-ochakai-producer: cli/1\n", "\nx-ochakai-created-by: human:test\n"} {
		if !strings.Contains(revs[len(revs)-1].Document, w) {
			t.Errorf("revision document is missing %q:\n%s", w, revs[len(revs)-1].Document)
		}
	}

	// What the base now holds reads back the way it did before the
	// rename, and its export form round-trips to the same bytes.
	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.StatusNote != "置き換え済み" {
		t.Errorf("status note = %q", got.StatusNote)
	}
	if stored, _, err := storedDoc(got); err != nil || stored != doc {
		t.Errorf("the renamed document no longer says what the row says (err %v):\n%s", err, stored)
	}
	export, err := okf.Document(got)
	if err != nil {
		t.Fatal(err)
	}
	back, _, err := okf.Parse(export)
	if err != nil {
		t.Fatal(err)
	}
	if back.Doc != doc || len(back.Claimed) != 0 {
		t.Errorf("the export form did not round-trip (claimed %v):\n%s", back.Claimed, back.Doc)
	}

	// Idempotent: the work lists are empty and a second pass is free.
	if err := s.backfillPrefixedKeys(ctx); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM prefixed_key_backfill) +
		(SELECT count(*) FROM prefixed_key_revision_backfill)`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d rows left on the work lists", left)
	}
}
