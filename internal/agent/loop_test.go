package agent

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"google.golang.org/genai"

	"github.com/na0fu3y/ochakai/internal/llm/llmtest"
	"github.com/na0fu3y/ochakai/internal/service"
)

// asking puts several calls in one turn.
func asking(turns ...*genai.Content) *genai.Content {
	c := &genai.Content{Role: genai.RoleModel}
	for _, t := range turns {
		c.Parts = append(c.Parts, t.Parts...)
	}
	return c
}

// The kit runs the loop and says nothing of its own to the model: the
// conversation is what was sent, turn for turn, and the instructions are
// ochakai's.
func TestTheModelHearsOnlyWhatOchakaiSays(t *testing.T) {
	m := &llmtest.Script{Turns: []*genai.Content{text("答え")}}
	msgs := []Message{
		{Role: "user", Text: "一"}, {Role: "user", Text: "二 {braces}"}, {Role: "agent", Text: "三"},
		{Role: "agent", Text: "四"}, {Role: "user", Text: "五"},
	}
	if _, err := Run(context.Background(), &service.Service{Model: m}, msgs, false); err != nil {
		t.Fatal(err)
	}
	want, err := validate(msgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Seen[0].Contents; !reflect.DeepEqual(got, want) {
		t.Errorf("the model was handed %+v, want %+v", got, want)
	}
	if sys := m.Seen[0].System; !strings.HasPrefix(sys, system) || strings.Contains(sys, "internal name") {
		t.Errorf("the instructions are not ochakai's own: %s", sys)
	}
}

// Several calls in one turn run one at a time in the order they were
// asked for, and go back to the model in that order.
func TestToolsRunInTheOrderTheyWereAskedFor(t *testing.T) {
	m := &llmtest.Script{Turns: []*genai.Content{
		asking(call("write_draft", nil), call("search_concepts", nil), call("no_such_tool", nil), call("list_concepts", nil)),
		text("ok"),
	}}
	if _, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false); err != nil {
		t.Fatal(err)
	}
	last := m.Seen[1].Contents[len(m.Seen[1].Contents)-1]
	var names []string
	for _, p := range last.Parts {
		names = append(names, p.FunctionResponse.Name)
	}
	if want := []string{"write_draft", "search_concepts", "no_such_tool", "list_concepts"}; !slices.Equal(names, want) {
		t.Errorf("handed back %v, want %v", names, want)
	}
}

// A proposal is the person's turn: what the model asked for beside it is
// not run, and it is not asked again.
func TestNothingRunsBesideAProposal(t *testing.T) {
	m := &llmtest.Script{Turns: []*genai.Content{asking(
		text("数えてみる"),
		call("search_concepts", map[string]any{"query": "売上"}),
		call("propose_sql", map[string]any{"query": "SELECT 1", "purpose": "確かめる"}),
		call("propose_sql", map[string]any{"query": "SELECT 2"}),
	)}}
	var steps []Step
	ans, err := Watch(context.Background(), &service.Service{Model: m}, Ask{Messages: []Message{{Role: "user", Text: "q"}}}, false,
		func(s Step) { steps = append(steps, s) })
	if err != nil {
		t.Fatal(err)
	}
	if ans.SQL == nil || ans.SQL.Query != "SELECT 1" || ans.Text != "数えてみる" {
		t.Errorf("answer = %+v", ans)
	}
	if len(steps) != 0 || len(m.Seen) != 1 {
		t.Errorf("ran %v, asked the model %d times", steps, len(m.Seen))
	}
}

func TestAProposalWithoutAQueryGoesBackToTheModel(t *testing.T) {
	m := &llmtest.Script{Turns: []*genai.Content{call("propose_sql", map[string]any{"purpose": "x"}), text("答え")}}
	ans, err := Run(context.Background(), &service.Service{Model: m}, []Message{{Role: "user", Text: "q"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	resp := m.Seen[1].Contents[len(m.Seen[1].Contents)-1].Parts[0].FunctionResponse
	if e, _ := resp.Response["error"].(string); ans.SQL != nil || ans.Text != "答え" || !strings.Contains(e, "needs a query") {
		t.Errorf("answer = %+v, handed back %+v", ans, resp)
	}
}
