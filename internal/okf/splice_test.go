package okf

import (
	"strings"
	"testing"
)

// An edit by key changes the bytes of that key and no others (SPEC §4: a
// producer that modifies a file SHOULD NOT re-serialize what it did not
// change), so these pin the whole document, not a substring of it.
func TestSetFrontmatterKeysExactBytes(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		set      []string
		unset    []string
		want     string
	}{
		{
			name: "a key replaced where it stands",
			in:   "---\ntype: M\ntitle: a\nx: 1\n---\nb\n",
			set:  []string{"title", `"z"`},
			want: "---\ntype: M\ntitle: z\nx: 1\n---\nb\n",
		},
		{
			name:  "a key removed from between two others",
			in:    "---\ntype: M\ntitle: a\nx: 1\n---\nb\n",
			unset: []string{"title"},
			want:  "---\ntype: M\nx: 1\n---\nb\n",
		},
		{
			name:  "the only key removed leaves an empty block",
			in:    "---\ntype: M\n---\nb\n",
			unset: []string{"type"},
			want:  "---\n---\nb\n",
		},
		{
			// The blank line introduces the key after it, which stays.
			name:  "a blank line after a removed key that is not the last",
			in:    "---\na: 1\n\nb: 2\n---\n",
			unset: []string{"a"},
			want:  "---\n\nb: 2\n---\n",
		},
		{
			// A column-0 comment after the last key is nobody's: it is not
			// inside the key's value, so it is not taken out with it.
			name:  "a trailing comment after the last key when it is unset",
			in:    "---\na: 1\nb: 2\n# trailing\n---\n",
			unset: []string{"b"},
			want:  "---\na: 1\n# trailing\n---\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := SetFrontmatterKeys([]byte(tc.in), set(tc.set...), tc.unset)
			if err != nil {
				t.Fatalf("SetFrontmatterKeys: %v", err)
			}
			if string(out) != tc.want {
				t.Errorf("got  %q\nwant %q", out, tc.want)
			}
		})
	}
}

// The safety net: a splice whose arithmetic is right and whose result
// does not read back is refused, whether it set a key or only unset one.
// An anchor is such a block — taking its key out, or rewriting it, leaves
// an alias that names nothing.
func TestSetFrontmatterKeysRefusesAResultThatDoesNotReadBack(t *testing.T) {
	doc := "---\na: &x 1\nb: *x\n---\n"
	if out, err := SetFrontmatterKeys([]byte(doc), set("a", "2"), nil); err == nil {
		t.Errorf("setting an anchored key was accepted:\n%s", out)
	}
	if out, err := SetFrontmatterKeys([]byte(doc), nil, []string{"a"}); err == nil {
		t.Errorf("unsetting an anchored key was accepted:\n%s", out)
	}
	// And an edit that asks for nothing is nothing.
	if out, err := SetFrontmatterKeys([]byte(doc), nil, nil); err != nil || string(out) != doc {
		t.Errorf("an empty edit = %q, %v", out, err)
	}
}

func TestSetFrontmatterKeysRefusesAnEmptyKey(t *testing.T) {
	for _, key := range []string{"", "a:b", "a#b", "a\nb", "\xff"} { // "\xff" renders as !!binary and reads back as another key
		if _, err := SetFrontmatterKeys([]byte("---\ntype: M\n---\n"), set(key, `"x"`), nil); err == nil {
			t.Errorf("SetFrontmatterKeys accepted the key %q", key)
		}
	}
}

// The mapping's column is read off its first key, past blank lines and
// comments at any column.
func TestFrontmatterIndentSkipsCommentsAndBlanks(t *testing.T) {
	for fm, want := range map[string]int{
		"# c\n  a: 1\n  b: 2\n": 2,
		"\n   a: 1\n":           3,
		"  # c\n a: 1\n":        1,
		"a: 1\n":                0,
		"# only a comment\n":    0,
	} {
		if got := frontmatterIndent(fm); got != want {
			t.Errorf("frontmatterIndent(%q) = %d, want %d", fm, got, want)
		}
	}
	if got := indentBlock("", 2); got != "" {
		t.Errorf("indentBlock of nothing = %q", got)
	}
	if got := indentBlock("a:\n\n  b\n", 2); got != "  a:\n\n    b\n" {
		t.Errorf("indentBlock = %q", got)
	}
}

// An empty frontmatter that holds a blank line is still a frontmatter,
// and the body is what follows its closing line (SPEC §4).
func TestBodyAfterABlankFrontmatter(t *testing.T) {
	if got := Body("---\n\n---\nhello\n"); got != "hello\n" {
		t.Errorf("Body = %q, want %q", got, "hello\n")
	}
	if got := Frontmatter([]byte("---\n\n---\nhello\n")); len(got) != 0 {
		t.Errorf("Frontmatter of a blank block = %v", got)
	}
	if !strings.HasPrefix(string(StripServerKeys([]byte("---\n\n---\nx\n"))), "---\n\n---\n") {
		t.Error("stripping a blank block changed it")
	}
}
