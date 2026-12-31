package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

// answering is Vertex AI saying one thing, and what it was asked.
type answering struct {
	status int
	body   string
	asked  []*http.Request
	sent   string
}

func (a *answering) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	a.asked, a.sent = append(a.asked, r), string(b)
	return &http.Response{StatusCode: a.status, Status: http.StatusText(a.status), Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(a.body)), Request: r}, nil
}

const ok = `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}]}`

func geminiOver(t *testing.T, a *answering, location string) Model {
	t.Helper()
	m, err := newGemini(context.Background(), a, "p", location, "gemini-x")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func question() *model.LLMRequest {
	return &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("売上は?", genai.RoleUser)}}
}

// The text goes where the operator chose and as the service identity,
// whatever the environment holds for the client library.
func TestTheRequestStaysInTheRegion(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "not-to-be-sent")
	t.Setenv("GOOGLE_VERTEX_BASE_URL", "https://elsewhere.example/")
	t.Setenv("GOOGLE_CLOUD_LOCATION", "us-central1")
	for location, host := range map[string]string{
		"asia-northeast1": "asia-northeast1-aiplatform.googleapis.com",
		"global":          "aiplatform.googleapis.com",
		"us":              "aiplatform.googleapis.com",
		"eu":              "aiplatform.googleapis.com",
	} {
		a := &answering{status: http.StatusOK, body: ok}
		if err := Probe(context.Background(), geminiOver(t, a, location)); err != nil {
			t.Fatal(err)
		}
		want := "https://" + host + "/v1/projects/p/locations/" + location + "/publishers/google/models/gemini-x:generateContent"
		if got := a.asked[0].URL.String(); got != want {
			t.Errorf("%s: asked %s, want %s", location, got, want)
		}
		if a.asked[0].Header.Get("x-goog-api-key") != "" {
			t.Errorf("%s: an API key was sent", location)
		}
	}
}

func TestGenerateRetriesOnlyWhatIsBusy(t *testing.T) {
	defer func(d time.Duration) { backoff = d }(backoff)
	backoff = time.Millisecond

	for status, attempts := range map[int]int{
		http.StatusTooManyRequests:    maxAttempts,
		http.StatusServiceUnavailable: maxAttempts,
		http.StatusBadRequest:         1,
		http.StatusNotFound:           1, // a model this region does not carry
	} {
		a := &answering{status: status, body: `{"error":{"code":0,"message":"why it failed"}}`}
		err := Probe(context.Background(), geminiOver(t, a, "global"))
		if err == nil || !strings.Contains(err.Error(), "why it failed") {
			t.Errorf("%d: err = %v, want what Vertex AI said", status, err)
		}
		if len(a.asked) != attempts {
			t.Errorf("%d: %d attempts, want %d", status, len(a.asked), attempts)
		}
	}
}

func TestGenerateSaysWhenNothingCameBack(t *testing.T) {
	for body, want := range map[string]string{
		`{"promptFeedback":{"blockReason":"SAFETY"}}`: "SAFETY",
		`{}`: "no answer",
	} {
		_, err := Generate(context.Background(), geminiOver(t, &answering{status: http.StatusOK, body: body}, "global"), question())
		if !errors.Is(err, ErrNoAnswer) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", body, err)
		}
	}
	// A candidate that ran out of room says why it stopped; the model is
	// there, so this is no failure of the probe's.
	m := geminiOver(t, &answering{status: http.StatusOK, body: `{"candidates":[{"finishReason":"MAX_TOKENS"}]}`}, "global")
	resp, err := Generate(context.Background(), m, question())
	if err != nil || resp.FinishReason != genai.FinishReasonMaxTokens {
		t.Errorf("resp = %+v, err = %v", resp, err)
	}
}

// A thinking model refuses a function call handed back without the
// signature it attached, so the signature survives the round trip.
func TestAThoughtSignatureTravelsBack(t *testing.T) {
	a := &answering{status: http.StatusOK, body: `{"candidates":[{"content":{"role":"model","parts":[
		{"functionCall":{"name":"get_concept","args":{"id":"x"}},"thoughtSignature":"c2ln"}]}}]}`}
	m := geminiOver(t, a, "global")
	req := question()
	resp, err := Generate(context.Background(), m, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Contents = append(req.Contents, resp.Content,
		genai.NewContentFromFunctionResponse("get_concept", map[string]any{"result": "x"}, genai.RoleUser))
	if _, err := Generate(context.Background(), m, req); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Contents []struct{ Parts []map[string]any }
	}
	if err := json.Unmarshal([]byte(a.sent), &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.Contents) != 3 || sent.Contents[1].Parts[0]["thoughtSignature"] != "c2ln" {
		t.Errorf("the signature was dropped: %s", a.sent)
	}
}
