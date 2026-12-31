// Package llmtest is a model that says what a test wrote for it.
package llmtest

import (
	"context"
	"errors"
	"iter"
	"slices"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

// Script answers each request with the next of Turns, and keeps the
// requests it saw.
type Script struct {
	Turns []*genai.Content
	Seen  []Request
}

// Request is what one call handed the model.
type Request struct {
	System   string
	Contents []*genai.Content
	Tools    []string // the names of the functions offered
}

func (s *Script) Name() string { return "script" }

func (s *Script) Capabilities() model.Capabilities { return model.Capabilities{} }

func (s *Script) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		s.Seen = append(s.Seen, read(req))
		if len(s.Turns) == 0 {
			yield(nil, errors.New("script ran out"))
			return
		}
		t := s.Turns[0]
		s.Turns = s.Turns[1:]
		yield(&model.LLMResponse{Content: t, FinishReason: genai.FinishReasonStop}, nil)
	}
}

func read(req *model.LLMRequest) Request {
	r := Request{Contents: slices.Clone(req.Contents)}
	if req.Config == nil {
		return r
	}
	if req.Config.SystemInstruction != nil {
		for _, p := range req.Config.SystemInstruction.Parts {
			r.System += p.Text
		}
	}
	for _, t := range req.Config.Tools {
		for _, f := range t.FunctionDeclarations {
			r.Tools = append(r.Tools, f.Name)
		}
	}
	return r
}

// Text is a turn that answers with s.
func Text(s string) *genai.Content { return genai.NewContentFromText(s, genai.RoleModel) }

// Call is a turn that asks for one tool.
func Call(name string, args map[string]any) *genai.Content {
	return genai.NewContentFromFunctionCall(name, args, genai.RoleModel)
}
