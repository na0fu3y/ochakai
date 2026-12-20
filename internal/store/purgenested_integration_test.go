package store

import (
	"context"
	"errors"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// nestedFixture is a concept m with one file of its own, and below it
// three directories that are not m's: the namespace of a live nested
// concept, the namespace of a deleted one, and a directory no concept
// names. A concept's files are the ones directly under its namespace
// (directlyUnder), so of all the files here only m/own.txt is m's.
type nestedFixture struct {
	s               *Store
	m               string
	own             string
	sub, subFile    string
	gone, goneFile  string
	looseFile       string
	actor           domain.Actor
	countRows       func(table, col, key string) int
	fileExists      func(p string) bool
	removeLiveFiles func()
}

func newNestedFixture(t *testing.T, name string) *nestedFixture {
	t.Helper()
	dbURL := testdb.URL(t)
	base := testdb.Unique(t, name)
	lockLiveAttachments(t, dbURL)
	ctx := context.Background()
	s, err := New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.UseBlobStore(newFakeBlobStore())
	// Dim 4, as the other store tests: the embedding tables persist
	// across runs and keep the first dimension they were made with.
	if err := s.Migrate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	f := &nestedFixture{
		s: s, m: base + "/m", actor: domain.Actor{Kind: "human", Name: "test"},
	}
	f.own = f.m + "/own.txt"
	f.sub, f.gone = f.m+"/sub", f.m+"/gone"
	f.subFile, f.goneFile = f.sub+"/q.txt", f.gone+"/g.txt"
	f.looseFile = f.m + "/loose/l.txt"
	for _, id := range []string{f.m, f.sub, f.gone} {
		if err := s.Create(ctx, &domain.Knowledge{
			Type: domain.TypeTerms, ID: id, Title: id,
			Status: domain.StatusDraft, CreatedBy: f.actor,
		}, false); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	for _, p := range []string{f.own, f.subFile, f.goneFile, f.looseFile} {
		if _, _, err := s.PutFile(ctx, p, "text/plain", []byte("bytes of "+p), f.actor); err != nil {
			t.Fatalf("put %s: %v", p, err)
		}
		if err := s.UpsertFileEmbedding(ctx, p, "test-model", []float32{1, 0, 0, 0}); err != nil {
			t.Fatalf("embed %s: %v", p, err)
		}
	}
	if err := s.UpsertEmbedding(ctx, f.m, "test-model", []float32{0, 1, 0, 0}, false); err != nil {
		t.Fatal(err)
	}
	// The nested concept that is deleted but not purged still owns its
	// address, and its namespace with it.
	if err := s.SoftDelete(ctx, f.gone, f.actor, nil, ""); err != nil {
		t.Fatal(err)
	}
	f.countRows = func(table, col, key string) int {
		t.Helper()
		var n int
		if err := s.pool.QueryRow(ctx,
			`SELECT count(*) FROM `+table+` WHERE `+col+` = $1`, key).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	f.fileExists = func(p string) bool {
		t.Helper()
		_, err := s.GetFileMeta(ctx, p)
		if errors.Is(err, ErrNotFound) {
			return false
		}
		if err != nil {
			t.Fatalf("GetFileMeta(%s): %v", p, err)
		}
		return true
	}
	// Live files outlive their concepts, and another package's
	// whole-bundle export would resolve their bytes against a blob fake
	// it does not have — so they go while this test still holds the
	// lock, rather than in testdb's sweep after it is released.
	f.removeLiveFiles = func() {
		if _, err := s.pool.Exec(ctx,
			`DELETE FROM object WHERE id IS NULL AND starts_with(path, $1)`, base); err != nil {
			t.Errorf("cleaning up: %v", err)
		}
	}
	return f
}

// Purging m takes m's own files, their history and their vectors, and
// nothing in a deeper directory: a nested concept's files are its own
// whether it is live or deleted-but-not-purged, and a file in a
// directory no concept names belongs to no concept at all. Before this,
// purge deleted everything under m/ and a live m/sub lost its files.
func TestIntegrationPurgeStopsAtANestedConcept(t *testing.T) {
	f := newNestedFixture(t, "it-purgenest")
	defer f.removeLiveFiles()
	ctx := context.Background()
	s := f.s

	if err := s.SoftDelete(ctx, f.m, f.actor, nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Purge(ctx, f.m, f.actor); err != nil {
		t.Fatalf("Purge: %v", err)
	}

	if f.fileExists(f.own) {
		t.Errorf("%s survived its concept's purge", f.own)
	}
	if n := f.countRows("knowledge_revision", "path", f.own); n != 0 {
		t.Errorf("purge left %d revisions of %s", n, f.own)
	}
	// P2: nothing the purged concept owned is left behind, vectors
	// included.
	if n := f.countRows("attachment_embedding", "path", f.own); n != 0 {
		t.Errorf("purge left the vector of %s", f.own)
	}
	if n := f.countRows("knowledge_embedding", "id", f.m); n != 0 {
		t.Errorf("purge left the vector of %s", f.m)
	}

	for _, p := range []string{f.subFile, f.goneFile, f.looseFile} {
		if !f.fileExists(p) {
			t.Errorf("purging %s erased %s, which is not its file", f.m, p)
		}
		if n := f.countRows("knowledge_revision", "path", p); n == 0 {
			t.Errorf("purging %s erased the history of %s", f.m, p)
		}
		if n := f.countRows("attachment_embedding", "path", p); n != 1 {
			t.Errorf("purging %s erased the vector of %s", f.m, p)
		}
	}
	// And the live nested concept still shows its file.
	files, err := s.ListAttachments(ctx, f.sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != f.subFile {
		t.Errorf("ListAttachments(%s) = %+v, want only %s", f.sub, files, f.subFile)
	}
}

// A one-concept move carries the concept's own files and leaves every
// deeper directory where it is: the nested concept does not move, so
// neither does its namespace. Before this, moving m carried m/sub/q.txt
// to n/sub/q.txt, away from the m/sub that still owned it.
func TestIntegrationMoveLeavesANestedConceptsFiles(t *testing.T) {
	f := newNestedFixture(t, "it-movenest")
	defer f.removeLiveFiles()
	ctx := context.Background()
	s := f.s
	n := f.m[:len(f.m)-len("m")] + "n"

	if _, err := s.Move(ctx, f.m, n, f.actor, nil); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if f.fileExists(f.own) || !f.fileExists(n+"/own.txt") {
		t.Errorf("%s did not move to %s/own.txt", f.own, n)
	}
	if got := f.countRows("attachment_embedding", "path", n+"/own.txt"); got != 1 {
		t.Errorf("the vector of %s did not follow it", f.own)
	}
	for _, p := range []string{f.subFile, f.goneFile, f.looseFile} {
		moved := n + p[len(f.m):]
		if !f.fileExists(p) || f.fileExists(moved) {
			t.Errorf("moving %s carried %s, which is not its file", f.m, p)
		}
		if got := f.countRows("knowledge_revision", "path", p); got == 0 {
			t.Errorf("moving %s carried the history of %s away", f.m, p)
		}
		if got := f.countRows("attachment_embedding", "path", p); got != 1 {
			t.Errorf("moving %s carried the vector of %s away", f.m, p)
		}
	}
	files, err := s.ListAttachments(ctx, f.sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != f.subFile {
		t.Errorf("ListAttachments(%s) = %+v, want only %s", f.sub, files, f.subFile)
	}
}
