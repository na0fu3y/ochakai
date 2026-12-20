package store

import (
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A directory move carries what the one-concept move carries, for every
// concept under it (docs/spec/addressing.md, "ディレクトリを丸ごと動かす"):
// the verification ledger, usage, the outcome reports and the embedding,
// all under the new id and none left keyed by the old one. Provenance is
// what a move must not lose — a ruling that stayed behind under an id
// nothing holds would be a ruling nobody can read, and a confirmation
// that came along keyed by nothing would be one the edited queue cannot
// find.
//
// The tier lapses: a move reassigns the authorship of the content, so
// the confirmation no longer vouches for it (addressing.md: the moved
// concept enters the edited queue). The ledger row itself stays.
func TestMovePrefixCarriesTheLedgersIntegration(t *testing.T) {
	ctx, s := movePrefixStore(t)
	run := testdb.Unique(t, "stit-moveledger-")
	author := domain.Actor{Kind: domain.ActorHuman, Name: "author"}
	reviewer := domain.Actor{Kind: domain.ActorHuman, Name: "reviewer"}
	agent := domain.Actor{Kind: domain.ActorProcess, Name: "agent"}
	old, dst := run+"/old", run+"/new"
	from, to := old+"/sub/metric", dst+"/sub/metric"

	mkPrefixConcept(t, ctx, s, author, from, "本文。")
	if _, err := s.Verify(ctx, from, reviewer, nil); err != nil {
		t.Fatal(err)
	}
	if k, err := s.Get(ctx, from); err != nil {
		t.Fatal(err)
	} else if k.Trust != domain.TrustHuman {
		t.Fatalf("before the move the tier is %s, want %s", k.Trust, domain.TrustHuman)
	}
	if err := s.RecordOutcome(ctx, domain.EventWorked, agent, from, "合っていた"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertEmbedding(ctx, from, "stub", []float32{1, 0, 0, 0}, false); err != nil {
		t.Fatal(err)
	}

	if _, err := s.MovePrefix(ctx, old, dst, author, nil); err != nil {
		t.Fatal(err)
	}

	k, err := s.Get(ctx, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(k.Verifications) != 1 || k.Verifications[0].By.Name != reviewer.Name {
		t.Errorf("the verification ledger did not move with the concept: %+v", k.Verifications)
	}
	if k.Trust != domain.TrustUnverified {
		t.Errorf("after the move the tier is %s; a move lapses the confirmation (it reassigns the content's author)", k.Trust)
	}
	u, err := s.Usage(ctx, to)
	if err != nil {
		t.Fatal(err)
	}
	if u.Worked != 1 {
		t.Errorf("the outcome count did not move: worked = %d, want 1", u.Worked)
	}
	if len(u.Reports) != 1 || u.Reports[0].Note != "合っていた" {
		t.Errorf("the noted report did not move: %+v", u.Reports)
	}
	revs, err := s.ListRevisions(ctx, to, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := changes(revs); len(got) != 3 || got[0] != "move" || got[1] != "verify" || got[2] != "create" {
		t.Errorf("revisions under the new id = %v, want move, verify, create", got)
	}

	// Nothing is left keyed by the old id, in any of the ledgers — a row
	// there is a record nobody can reach any more.
	for _, q := range []string{
		`SELECT count(*) FROM knowledge_verification WHERE id=$1`,
		`SELECT count(*) FROM knowledge_usage WHERE knowledge_id=$1`,
		`SELECT count(*) FROM knowledge_event WHERE knowledge_id=$1`,
		`SELECT count(*) FROM knowledge_embedding WHERE id=$1`,
		`SELECT count(*) FROM knowledge_revision WHERE id=$1`,
	} {
		var n int
		if err := s.pool.QueryRow(ctx, q, from).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%d row(s) left under the old id: %s", n, q)
		}
	}
	var vectors int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_embedding WHERE id=$1`, to).Scan(&vectors); err != nil {
		t.Fatal(err)
	}
	if vectors != 1 {
		t.Errorf("the embedding did not move: %d vector(s) under the new id", vectors)
	}
}
