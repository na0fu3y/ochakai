package store

import (
	"context"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// The migration takes the rows out of a turn kept before the service left
// them out, keeps the query, and touches no other message.
func TestKeptTurnsLoseTheirResultRowsIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, testdb.Private(t, "turnresult"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	const ran = "実行 SQL(1 KB 読み取り)\n\n```sql\nSELECT 1\n```"
	want := map[string]string{}
	for latest, after := range map[string]string{
		ran + "\n\n結果(全 1 行):\n\n```\nx\n1\n```": ran,
		ran:    ran,
		"売上は?": "売上は?",
	} {
		id, err := s.RecordAgentTurn(ctx, NewAgentTurn{Actor: domain.Actor{Kind: domain.ActorHuman, Name: "tanaka"}, Asked: "売上は?", Latest: latest})
		if err != nil {
			t.Fatal(err)
		}
		want[id] = after
	}
	mig, err := migrationFS.ReadFile("migrations/0066_a_turn_holds_no_result.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, string(mig)); err != nil {
		t.Fatal(err)
	}
	for id, latest := range want {
		if got, err := s.AgentTurn(ctx, id); err != nil || got.Latest != latest {
			t.Errorf("after the migration latest = %q, %v; want %q", got.Latest, err, latest)
		}
	}
}
