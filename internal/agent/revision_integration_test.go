package agent

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/service"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A concept too long to hand the model whole cannot be revised, whether
// or not this turn read it: earlier turns reach the model as text, so it
// can propose from a cut it read before, and a revision copied from a cut
// drops what came after it.
func TestAConceptTooLongToReadWholeIsNotRevisedIntegration(t *testing.T) {
	dbURL := testdb.URL(t)
	ctx := context.Background()
	s, err := store.New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	svc := &service.Service{Store: s, Log: slog.New(slog.DiscardHandler), Config: &config.Config{Version: "v9"}}
	ns := testdb.Unique(t, "agentit-wide-")
	asker := domain.Actor{Kind: domain.ActorHuman, Name: ns + "@example.com"}
	askerCtx := httpauth.WithActor(ctx, asker)

	var body strings.Builder
	body.WriteString("| Column | Type |\n|---|---|\n")
	for i := range 2000 {
		fmt.Fprintf(&body, "| `col_%04d` | STRING |\n", i)
	}
	body.WriteString("\n# 注意\n\n最後の段落は、切った読みには見えない。\n")
	wide := ns + "/wide"
	if err := s.Create(ctx, &domain.Knowledge{Type: domain.TypeTables, ID: wide, Status: domain.StatusDraft,
		CreatedBy: asker, Body: body.String()}, false); err != nil {
		t.Fatal(err)
	}
	small := ns + "/small"
	if err := s.Create(ctx, &domain.Knowledge{Type: domain.TypeTables, ID: small, Status: domain.StatusDraft,
		CreatedBy: asker, Body: "| Column | Type |\n|---|---|\n| `id` | INT64 |\n"}, false); err != nil {
		t.Fatal(err)
	}

	r := &run{svc: svc, read: []string{}, seen: map[string]bool{}}
	doc := "---\ntype: BigQuery Table\ndescription: 幅の広い表\n---\n\n" + body.String()
	if _, err := r.proposeRevision(askerCtx, wide, doc); err == nil || !strings.Contains(err.Error(), "longer than get_concept") {
		t.Errorf("a revision of a concept never handed over whole was taken: %v", err)
	}
	if _, err := r.proposeRevision(askerCtx, small, "---\ntype: BigQuery Table\ndescription: 小さい表\n---\n\n| Column | Type |\n|---|---|\n| `id` | INT64 |\n"); err != nil {
		t.Errorf("a short draft could not be revised: %v", err)
	}
}

// A Skill is instructions agents follow, so the agent neither revises one
// nor turns a draft of another type into one.
func TestTheAgentRevisesNothingIntoASkillIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	svc := &service.Service{Store: s, Log: slog.New(slog.DiscardHandler), Config: &config.Config{Version: "v9"}}
	ns := testdb.Unique(t, "agentit-skill-")
	asker := domain.Actor{Kind: domain.ActorHuman, Name: ns + "@example.com"}
	askerCtx := httpauth.WithActor(ctx, asker)
	r := &run{svc: svc, read: []string{}, seen: map[string]bool{}}
	for _, c := range []struct{ was, becomes domain.Type }{
		{domain.TypeSkills, domain.TypeSkills},
		{domain.TypeSkills, domain.TypeMetrics},
		{domain.TypeMetrics, domain.TypeSkills},
	} {
		id := fmt.Sprintf("%s/%s-to-%s", ns, strings.ToLower(string(c.was)), strings.ToLower(string(c.becomes)))
		if err := s.Create(ctx, &domain.Knowledge{Type: c.was, ID: id, Status: domain.StatusDraft,
			CreatedBy: asker, Body: "手順"}, false); err != nil {
			t.Fatal(err)
		}
		if _, err := r.proposeRevision(askerCtx, id, "---\ntype: "+string(c.becomes)+"\n---\n\n新しい手順\n"); err == nil || !strings.Contains(err.Error(), "does not write a Skill") {
			t.Errorf("%s to %s: err = %v, want the refusal", c.was, c.becomes, err)
		}
	}
	if len(r.revisions) != 0 {
		t.Errorf("revisions = %v", r.revisions)
	}
}
