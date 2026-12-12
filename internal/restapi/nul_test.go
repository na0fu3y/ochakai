package restapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/service"
)

// TestANULInTheAddressOrABodyIsA400 pins the refusal at the edge: a NUL
// (U+0000) in a path, a query parameter or a JSON body is no text the
// database can hold, and each route used to meet it as a 500 the
// database raised. The handler here has no store, so an answer other
// than the refusal would have panicked or 500'd reaching for one.
func TestANULInTheAddressOrABodyIsA400(t *testing.T) {
	h := Handler(&service.Service{})
	cases := []struct {
		name, method, url, body, where string
	}{
		{"search query", http.MethodGet, "/api/v1/search?q=a%00b", "", `query parameter "q"`},
		{"frontmatter filter", http.MethodGet, "/api/v1/search?q=a&fm.title=%00", "", `query parameter "fm.title"`},
		{"filter key", http.MethodGet, "/api/v1/search?q=a&fm.%00=x", "", `query parameter "fm.\x00"`},
		{"concept path", http.MethodGet, "/api/v1/bundle/a%00b.md", "", "the path"},
		{"file path", http.MethodPut, "/api/v1/bundle/data/a%00.csv", "x", "the path"},
		{"ruling note", http.MethodDelete, "/api/v1/bundle/a.md?note=why%00", "", `query parameter "note"`},
		{"outcome note", http.MethodPost, "/api/v1/usage/a", `{"outcome":"failed","note":"a\u0000b"}`, "`note`"},
		{"move target", http.MethodPost, "/api/v1/move", `{"from":"a","to":"b\u0000"}`, "`to`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, c.url, strings.NewReader(c.body))
			if c.body != "" && strings.HasPrefix(c.body, "{") {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s %s = %d, want 400 (body: %s)", c.method, c.url, rec.Code, rec.Body)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q is not JSON: %v", rec.Body, err)
			}
			if body["code"] != domain.CodeInvalid {
				t.Errorf("code = %q, want %q", body["code"], domain.CodeInvalid)
			}
			if want := domain.NULRefusal(c.where); body["error"] != want {
				t.Errorf("error = %q, want %q", body["error"], want)
			}
		})
	}
}
