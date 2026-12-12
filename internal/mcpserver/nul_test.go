package mcpserver

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// TestANULArgumentIsRefusedForEveryTool pins the MCP half of the NUL
// refusal: tool arguments are text on their way to the database like a
// REST query or body, and the wrapper every tool is registered through
// refuses one before the handler runs. The server here has no store, so
// reaching the handler would not have answered this.
func TestANULArgumentIsRefusedForEveryTool(t *testing.T) {
	cs := connect(t)
	for _, c := range []struct {
		tool  string
		args  map[string]any
		where string
	}{
		{"search_concepts", map[string]any{"query": "a\x00b"}, "`query`"},
		{"report_outcome", map[string]any{"id": "queries/q", "outcome": "failed", "note": "why\x00"}, "`note`"},
		{"get_concept", map[string]any{"id": "a\x00"}, "`id`"},
	} {
		t.Run(c.tool, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
			if err != nil {
				t.Fatalf("CallTool: %v", err)
			}
			if !res.IsError {
				t.Fatal("expected a tool error")
			}
			text := ""
			for _, content := range res.Content {
				if tc, ok := content.(*mcp.TextContent); ok {
					text += tc.Text
				}
			}
			if want := domain.NULRefusal(c.where); !strings.Contains(text, want) {
				t.Errorf("error %q, want %q", text, want)
			}
		})
	}
}
