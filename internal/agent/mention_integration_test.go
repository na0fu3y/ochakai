package agent

import (
	"context"
	"errors"
	"fmt"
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

// An @ hands the model the concept it names, on that turn and the ones
// that follow, and the system prompt names the Skills a person confirmed.
func TestAnAtAttachesAConceptIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.Private(t, "agent_mention"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	m := &llmtest.Script{}
	svc := &service.Service{Store: s, Model: m, Log: slog.New(slog.DiscardHandler), Config: &config.Config{Version: "v9"}}
	asker := domain.Actor{Kind: domain.ActorHuman, Name: "sato@example.com"}
	ctx = httpauth.WithActor(ctx, asker)
	create := func(id string, typ domain.Type, status domain.Status, verified bool) {
		t.Helper()
		if err := s.Create(ctx, &domain.Knowledge{Type: typ, ID: id, Status: status, Description: "概要 " + id,
			CreatedBy: asker, Body: "本文 " + id + " 終わり"}, false); err != nil {
			t.Fatal(err)
		}
		if verified {
			if _, err := svc.Verify(ctx, id, asker, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	create("skills/close", domain.TypeSkills, domain.StatusStable, true)
	create("skills/unread", domain.TypeSkills, domain.StatusDraft, false)
	create("skills/retired", domain.TypeSkills, domain.StatusDeprecated, true)
	create("metrics/revenue", domain.TypeMetrics, domain.StatusStable, true)
	create("指標/粗 利", domain.TypeMetrics, domain.StatusDraft, false)
	for i := range maxAttached + 1 {
		create(fmt.Sprintf("many/m%d", i), domain.TypeMetrics, domain.StatusDraft, false)
	}

	ask := func(msgs ...string) (*Answer, llmtest.Request, error) {
		m.Seen, m.Turns = nil, []*genai.Content{text("答え")}
		var conv []Message
		for i, text := range msgs {
			conv = append(conv, Message{Role: []string{"user", "agent"}[i%2], Text: text})
		}
		ans, err := Run(ctx, svc, conv, false)
		if err != nil {
			return nil, llmtest.Request{}, err
		}
		return ans, m.Seen[0], nil
	}
	handed := func(c *genai.Content) (ids []string) {
		for _, p := range c.Parts[1:] {
			_, rest, _ := strings.Cut(p.Text, "本文 ")
			id, _, _ := strings.Cut(rest, " 終わり")
			ids = append(ids, id)
		}
		return ids
	}

	ans, req, err := ask(`@metrics/revenueと @"指標/粗 利" の違いは? @metrics/revenue @metrics/none`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"metrics/revenue", "指標/粗 利"}
	if got := handed(req.Contents[0]); !slices.Equal(got, want) || !slices.Equal(ans.Read, want) {
		t.Errorf("attached %q and cited %q, want %q", got, ans.Read, want)
	}
	if !strings.Contains(req.System, "- skills/close: 概要 skills/close") ||
		strings.Contains(req.System, "skills/unread") || strings.Contains(req.System, "skills/retired") {
		t.Errorf("the system prompt should name skills/close alone:\n%s", req.System[strings.LastIndex(req.System, "従える手順"):])
	}

	uses := func() int64 {
		t.Helper()
		u, err := svc.Usage(ctx, "metrics/revenue")
		if err != nil {
			t.Fatal(err)
		}
		return u.Fetches
	}
	before := uses()
	// Attached to an earlier message, it stays there and is one use.
	if _, req, err = ask("@metrics/revenue は?", "税抜です", "なぜ?"); err != nil {
		t.Fatal(err)
	}
	if got := handed(req.Contents[0]); !slices.Equal(got, want[:1]) || len(req.Contents[2].Parts) != 1 {
		t.Errorf("a later turn reached the model as %+v", req.Contents)
	}
	if after := uses(); after != before {
		t.Errorf("a later turn counted a use: %d, then %d", before, after)
	}

	// A command and an attachment go together.
	if _, req, err = ask("/close @metrics/revenue"); err != nil {
		t.Fatal(err)
	}
	if got := handed(req.Contents[0]); !slices.Equal(got, []string{"skills/close", "metrics/revenue"}) {
		t.Errorf("a command with an attachment handed %q", got)
	}

	var many string
	for i := range maxAttached + 1 {
		many += fmt.Sprintf("@many/m%d ", i)
	}
	if _, _, err := ask(many); err == nil {
		t.Error("more attachments than a message may carry were accepted")
	} else if _, ok := errors.AsType[*service.InvalidInputError](err); !ok {
		t.Errorf("err = %v, want invalid input", err)
	}
	// Sent earlier, they do not end the conversation.
	if _, req, err = ask(many, "答え", "@metrics/revenue は?"); err != nil {
		t.Fatal(err)
	}
	if got := handed(req.Contents[2]); !slices.Equal(got, want[:1]) || len(handed(req.Contents[0])) != maxAttached-1 {
		t.Errorf("the newest message's attachment should come first: %q, %q", got, handed(req.Contents[0]))
	}

	// A pasted log holds many an @ that names nothing: the lookups stop
	// at the bound, so what comes after it is not attached.
	misses := func(n int) (text string) {
		for i := range n {
			text += fmt.Sprintf("@none/n%d ", i)
		}
		return text
	}
	for n, attached := range map[int][]string{maxMentionLookups - 1: want[:1], maxMentionLookups: nil} {
		if _, req, err = ask(misses(n) + "@metrics/revenue"); err != nil {
			t.Fatal(err)
		}
		if got := handed(req.Contents[0]); !slices.Equal(got, attached) {
			t.Errorf("after %d names of nothing, attached %q, want %q", n, got, attached)
		}
	}

	// The catalog names as many Skills as fit and counts the rest, and
	// says nothing of a rest when all of them fit.
	for i := range maxCatalog - 1 { // skills/close is the other one
		create(fmt.Sprintf("skills/s%d", i), domain.TypeSkills, domain.StatusStable, true)
	}
	catalog := func(want string) {
		t.Helper()
		if _, req, err = ask("売上は?"); err != nil {
			t.Fatal(err)
		}
		_, rest, _ := strings.Cut(req.System, "\n- ほかに ")
		rest, _, _ = strings.Cut(rest, "。")
		if n := strings.Count(req.System, "\n- skills/"); n != maxCatalog || rest != want {
			t.Errorf("the system prompt names %d Skills and a rest of %q, want %d and %q", n, rest, maxCatalog, want)
		}
	}
	catalog("")
	create("skills/one-too-many", domain.TypeSkills, domain.StatusStable, true)
	catalog("1 件ある")
}
