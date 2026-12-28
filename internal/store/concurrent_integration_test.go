package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// openPool is a Store on dbURL with n connections and its files in
// PostgreSQL.
func openPool(t *testing.T, dbURL string, n int) *Store {
	t.Helper()
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("pool_max_conns", fmt.Sprint(n))
	u.RawQuery = q.Encode()
	s, err := New(t.Context(), u.String(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.UseBlobStore(s.PostgresBlobs())
	return s
}

// atOnce runs the calls together and returns their errors in order.
func atOnce(calls ...func() error) []error {
	errs := make([]error, len(calls))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, call := range calls {
		wg.Go(func() {
			<-start
			errs[i] = call()
		})
	}
	close(start)
	wg.Wait()
	return errs
}

func putConcept(t *testing.T, s *Store, id, body string) *domain.Knowledge {
	t.Helper()
	k := &domain.Knowledge{
		Type: domain.TypeInsights, ID: id, Title: id, Body: body,
		Status: domain.StatusStable, CreatedBy: domain.Actor{Kind: domain.ActorHuman, Name: "test"},
	}
	k.Links = domain.DeriveLinks(k)
	if err := s.Create(t.Context(), k, false); err != nil {
		t.Fatal(err)
	}
	return k
}

// A write uses one connection. With a pool of one, a write that goes
// back to the pool inside its own transaction waits for itself, which is
// what a small instance did to every request once enough of them ran
// together.
func TestIntegrationAWriteUsesOneConnection(t *testing.T) {
	dbURL := testdb.URL(t)
	lockLiveAttachments(t, dbURL)
	root := testdb.Unique(t, "it-oneconn")
	setup := openPool(t, dbURL, 4)
	if err := setup.Migrate(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	s := openPool(t, dbURL, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	id, file := root+"/a", root+"/seed.csv"

	k := putConcept(t, s, id, "body\n")
	steps := []struct {
		name string
		do   func() error
	}{
		{"put file", func() error { _, _, err := s.PutFile(ctx, file, "text/plain", []byte(root), actor); return err }},
		{"export file", func() error {
			snap, err := s.BeginExport(ctx)
			if err != nil {
				return err
			}
			defer snap.Close(ctx)
			files, err := snap.FileMeta(ctx, root)
			if err != nil {
				return err
			}
			if len(files) != 1 {
				return fmt.Errorf("the snapshot lists %d files, want 1", len(files))
			}
			data, err := snap.FileBytes(ctx, files[0].SHA256)
			if err == nil && string(data) != root {
				err = fmt.Errorf("read %q, want %q", data, root)
			}
			return err
		}},
		{"delete file", func() error { return s.DeleteFile(ctx, file, actor) }},
		{"sweep", func() error { _, err := s.SweepBlobs(ctx); return err }},
		{"verify", func() error { _, err := s.Verify(ctx, id, actor, nil); return err }},
		{"move", func() error { _, err := s.Move(ctx, id, id+"2", actor, nil); return err }},
		{"move the directory", func() error { _, err := s.MovePrefix(ctx, root, root+"/deep", actor, nil); return err }},
		{"soft delete", func() error { return s.SoftDelete(ctx, root+"/deep/a2", actor, nil, "") }},
		{"create over a ruled tombstone", func() error {
			again := *k
			again.ID = root + "/deep/a2"
			if err := s.Create(ctx, &again, true); !errors.Is(err, ErrCuratedTombstone) {
				return fmt.Errorf("Create = %w, want ErrCuratedTombstone", err)
			}
			return nil
		}},
		{"purge", func() error { return s.Purge(ctx, root+"/deep/a2", actor) }},
	}
	for _, step := range steps {
		if err := step.do(); err != nil {
			t.Fatalf("%s with one connection: %v", step.name, err)
		}
	}
}

// Two concepts that link to each other, moved at once: both moves land,
// and each link follows the other concept.
func TestIntegrationMovesOfLinkedConceptsDoNotDeadlock(t *testing.T) {
	dbURL := testdb.URL(t)
	root := testdb.Unique(t, "it-crossmove")
	s := openPool(t, dbURL, 8)
	if err := s.Migrate(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	for i := range 10 {
		a, b := fmt.Sprintf("%s/a%d", root, i), fmt.Sprintf("%s/b%d", root, i)
		putConcept(t, s, a, "see [b](/"+b+".md)\n")
		putConcept(t, s, b, "see [a](/"+a+".md)\n")
		for _, err := range atOnce(
			func() error { _, err := s.Move(ctx, a, a+"-new", actor, nil); return err },
			func() error { _, err := s.Move(ctx, b, b+"-new", actor, nil); return err },
		) {
			if err != nil {
				t.Fatalf("round %d: %v", i, err)
			}
		}
		for from, to := range map[string]string{a: b, b: a} {
			k, err := s.Get(ctx, from+"-new")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(k.Body, to+"-new.md") {
				t.Errorf("%s-new says %q, want a link to %s-new", from, k.Body, to)
			}
		}
	}
}

// An edit, a verification and a delete of one concept at once each land
// or find it gone; none trips over another's revision number.
func TestIntegrationActsOnOneConceptQueue(t *testing.T) {
	dbURL := testdb.URL(t)
	root := testdb.Unique(t, "it-queue")
	s := openPool(t, dbURL, 8)
	if err := s.Migrate(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	for i := range 20 {
		k := putConcept(t, s, fmt.Sprintf("%s/c%d", root, i), "before\n")
		edit := *k
		edit.Body, edit.Doc, edit.ContentChangedAt = "after\n", "", time.Time{}
		verify := func() error { _, err := s.Verify(ctx, k.ID, actor, nil); return err }
		for _, err := range atOnce(verify, verify,
			func() error { return s.Update(ctx, &edit, actor, nil) },
			func() error { return s.SoftDelete(ctx, k.ID, actor, nil, "") },
		) {
			if err != nil && !errors.Is(err, ErrNotFound) {
				t.Fatalf("round %d: %v", i, err)
			}
		}
	}
}

// An edit that waited for a verification to commit unseats it: the
// verifier saw the content before the edit.
func TestIntegrationAnEditUnseatsTheVerificationItWaitedFor(t *testing.T) {
	dbURL := testdb.URL(t)
	root := testdb.Unique(t, "it-unseat")
	s := openPool(t, dbURL, 8)
	if err := s.Migrate(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	k := putConcept(t, s, root+"/c", "before\n")

	// The verification's transaction, held open with its row written.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockConcept(ctx, tx, k.ID); err != nil {
		t.Fatal(err)
	}
	edit := *k
	edit.Body, edit.Doc, edit.ContentChangedAt = "after\n", "", time.Time{}
	done := make(chan error, 1)
	go func() { done <- s.Update(ctx, &edit, actor, nil) }()
	for waiting := false; !waiting; {
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE $1 = ANY(pg_blocking_pids(pid)))`, tx.Conn().PgConn().PID()).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO knowledge_verification (id, seq, by_kind, by_name, by_via, by_producer, at)
		VALUES ($1, 1, 'human', 'test', '', '', clock_timestamp())`, k.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var stands bool
	if err := s.pool.QueryRow(ctx, `SELECT v.at >= o.content_changed_at
		FROM object o JOIN knowledge_verification v ON v.id = o.id WHERE o.id=$1`, k.ID).Scan(&stands); err != nil {
		t.Fatal(err)
	}
	if stands {
		t.Error("the verification stands for content written after it")
	}
}

// A file's history says what happened to it: the same bytes again are
// nothing, other bytes are an update.
func TestIntegrationFileHistorySaysWhatChanged(t *testing.T) {
	dbURL := testdb.URL(t)
	lockLiveAttachments(t, dbURL)
	p := testdb.Unique(t, "it-filehistory") + "/seed.csv"
	s := openPool(t, dbURL, 4)
	if err := s.Migrate(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	for i, data := range []string{"a" + p, "a" + p, "b" + p} {
		f, created, err := s.PutFile(ctx, p, "text/plain", []byte(data), actor)
		if err != nil {
			t.Fatal(err)
		}
		if created != (i == 0) || f.CreatedBy.Name != "test" || f.CreatedAt.IsZero() {
			t.Errorf("put %d = created %v by %+v at %v", i, created, f.CreatedBy, f.CreatedAt)
		}
	}
	if err := s.DeleteFile(ctx, p, actor); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := s.pool.QueryRow(ctx,
		`SELECT string_agg(change, ' ' ORDER BY rev) FROM knowledge_revision WHERE path=$1`, p).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "create update delete"; got != want {
		t.Errorf("history = %q, want %q", got, want)
	}
}
