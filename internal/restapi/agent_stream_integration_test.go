package restapi

import (
	"bufio"
	"context"
	"errors"
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"

	"github.com/na0fu3y/ochakai/internal/llm/llmtest"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// waiting is a script whose last round waits until it is let go, so a
// test can see what had arrived before the answer was ready.
type waiting struct {
	llmtest.Script
	last chan error
}

func (m *waiting) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	if len(m.Turns) > 0 {
		return m.Script.GenerateContent(ctx, req, stream)
	}
	return func(yield func(*model.LLMResponse, error) bool) {
		select {
		case err := <-m.last:
			yield(nil, err)
		case <-ctx.Done():
			yield(nil, ctx.Err())
		}
	}
}

// TestRESTIntegrationAgentStreamsItsSteps reads each step while the
// answer is still being worked on, and a failure after them as an event
// in the error envelope. The steps name what the person may read: an id
// that resolves to nothing for them is not one.
func TestRESTIntegrationAgentStreamsItsSteps(t *testing.T) {
	svc := newIntegrationService(t)
	srv := checkedServer(t, Handler(svc))
	root := testdb.Unique(t, "agentstream")
	id, fresh := root+"/revenue", root+"/gross-margin"
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{"type": "Metric", "id": id, "title": "Revenue"}), true)
	resp.Body.Close()
	removeEntries(t, srv, id, fresh)

	m := &waiting{last: make(chan error), Turns: []*genai.Content{
		llmtest.Call("search_concepts", map[string]any{"query": "売上"}),
		llmtest.Call("get_concept", map[string]any{"id": root + "/no-such"}),
		llmtest.Call("get_concept", map[string]any{"id": id}),
		llmtest.Call("get_concept", map[string]any{"id": id}),
		llmtest.Call("write_draft", map[string]any{"id": fresh, "document": "---\ntype: Metric\n---\nx\n"}),
	}}
	svc.Model = m

	// Not checkedServer: it reads a response whole before passing it on.
	live := httptest.NewServer(Handler(svc))
	defer live.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, live.URL+"/api/v1/agent",
		strings.NewReader(`{"messages":[{"role":"user","text":"売上は?"}]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	next := func() string {
		var got []string
		for lines.Scan() && lines.Text() != "" {
			got = append(got, lines.Text())
		}
		return strings.Join(got, " ")
	}
	for _, want := range []string{
		`event: search data: {"query":"売上"}`,
		`event: read data: {"id":"` + id + `"}`,
		`event: draft data: {"id":"` + fresh + `"}`,
	} {
		if got := next(); got != want {
			t.Fatalf("event = %q, want %q", got, want)
		}
	}
	m.last <- errors.New("the model's own words")
	if got, want := next(), `event: error data: {"code":"internal","error":"internal error"}`; got != want {
		t.Errorf("event = %q, want %q", got, want)
	}
}
