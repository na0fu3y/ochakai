package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A purge is refused on a live concept, and on a deleted one it reaches
// the bytes (P2): the service sweeps the blobs the purge stopped
// referencing. What it reaches is the concept's own files — the ones
// directly under its namespace — so a nested concept keeps its file and
// that file's bytes.
func TestPurgeIntegration(t *testing.T) {
	dbURL := testdb.URL(t)
	base := testdb.Unique(t, "svcpurge")
	lockLiveAttachments(t, dbURL)
	ctx := context.Background()
	s, err := store.New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	blobs := memBlobStore{}
	s.UseBlobStore(blobs)
	if err := s.Migrate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Log: slog.New(slog.DiscardHandler)}
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}

	m, sub := base+"/m", base+"/m/sub"
	for _, id := range []string{m, sub} {
		if _, err := svc.Create(ctx, &domain.Knowledge{
			Type: domain.TypeTerms, ID: id, Title: id, Status: domain.StatusDraft,
		}, actor); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	// The nested concept's file goes while this test holds the lock, as
	// a purge would take it: another package's whole-bundle export would
	// otherwise resolve its bytes against a blob fake it does not have.
	defer func() {
		_ = svc.Delete(ctx, sub, actor, nil, "")
		_ = svc.Purge(ctx, sub, actor)
	}()
	// Bytes carrying the run's token, so no other row shares their hash.
	own, nested := []byte("m's own bytes "+base), []byte("m/sub's bytes "+base)
	if _, _, err := svc.PutFile(ctx, m+"/own.txt", own, actor); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.PutFile(ctx, sub+"/q.txt", nested, actor); err != nil {
		t.Fatal(err)
	}
	hashOf := func(b []byte) string {
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}

	// Delete first, purge second: a live concept is not purged, and
	// nothing of it goes.
	if err := svc.Purge(ctx, m, actor); !errors.Is(err, store.ErrNotDeleted) {
		t.Fatalf("purge of a live concept = %v, want ErrNotDeleted", err)
	}
	if _, err := svc.Get(ctx, m); err != nil {
		t.Errorf("a refused purge lost the concept: %v", err)
	}
	if _, _, err := svc.GetFile(ctx, m+"/own.txt"); err != nil {
		t.Errorf("a refused purge lost the concept's file: %v", err)
	}

	if err := svc.Delete(ctx, m, actor, nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.Purge(ctx, m, actor); err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if _, ok := blobs[hashOf(own)]; ok {
		t.Error("the purged concept's bytes are still in the blob store")
	}
	if _, data, err := svc.GetFile(ctx, sub+"/q.txt"); err != nil || string(data) != string(nested) {
		t.Errorf("purging %s took the nested concept's file: %v", m, err)
	}
	if _, ok := blobs[hashOf(nested)]; !ok {
		t.Error("purging the parent swept the nested concept's bytes")
	}
}
