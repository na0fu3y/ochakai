package restapi

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/na0fu3y/ochakai/internal/testdb"
)

// Text in another encoding is the caller's to convert, wherever it rides
// in: each place answered a 500 from the database before it was asked.
func TestRESTIntegrationTextThatIsNotUTF8IsRefused(t *testing.T) {
	root := testdb.Unique(t, "it-utf8")
	srv, _ := newIntegrationServer(t)
	sjis := "\x94\x84\x8f\xe3" // 売上 in Shift_JIS
	for _, c := range []struct{ name, method, path, body string }{
		{"body", http.MethodPut, "bundle/" + root + "/a.md", "---\ntype: metric\n---\n" + sjis + "\n"},
		{"frontmatter", http.MethodPut, "bundle/" + root + "/a.md", "---\ntype: metric\ntitle: " + sjis + "\n---\n"},
		{"index.md", http.MethodPut, "bundle/" + root + "/index.md", "# x\n\n* [sub](sub/) - " + sjis + "\n"},
		{"query", http.MethodGet, "search?q=%94%84", ""},
		{"path", http.MethodGet, "bundle/" + root + "/%94%84.md", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), c.method, srv.URL+"/api/v1/"+c.path, bytes.NewReader([]byte(c.body)))
			if err != nil {
				t.Fatal(err)
			}
			if c.body != "" {
				req.Header.Set("Content-Type", "text/markdown")
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if b, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusBadRequest {
				t.Errorf("%s = %d %s, want 400", c.name, resp.StatusCode, b)
			}
		})
	}
}
