// Package llm is the one place ochakai talks to a generative model
// (design doc 0142). It asks Gemini on Vertex AI, through the Agent
// Development Kit's client, and nothing else: the model runs in the
// deployment's region and is called with the service identity, so there
// is no API key to read.
//
// The kit is known here and in internal/agent and nowhere else, so an
// upgrade that breaks something breaks it in these two places.
package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/genai"
)

// Model generates the next turn of a conversation. The agent loop is
// written against this so its tests do not need Vertex AI. Its Name is
// the model id, e.g. "gemini-2.5-flash" — what a write made through the
// agent says produced it.
type Model = model.LLM

// ErrNoAnswer is a response with no candidate — a prompt the model
// declined, or an empty generation.
var ErrNoAnswer = errors.New("the model returned no answer")

// NewGemini builds a client for projects/<project>/locations/<location>/
// publishers/google/models/<name>, authenticated with Application
// Default Credentials — the Cloud Run service identity, or a developer's
// `gcloud auth application-default login`.
func NewGemini(ctx context.Context, project, location, name string) (Model, error) {
	ts, err := google.DefaultTokenSource(ctx, "https://www.googleapis.com/auth/cloud-platform")
	if err != nil {
		return nil, fmt.Errorf("no credentials for Vertex AI (ADC): %w", err)
	}
	return newGemini(ctx, oauth2.NewClient(ctx, ts).Transport, project, location, name)
}

// backoff is the wait before the first retry; each further one waits
// twice as long, for maxAttempts in all — about half a minute, which is
// how long a shared quota's 429 was seen to last on a real deployment
// (2026-09-25: three attempts over five seconds all met it). A variable
// so tests do not sleep for real.
var backoff = time.Second

const maxAttempts = 6

// newGemini says where the request goes and as whom, leaving the client
// library nothing to read from the environment: GOOGLE_API_KEY and
// GOOGLE_VERTEX_BASE_URL would otherwise change both.
func newGemini(ctx context.Context, transport http.RoundTripper, project, location, name string) (Model, error) {
	return gemini.NewModel(ctx, name, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  project,
		Location: location,
		// One generation, not the whole conversation: the agent loop makes
		// several of these and bounds the total itself.
		HTTPClient: &http.Client{Transport: transport, Timeout: 90 * time.Second},
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    host(location),
			APIVersion: "v1",
			RetryOptions: &genai.HTTPRetryOptions{
				Attempts:     new(int32(maxAttempts)),
				InitialDelay: new(backoff.Seconds()),
				Jitter:       new(0.0),
			},
		},
	})
}

// host is where a location is served. A regional location gets its
// regional host so the text is processed where the operator chose
// (design doc 0142 §5, the rule 0147 §1.2 set for embeddings); global and
// the us/eu multi-regions use the plain one.
func host(location string) string {
	switch location {
	case "global", "us", "eu":
		return "https://aiplatform.googleapis.com/"
	}
	return "https://" + location + "-aiplatform.googleapis.com/"
}

// Generate asks m once and returns its whole answer. The kit reports a
// request with no candidate as a response; here it is ErrNoAnswer. A
// candidate that says nothing is returned, for its finish reason.
func Generate(ctx context.Context, m Model, req *model.LLMRequest) (*model.LLMResponse, error) {
	var last *model.LLMResponse
	for resp, err := range m.GenerateContent(ctx, req, false) {
		if err != nil {
			return nil, err
		}
		last = resp
	}
	if last == nil {
		return nil, ErrNoAnswer
	}
	if last.FinishReason == "" && (last.Content == nil || len(last.Content.Parts) == 0) {
		if last.ErrorCode != "" {
			return nil, fmt.Errorf("%w: blocked (%s)", ErrNoAnswer, last.ErrorCode)
		}
		return nil, ErrNoAnswer
	}
	return last, nil
}

// Probe makes one short generation, to learn whether m answers at all.
func Probe(ctx context.Context, m Model) error {
	_, err := Generate(ctx, m, &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("ochakai", genai.RoleUser)},
		Config:   &genai.GenerateContentConfig{MaxOutputTokens: 8192},
	})
	return err
}
