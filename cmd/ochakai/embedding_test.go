package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/embed"
)

type probed func(ctx context.Context) error

func (p probed) Embed(ctx context.Context, _ embed.Task, _ []string) ([][]float32, error) {
	return nil, p(ctx)
}
func (probed) Model() string { return "m" }

// A deployment that named its model does not start when Vertex AI refuses
// it, and does when Vertex AI is merely not answering; one that named
// nothing always starts.
func TestSettleEmbedding(t *testing.T) {
	refused := errors.New("403 Forbidden")
	outage := fmt.Errorf("no answer: %w", context.DeadlineExceeded)
	for _, c := range []struct {
		name            string
		discovered      bool
		err             error
		embeds, refuses bool
	}{
		{"named, answered", false, nil, true, false},
		{"named, refused", false, refused, false, true},
		{"named, outage", false, outage, true, false},
		{"discovered, answered", true, nil, true, false},
		{"discovered, refused", true, refused, false, false},
		{"discovered, outage", true, outage, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := &config.Config{Embedding: &config.EmbeddingConfig{Model: "m", Discovered: c.discovered}}
			e, err := settleEmbedding(cfg, slog.New(slog.DiscardHandler), probed(nil), c.err)
			if (err != nil) != c.refuses {
				t.Fatalf("err = %v, want a refusal: %v", err, c.refuses)
			}
			if err != nil {
				if !strings.Contains(err.Error(), "OCHAKAI_EMBEDDINGS") {
					t.Errorf("the refusal does not name the setting: %v", err)
				}
				return
			}
			if (e != nil) != c.embeds || (cfg.Embedding != nil) != c.embeds {
				t.Errorf("embedder = %v, config = %v, want embedding %v", e, cfg.Embedding, c.embeds)
			}
		})
	}
}

// Getting an access token takes no context, so the bound on the probe has
// to hold over a call that ignores its own.
func TestProbeEmbeddingEndsWithoutTheCall(t *testing.T) {
	stuck := make(chan struct{})
	defer close(stuck)
	err := probeEmbedding(context.Background(), probed(func(context.Context) error { <-stuck; return nil }), time.Millisecond)
	if !embed.Unavailable(err) {
		t.Errorf("err = %v, want one that reads as an outage", err)
	}
}
