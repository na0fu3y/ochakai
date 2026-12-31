package restapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/na0fu3y/ochakai/internal/llm/llmtest"
	"github.com/na0fu3y/ochakai/internal/store"
)

// TestRESTIntegrationAConversationIsKept walks a conversation through the
// wire (decision 0176): begun, gone on with, listed with its answers and
// without the rows a query returned, and deleted whole — every request
// and response checked against api/openapi.yaml on the way.
func TestRESTIntegrationAConversationIsKept(t *testing.T) {
	svc := newIntegrationService(t)
	srv := checkedServer(t, Handler(svc))
	m := &llmtest.Script{Turns: []*genai.Content{
		llmtest.Text("一つ目の答え"), llmtest.Text("二つ目の答え"), llmtest.Text("別の会話の答え"),
		llmtest.Text("要約"),
	}}
	svc.Model = m

	type reply struct{ Conversation, Turn string }
	ask := func(query, body string) (int, reply) {
		t.Helper()
		res, err := http.Post(srv.URL+"/api/v1/agent"+query, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		var r reply
		if err := json.Unmarshal(b, &r); err != nil {
			t.Fatalf("%d: %s", res.StatusCode, b)
		}
		return res.StatusCode, r
	}
	remove := func(id string) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/agent/turns/"+id, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	listed := func() map[string]store.AgentTurn {
		t.Helper()
		var page struct {
			Turns []store.AgentTurn `json:"turns"`
		}
		getJSON(t, srv.URL+"/api/v1/agent/turns?limit=100", &page)
		out := map[string]store.AgentTurn{}
		for _, tr := range page.Turns {
			out[tr.ID] = tr
		}
		return out
	}

	const q = `{"role":"user","text":"先月の売上は?"}`
	code, first := ask("", `{"messages":[`+q+`]}`)
	if code != http.StatusOK || first.Conversation == "" || first.Turn == "" {
		t.Fatalf("a first question = %d, %+v", code, first)
	}
	result, _ := json.Marshal("実行 SQL(売上):\n```sql\nSELECT 1\n```\n\n結果(1 行):\n| x |\n|---|\n| 秘密の行 |")
	next := `{"messages":[` + q + `,{"role":"agent","text":"一つ目の答え"},{"role":"user","text":` + string(result) + `}],"conversation":"` + first.Conversation + `"`
	const job = `,"job":{"project":"p","location":"asia-northeast1","id":"job_1","at":"2026-12-31T00:00:00Z"}}`
	code, second := ask("", next+job)
	if code != http.StatusOK || second.Conversation != first.Conversation || second.Turn == first.Turn {
		t.Fatalf("going on = %d, %+v; want another turn of %s", code, second, first.Conversation)
	}
	_, other := ask("", `{"messages":[`+q+`]}`)
	if other.Conversation == "" || other.Conversation == first.Conversation {
		t.Fatalf("the same question asked anew is in conversation %q, want one of its own", other.Conversation)
	}

	turns := listed()
	got := turns[second.Turn]
	if turns[first.Turn].Answer != "一つ目の答え" || got.Answer != "二つ目の答え" || got.Conversation != first.Conversation {
		t.Errorf("kept %+v and %+v, want both answers in one conversation", turns[first.Turn], got)
	}
	if !strings.Contains(got.Latest, "SELECT 1") || strings.Contains(got.Latest, "秘密の行") {
		t.Errorf("latest = %q, want the query without its rows", got.Latest)
	}
	want := store.TurnJob{Project: "p", Location: "asia-northeast1", ID: "job_1", At: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)}
	if got.Job == nil || got.Job.ID != want.ID || got.Job.Project != want.Project || got.Job.Location != want.Location || !got.Job.At.Equal(want.At) {
		t.Errorf("job = %+v, want %+v", got.Job, want)
	}

	// A dry run is nobody's question: it answers and keeps nothing.
	if code, r := ask("?dry_run=true", next+"}"); code != http.StatusOK || r != (reply{}) {
		t.Errorf("a dry run = %d, %+v; want an answer that names nothing kept", code, r)
	}
	if n := len(listed()); n != len(turns) {
		t.Errorf("a dry run left %d turns, want %d", n, len(turns))
	}

	// Refused before the model is asked.
	asked := len(m.Seen)
	if code, _ := ask("", `{"messages":[`+q+`],"conversation":"nobody's"}`); code != http.StatusNotFound {
		t.Errorf("a conversation that is not there = %d, want 404", code)
	}
	if len(m.Seen) != asked {
		t.Errorf("the model was asked %d times for calls that were refused", len(m.Seen)-asked)
	}

	if code := remove(second.Turn); code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", code)
	}
	turns = listed()
	for _, id := range []string{first.Turn, second.Turn} {
		if _, ok := turns[id]; ok {
			t.Errorf("turn %s outlived its conversation", id)
		}
	}
	if _, ok := turns[other.Turn]; !ok {
		t.Error("deleting one conversation took another with it")
	}
	if code := remove(first.Turn); code != http.StatusNotFound {
		t.Errorf("deleting it again = %d, want 404", code)
	}
	if code, _ := ask("", next+"}"); code != http.StatusNotFound {
		t.Errorf("going on with a deleted conversation = %d, want 404", code)
	}
	if code := remove(other.Turn); code != http.StatusNoContent {
		t.Errorf("delete = %d, want 204", code)
	}
}
