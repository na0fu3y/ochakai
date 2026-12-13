package store

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// TestIntegrationVectorTiesAreOrderedByID: concepts at one distance come
// back in id order, not in whatever order the index scan met them. A
// hit's place in the vector list is its rank in the fusion, so a tie the
// scan settles is a ranking that can move between two asks of the same
// question while the shared table takes other writes — which is how
// search(limit=k) stopped being the head of search(limit=50).
//
// The concepts are created in reverse id order with one vector, so an
// order left to insertion or to the graph is unlikely to pass by luck.
func TestIntegrationVectorTiesAreOrderedByID(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	typ := domain.Type(testdb.Unique(t, "it-vecties"))
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	var want []string
	for i := 11; i >= 0; i-- {
		id := fmt.Sprintf("%s/c%02d", typ, i)
		if err := s.Create(ctx, &domain.Knowledge{
			Type: typ, ID: id, Title: id, Status: domain.StatusDraft, CreatedBy: actor,
		}, false); err != nil {
			t.Fatal(err)
		}
		if err := s.UpsertEmbedding(ctx, id, "test-model", []float32{0, 1, 0, 0}, false); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.SoftDelete(ctx, id, actor, nil, "") })
		want = append(want, id)
	}
	slices.Sort(want)

	for range 3 {
		hits, err := s.SearchVector(ctx, []float32{0, 1, 0, 0}, "test-model", Filter{Types: []domain.Type{typ}}, 100)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(hits))
		for i, h := range hits {
			got[i] = h.ID
		}
		if !slices.Equal(got, want) {
			t.Fatalf("tied hits came back as %v, want id order %v", got, want)
		}
	}
}
