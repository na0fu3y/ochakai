package agent

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"google.golang.org/genai"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/llm/llmtest"
	"github.com/na0fu3y/ochakai/internal/service"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A slash command hands the model the Skill it names, on that turn and on
// the ones that follow, and only a Skill a person has confirmed.
func TestASlashCommandCallsAConfirmedSkillIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	m := &llmtest.Script{}
	svc := &service.Service{Store: s, Model: m, Log: slog.New(slog.DiscardHandler), Config: &config.Config{Version: "v9"}}
	ns := testdb.Unique(t, "agentit-command-")
	asker := domain.Actor{Kind: domain.ActorHuman, Name: ns + "@example.com"}
	ctx = httpauth.WithActor(ctx, asker)
	create := func(id string, typ domain.Type, status domain.Status, verified bool) {
		t.Helper()
		if err := s.Create(ctx, &domain.Knowledge{Type: typ, ID: id, Status: status,
			CreatedBy: asker, Body: "手順書 " + id}, false); err != nil {
			t.Fatal(err)
		}
		if verified {
			if _, err := svc.Verify(ctx, id, asker, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	closing, draft, metric := ns+"-closing", ns+"-draft", ns+"-metric"
	twice, retired := ns+"-twice", ns+"-retired"
	create(ns+"/"+closing, domain.TypeSkills, domain.StatusStable, true)
	create(ns+"/"+draft, domain.TypeSkills, domain.StatusDraft, false)
	create(ns+"/"+metric, domain.TypeMetrics, domain.StatusStable, true)
	create(ns+"/a/"+twice, domain.TypeSkills, domain.StatusStable, true)
	create(ns+"/b/"+twice, domain.TypeSkills, domain.StatusStable, true)
	create(ns+"/"+retired, domain.TypeSkills, domain.StatusDeprecated, false)

	ask := func(msgs ...string) (*Answer, []*genai.Content, error) {
		m.Seen, m.Turns = nil, []*genai.Content{text("答え")}
		var conv []Message
		for i, text := range msgs {
			conv = append(conv, Message{Role: []string{"user", "agent"}[i%2], Text: text})
		}
		ans, err := Run(ctx, svc, conv, false)
		if err != nil {
			return nil, nil, err
		}
		return ans, m.Seen[0].Contents, nil
	}
	handed := func(c *genai.Content, id string) bool {
		return slices.ContainsFunc(c.Parts[1:], func(p *genai.Part) bool { return strings.Contains(p.Text, "手順書 "+id) })
	}

	for _, name := range []string{closing, ns + "/" + closing, ns + "/" + closing + ".md"} {
		ans, got, err := ask("/" + name + " 先月の分")
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Parts[0].Text != "/"+name+" 先月の分" || !handed(got[0], ns+"/"+closing) {
			t.Errorf("/%s reached the model as %+v", name, got[0].Parts)
		}
		if !slices.Equal(ans.Read, []string{ns + "/" + closing}) {
			t.Errorf("/%s: read = %v, want the Skill cited", name, ans.Read)
		}
	}

	// The turn after it still has the procedure, beside the call.
	_, got, err := ask("/"+closing, "BigQuery で確かめますか?", "はい")
	if err != nil {
		t.Fatal(err)
	}
	if !handed(got[0], ns+"/"+closing) || len(got[2].Parts) != 1 {
		t.Errorf("a later turn reached the model as %+v", got)
	}

	// What is not the name of a live Skill is a message like any other.
	for _, name := range []string{metric, retired, ns + "-nothing"} {
		if _, got, err := ask("/" + name); err != nil || len(got[0].Parts) != 1 {
			t.Errorf("/%s: contents = %+v, err = %v; want the text alone", name, got, err)
		}
	}

	for name, says := range map[string]string{draft: "human-reviewed", twice: ns + "/b/" + twice} {
		_, _, err := ask("/" + name)
		if _, ok := errors.AsType[*service.InvalidInputError](err); !ok || !strings.Contains(err.Error(), says) {
			t.Errorf("/%s: err = %v, want invalid input saying %q", name, err, says)
		}
		if len(m.Seen) != 0 {
			t.Errorf("/%s: the model was called for a command that was refused", name)
		}
	}
	// Refused in an earlier message, it does not end the conversation.
	if _, got, err := ask("/"+draft, "答え", "では売上は?"); err != nil || handed(got[0], ns+"/"+draft) {
		t.Errorf("after a refused command: contents = %+v, err = %v", got, err)
	}
}
