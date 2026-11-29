package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
)

// TestValidateRefusesANULAnywhereAWriteStoresText pins the one check
// every concept write passes: a NUL (U+0000) cannot be held by the text
// and jsonb a concept is stored in, and reached the database as a 500
// until validate asked. Each case names where the refusal must point.
func TestValidateRefusesANULAnywhereAWriteStoresText(t *testing.T) {
	cases := []struct {
		name, doc, where string
	}{
		{"title escape", "---\ntype: metric\ntitle: \"a\\0b\"\n---\nbody\n", "frontmatter `title`"},
		{"description escape", "---\ntype: metric\ndescription: \"\\0\"\n---\n", "frontmatter `description`"},
		{"tag", "---\ntype: metric\ntags: [ok, \"a\\0\"]\n---\n", "frontmatter `tags[1]`"},
		{"source", "---\ntype: metric\nsources: [{resource: \"r\\0\"}]\n---\n", "frontmatter `sources[0].resource`"},
		{"parameter", "---\ntype: Attested Computation\nruntime: sql\nparameters: [{name: \"p\\0\", type: string}]\n---\n", "frontmatter `parameters[0].name`"},
		{"extension value", "---\ntype: metric\nx-team: \"\\0\"\n---\n", "frontmatter `x-team`"},
		{"extension key", "---\ntype: metric\n\"x-\\0\": 1\n---\n", "frontmatter `\"x-\\x00\"`"},
		{"ochakai key", "---\ntype: metric\nx-ochakai-status-note: \"\\0\"\n---\n", "frontmatter `x-ochakai-status-note`"},
		// Dropped by the parse with a note, and still indexed.
		{"dropped value", "---\ntype: metric\ntitle: {a: \"\\0\"}\n---\n", "frontmatter `title.a`"},
		{"bad stale_after", "---\ntype: metric\nstale_after: \"2026\\0\"\n---\n", "frontmatter `stale_after`"},
		{"raw byte in the body", "---\ntype: metric\n---\nbo\x00dy\n", "`body`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, _, err := okf.Parse([]byte(c.doc))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			k := &d.Knowledge
			k.ID = "probe/nul"
			err = validate(k)
			if _, ok := errors.AsType[*InvalidInputError](err); !ok {
				t.Fatalf("validate = %v, want an invalid-input refusal", err)
			}
			if !strings.Contains(err.Error(), c.where+" holds a NUL") {
				t.Errorf("validate = %q, want it to name %s", err, c.where)
			}
		})
	}

	// An entry composed in memory has no document, and its fields are
	// asked instead.
	err := validate(&domain.Knowledge{ID: "probe/nul", Type: "metric", Attrs: map[string]any{"x-a": []any{"\x00"}}})
	if err == nil || !strings.Contains(err.Error(), "`attrs.x-a[0]` holds a NUL") {
		t.Errorf("validate(composed) = %v, want the attr named", err)
	}

	// `\0` as two characters in the body is prose, not a NUL.
	d, _, err := okf.Parse([]byte("---\ntype: metric\ntitle: \"a\\\\0\"\n---\nwrite `\\0` to mean NUL\n"))
	if err != nil {
		t.Fatal(err)
	}
	d.ID = "probe/nul"
	if err := validate(&d.Knowledge); err != nil {
		t.Errorf("validate(backslash-zero as text) = %v, want nil", err)
	}
}
