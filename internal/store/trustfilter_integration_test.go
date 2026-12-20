package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// The trust filter answers with the tiers SPEC §5.3 defines over the
// verifications that stand (docs/spec/loop.md, `trusts=`): a person's
// standing confirmation is human-reviewed, anyone else's
// machine-confirmed, and none — or one an edit has since outlived — is
// unverified. Asked of the unaliased listing, where the ledger's own id
// column once captured the outer one and emptied the answer, and of an
// aliased one, so both renderings are held to the same rows.
func TestTrustFilterAnswersByTierIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	run := testdb.Unique(t, "stit-trust-")
	author := domain.Actor{Kind: domain.ActorHuman, Name: "author"}
	human, machine, none, edited := run+"/human", run+"/machine", run+"/none", run+"/edited"
	for _, id := range []string{human, machine, none, edited} {
		k := &domain.Knowledge{Type: domain.TypeMetrics, ID: id, Title: "t", Status: domain.StatusStable,
			Body: "本文。", CreatedBy: author}
		if err := s.Create(ctx, k, false); err != nil {
			t.Fatal(err)
		}
	}
	reviewer := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer"}
	for id, by := range map[string]domain.Actor{
		human: reviewer, edited: reviewer, machine: {Kind: domain.ActorProcess, Name: "canary"},
	} {
		if _, err := s.Verify(ctx, id, by, nil); err != nil {
			t.Fatal(err)
		}
	}
	k, err := s.Get(ctx, edited)
	if err != nil {
		t.Fatal(err)
	}
	// The service decides that an edit changed the content; zero says so.
	k.Body, k.Doc, k.ContentChangedAt = "書き換えた本文。", "", time.Time{}
	if err := s.Update(ctx, k, author, nil); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name  string
		tiers []domain.Trust
		want  []string
	}{
		{"human-reviewed", []domain.Trust{domain.TrustHuman}, []string{human}},
		{"machine-confirmed", []domain.Trust{domain.TrustMachine}, []string{machine}},
		{"unverified, the edit included", []domain.Trust{domain.TrustUnverified}, []string{edited, none}},
		{"anything confirmed", []domain.Trust{domain.TrustHuman, domain.TrustMachine}, []string{human, machine}},
		{"every tier", domain.Trusts, []string{edited, human, machine, none}},
		{"a tier nobody defines", []domain.Trust{"nobody's"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := Filter{Prefixes: []string{run}, Trust: c.tiers}
			listed, err := s.ListByAddress(ctx, f, nil, 10)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, k := range listed {
				got = append(got, k.ID)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("unaliased listing = %v, want %v", got, c.want)
			}
			hits, err := s.ListByUsage(ctx, f, nil, 10)
			if err != nil {
				t.Fatal(err)
			}
			got = got[:0]
			for _, h := range hits {
				got = append(got, h.ID)
			}
			slices.Sort(got)
			if len(got) == 0 {
				got = nil
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("aliased listing = %v, want %v", got, c.want)
			}
		})
	}
}
