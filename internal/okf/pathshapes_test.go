package okf

import (
	"testing"
)

// swap rewrites exactly the values it names.
func swap(m map[string]string) func(string) (string, bool) {
	return func(v string) (string, bool) {
		to, ok := m[v]
		return to, ok
	}
}

// SPEC §6.2's path fields in the shapes a producer may write them, and a
// few it may write that are not path fields at all. A path is rewritten
// only where SPEC puts one; every other byte stays where it was.
func TestRewritePathFieldsShapes(t *testing.T) {
	moves := swap(map[string]string{
		"metrics/a": "metrics/b",
		"metrics/c": "metrics/d",
		"x":         "y",
		"lead":      " x",
	})
	for _, tc := range []struct {
		name, in, want string
	}{
		{
			name: "an executor and an attester with no resource key",
			in:   "---\nexecutor:\n  receipt: [a]\nattester: {x-acme: 1}\nresource: metrics/a\n---\n",
			want: "---\nexecutor:\n  receipt: [a]\nattester: {x-acme: 1}\nresource: metrics/b\n---\n",
		},
		{
			name: "a source whose first key is not resource",
			in:   "---\nsources:\n  - title: t\n    id: i\n    resource: x\n---\n",
			want: "---\nsources:\n  - title: t\n    id: i\n    resource: y\n---\n",
		},
		{
			name: "a path key as the first frontmatter key, quoted and commented",
			in:   "---\nresource: 'metrics/a' # c\ntype: M\n---\n",
			want: "---\nresource: 'metrics/b' # c\ntype: M\n---\n",
		},
		{
			name: "two edits on one line of a flow sequence, its spacing kept",
			in:   "---\nsources: [{resource: metrics/a},   {title: t,  resource:  metrics/c}]\n---\n",
			want: "---\nsources: [{resource: metrics/b},   {title: t,  resource:  metrics/d}]\n---\n",
		},
		{
			name: "a value that needs quoting once rewritten",
			in:   "---\nresource: kept\ncomputation: lead\n---\n",
			want: "---\nresource: kept\ncomputation: \" x\"\n---\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, changed, err := RewritePathFields([]byte(tc.in), moves)
			if err != nil || !changed {
				t.Fatalf("changed=%v err=%v", changed, err)
			}
			if string(out) != tc.want {
				t.Errorf("got  %q\nwant %q", out, tc.want)
			}
		})
	}

	// Shapes SPEC does not give a path field are not rewritten.
	for _, in := range []string{
		"---\nexecutor: [resource, metrics/a]\n---\n",
		"---\nsources: {resource: metrics/a}\n---\n",
		"---\nattester: metrics/a\n---\n",
		"---\nx-acme-resource: metrics/a\n---\n",
	} {
		out, changed, err := RewritePathFields([]byte(in), moves)
		if err != nil || changed || string(out) != in {
			t.Errorf("RewritePathFields(%q) = %q, %v, %v; want it untouched", in, out, changed, err)
		}
	}
}

// A value is spelled in the quoting it was written in, and a plain one
// that plain YAML would read as something else is double-quoted.
func TestRewritePathFieldsQuotesWhatPlainYAMLWouldMisread(t *testing.T) {
	out, changed, err := RewritePathFields([]byte("---\nresource: metrics/a\n---\n"),
		swap(map[string]string{"metrics/a": "a: b"}))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if want := "---\nresource: \"a: b\"\n---\n"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

// A double-quoted value folded over two lines is not a token on one
// line; its key's block is rendered again, and reads back as the path.
func TestRewritePathFieldsRendersAMultiLineQuotedValue(t *testing.T) {
	in := "---\ntype: M\nresource: \"metrics/\\\n  a\"\ntitle: t\n---\n"
	out, changed, err := RewritePathFields([]byte(in), swap(map[string]string{"metrics/a": "metrics/b"}))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if want := "---\ntype: M\nresource: metrics/b\ntitle: t\n---\n"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

// A swap whose result would read back as some other value is not taken:
// the key's block is rendered instead, so the document says what the
// move meant. A line break in a plain token is such a value — swapped in
// place it folds into a space.
func TestRewritePathFieldsRefusesASwapThatReadsBackDifferently(t *testing.T) {
	to := "metrics/x\nmetrics/y"
	out, changed, err := RewritePathFields([]byte("---\ntype: M\nresource: metrics/a\n---\n"),
		swap(map[string]string{"metrics/a": to}))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	d, _, err := Parse(out)
	if err != nil {
		t.Fatalf("the result does not parse: %v\n%s", err, out)
	}
	if d.Resource != to {
		t.Errorf("resource reads back as %q, want %q:\n%s", d.Resource, to, out)
	}
}
