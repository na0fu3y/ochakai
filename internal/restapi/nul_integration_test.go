package restapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// TestRESTIntegrationANULIsRefusedNotA500 is the write that started it:
// `title: "a\0b"` is a YAML escape for a NUL, and PostgreSQL's text and
// jsonb cannot hold one, so the PUT came back a 500 carrying the
// database's "invalid byte sequence for encoding UTF8: 0x00". Against a
// real database, each representative place a NUL can ride in on is now a
// 400 with the closed vocabulary's `invalid`, naming where it was — and
// nothing is stored. An import reads that 400 as a skip (isInvalid).
func TestRESTIntegrationANULIsRefusedNotA500(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	id := "nulprobe/" + strings.ReplaceAll(t.Name(), "/", "-")
	removeEntries(t, srv, id)

	for _, c := range []struct{ name, doc, where string }{
		{"title escape", "---\ntype: metric\ntitle: \"a\\0b\"\n---\nbody\n", "frontmatter `title`"},
		{"tag", "---\ntype: metric\ntags: [\"a\\0\"]\n---\nbody\n", "frontmatter `tags[0]`"},
		{"source", "---\ntype: metric\nsources: [{resource: \"r\\0\"}]\n---\nbody\n", "frontmatter `sources[0].resource`"},
		{"extension key", "---\ntype: metric\nx-team: {owner: \"\\0\"}\n---\nbody\n", "frontmatter `x-team.owner`"},
		{"raw byte in the body", "---\ntype: metric\n---\nbo\x00dy\n", "`body`"},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := putDoc(t, srv.URL, id, []byte(c.doc), false)
			var e struct{ Error, Code string }
			if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest || e.Code != domain.CodeInvalid {
				t.Fatalf("PUT = %d %q, want 400 %q (%s)", resp.StatusCode, e.Code, domain.CodeInvalid, e.Error)
			}
			if !strings.Contains(e.Error, c.where+" holds a NUL") {
				t.Errorf("error = %q, want it to name %s", e.Error, c.where)
			}
		})
	}
	resp, err := http.Get(srv.URL + "/api/v1/bundle/" + id + ".md")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET after the refused writes = %d, want 404: nothing should have been stored", resp.StatusCode)
	}

	// A query parameter reaches the database as text the same way.
	resp, err = http.Get(srv.URL + "/api/v1/search?q=a%00b")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("search with a NUL = %d, want 400", resp.StatusCode)
	}
}
