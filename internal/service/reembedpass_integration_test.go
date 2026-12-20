package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/embed"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// windowEmbedder declares a window and refuses past a shorter one, the
// two ways a concept's vector ends up covering less than the concept: the
// text did not fit the declared window, or the provider took it only
// after shortening.
type windowEmbedder struct {
	fixedEmbedder
	window, refuseOver int
}

func (e *windowEmbedder) MaxInputBytes() int { return e.window }

func (e *windowEmbedder) Embed(ctx context.Context, task embed.Task, texts []string) ([][]float32, error) {
	for _, t := range texts {
		if len(t) > e.refuseOver {
			return nil, embed.ErrInputTooLong
		}
	}
	return e.fixedEmbedder.Embed(ctx, task, texts)
}

// A reembed pass on a database of its own, where every number it reports
// can be held exactly (the shared one moves under a corpus-wide pass):
// concepts first, files with whatever the pass has left, Missing counted
// after the pass, and a cursor while anything is left and none after. A
// vector that covers less than its concept is stored as truncated, which
// is what stats' embedding.truncated counts (docs/spec/search.md).
func TestReembedPassAccountingIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.Private(t, "reembed"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	s.UseBlobStore(s.PostgresBlobs())
	svc := &Service{Store: s, Log: slog.New(slog.DiscardHandler)}
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}

	// Written before semantic search was reachable: nothing has a vector.
	bodies := map[string]string{
		"a/short": "短い。",
		// Fits the declared window, but the provider takes it only after
		// it has been halved.
		"a/shortened": strings.Repeat("x", 1500),
		// Does not fit the declared window at all.
		"a/long": strings.Repeat("y", 3000),
	}
	for id, body := range bodies {
		if _, err := svc.Create(ctx, &domain.Knowledge{Type: domain.TypeMetrics, ID: id, Title: "t", Body: body}, actor); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 2 {
		if _, _, err := svc.PutFile(ctx, fmt.Sprintf("a/notes-%d.txt", i), []byte("売上の説明。\n"), actor); err != nil {
			t.Fatal(err)
		}
	}
	svc.Embedder = &windowEmbedder{fixedEmbedder: fixedEmbedder{model: "reembed-test", dim: 4}, window: 2000, refuseOver: 1000}

	pass := func(cursor string, limit int) *ReembedResult {
		t.Helper()
		res, err := svc.Reembed(ctx, cursor, limit)
		if err != nil {
			t.Fatal(err)
		}
		if res.Failed != 0 {
			t.Fatalf("a pass failed %d item(s): %+v", res.Failed, res)
		}
		return res
	}
	// Two concepts fill the pass; the files get nothing of it.
	first := pass("", 2)
	if first.Concepts != 2 || first.Files != 0 || first.Missing != 3 || first.Cursor == "" {
		t.Errorf("first pass = %+v, want 2 concepts, no files, 3 missing and a cursor", first)
	}
	// One concept is left, so one of the two slots goes to a file.
	second := pass(first.Cursor, 2)
	if second.Concepts != 1 || second.Files != 1 || second.Missing != 1 || second.Cursor == "" {
		t.Errorf("second pass = %+v, want 1 concept, 1 file, 1 missing and a cursor", second)
	}
	last := pass(second.Cursor, 2)
	if last.Concepts != 0 || last.Files != 1 || last.Missing != 0 || last.Cursor != "" {
		t.Errorf("last pass = %+v, want the last file, nothing missing and no cursor", last)
	}

	vectors, truncated, err := s.EmbeddingCoverage(ctx, "reembed-test", nil)
	if err != nil {
		t.Fatal(err)
	}
	if vectors != 3 || truncated != 2 {
		t.Errorf("coverage = %d vector(s), %d truncated; want 3 and 2 (the shortened and the long one)", vectors, truncated)
	}
}
