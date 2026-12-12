package domain

import "testing"

// TestNULAtNamesTheValueByItsWireName pins what a refusal says: the path
// a caller would write the value at, not a Go field name, so the 400
// points at the key in their document or body.
func TestNULAtNamesTheValueByItsWireName(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string // "" means no NUL
	}{
		{"clean entry", &Knowledge{Title: "a", Tags: []string{"b"}, Attrs: map[string]any{"x": "y"}}, ""},
		{"title", &Knowledge{Title: "a\x00b"}, "title"},
		{"tag", &Knowledge{Tags: []string{"ok", "a\x00"}}, "tags[1]"},
		{"source", &Knowledge{Sources: []Source{{Resource: "r\x00"}}}, "sources[0].resource"},
		{"nested attr", &Knowledge{Attrs: map[string]any{"x-team": map[string]any{"owner": []any{"\x00"}}}}, "attrs.x-team.owner[0]"},
		{"attr key", &Knowledge{Attrs: map[string]any{"x-\x00": 1}}, `attrs."x-\x00"`},
		{"body", &Knowledge{Body: "line\x00"}, "body"},
		// Doc is not on the wire (json:"-"); the caller asks about the
		// bytes on its own terms.
		{"doc skipped", &Knowledge{Doc: "\x00"}, ""},
		// A file's contents are bytes, not text, and may hold anything.
		{"bytes skipped", struct{ B []byte }{[]byte{0}}, ""},
		{"plain map", map[string][]string{"q": {"a", "b\x00"}}, "q[1]"},
		{"nil pointer", (*Knowledge)(nil), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := NULAt(c.v)
			if ok != (c.want != "") || (ok && got != c.want) {
				t.Errorf("NULAt = %q, %v; want %q", got, ok, c.want)
			}
		})
	}
}
