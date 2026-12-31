package agent

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/platform"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/toolutils"
	"google.golang.org/genai"

	"github.com/na0fu3y/ochakai/internal/llm"
)

// This file is where the agent meets the Agent Development Kit: the kit
// runs the loop — ask the model, run the tools it calls, hand the results
// back — and what the answer may say, read and write is decided in
// agent.go.

// adkName names the app and the agent to the kit. An event of the
// conversation with this author is the agent's own turn.
const adkName = "ochakai"

// converse runs the conversation until the model answers or proposes a
// query, and returns the turn it stopped at.
func (r *run) converse(ctx context.Context, sys string, contents []*genai.Content, decls []*genai.FunctionDeclaration) (*genai.Content, error) {
	tools := make([]tool.Tool, len(decls))
	for i, d := range decls {
		tools[i] = &function{run: r, decl: d}
	}
	ag, err := llmagent.New(llmagent.Config{
		Name:  adkName,
		Model: &speaker{Model: r.svc.Model, system: sys},
		Tools: tools,
		GenerateContentConfig: &genai.GenerateContentConfig{
			Temperature: new(float32(0.2)), MaxOutputTokens: 8192,
		},
	})
	if err != nil {
		return nil, err
	}
	// The session lives as long as the call: the server keeps no
	// conversation, so each one is laid out again from what was sent.
	sessions := session.InMemoryService()
	made, err := sessions.Create(ctx, &session.CreateRequest{AppName: adkName, UserID: "asker"})
	if err != nil {
		return nil, err
	}
	last := len(contents) - 1
	for _, c := range contents[:last] {
		ev := session.NewEvent(ctx, "earlier")
		ev.Author, ev.Content = "user", c
		if c.Role == genai.RoleModel {
			ev.Author = adkName
		}
		if err := sessions.AppendEvent(ctx, made.Session, ev); err != nil {
			return nil, err
		}
	}
	runs, err := runner.New(runner.Config{AppName: adkName, Agent: ag, SessionService: sessions})
	if err != nil {
		return nil, err
	}
	// One tool at a time, in the order they were asked for: the steps are
	// told in that order, and a turn's drafts are counted against a limit.
	ctx = platform.WithTaskRunner(ctx, func(ctx context.Context, tasks []func(context.Context)) {
		for _, t := range tasks {
			t(ctx)
		}
	})
	var turn *genai.Content
	for ev, err := range runs.Run(ctx, "asker", made.Session.ID(), contents[last], agent.RunConfig{MaxLLMCalls: maxRounds}) {
		if errors.Is(err, agent.ErrLLMCallsLimitExceeded) {
			return nil, fmt.Errorf("the agent did not finish within %d rounds of reading", maxRounds)
		}
		if err != nil {
			return nil, fmt.Errorf("the agent could not answer: %w", err)
		}
		if ev.Content != nil {
			turn = ev.Content
		}
	}
	if turn == nil {
		return nil, fmt.Errorf("the agent could not answer: %w", llm.ErrNoAnswer)
	}
	return turn, nil
}

// speaker is the deployment's model as one conversation uses it: with
// ochakai's instructions and no others, asked once more when it stumbles,
// and held to one thing at a time when it proposes a query.
type speaker struct {
	llm.Model
	system  string
	retried bool
}

func (s *speaker) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	// Set whole rather than added to: the kit writes a line of its own
	// here, in English, about the agent's internal name.
	req.Config.SystemInstruction = &genai.Content{Role: "system", Parts: []*genai.Part{{Text: s.system}}}
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(s.generate(ctx, req))
	}
}

func (s *speaker) generate(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	resp, err := llm.Generate(ctx, s.Model, req)
	if err == nil && !says(resp.Content) {
		err = fmt.Errorf("finish reason %q: %w", resp.FinishReason, llm.ErrNoAnswer)
	}
	if errors.Is(err, llm.ErrNoAnswer) && !s.retried {
		// A turn with neither text nor a call is the model stumbling, not
		// answering (seen on a real run after reading a job log): ask once
		// more before failing the person's question with it.
		s.retried = true
		return s.generate(ctx, req)
	}
	if err != nil {
		return nil, err
	}
	if _, c := proposal(resp.Content); c != nil {
		// The turn ends at the proposal, whatever else the model asked for
		// in it: the next step is the person's, so nothing else is run.
		resp.Content.Parts = slices.DeleteFunc(resp.Content.Parts, func(p *genai.Part) bool {
			return p.FunctionCall != nil && p.FunctionCall != c
		})
	}
	return resp, nil
}

// says reports whether a turn holds an answer or a call.
func says(c *genai.Content) bool {
	return textOf(c) != "" || c != nil && slices.ContainsFunc(c.Parts, func(p *genai.Part) bool { return p.FunctionCall != nil })
}

// textOf joins what a turn says, leaving out what the model thought.
func textOf(c *genai.Content) string {
	if c == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range c.Parts {
		if !p.Thought {
			b.WriteString(p.Text)
		}
	}
	return strings.TrimSpace(b.String())
}

// function is one declared tool, run by the call that declared it.
type function struct {
	run  *run
	decl *genai.FunctionDeclaration
}

func (f *function) Name() string                            { return f.decl.Name }
func (f *function) Description() string                     { return f.decl.Description }
func (f *function) Declaration() *genai.FunctionDeclaration { return f.decl }

// IsLongRunning marks the one call the server does not answer. The kit
// stops at a long-running call that has returned nothing yet; what a
// query returns comes from the person who runs it.
func (f *function) IsLongRunning() bool { return f.decl == proposeSQL }

func (f *function) ProcessRequest(_ agent.Context, req *model.LLMRequest) error {
	return toolutils.PackTool(req, f)
}

func (f *function) Run(ctx agent.Context, in any) (map[string]any, error) {
	a, _ := in.(map[string]any)
	if f.decl == proposeSQL && args(a).str("query") != "" {
		return nil, nil
	}
	return f.run.call(ctx, f.decl.Name, a), nil
}
