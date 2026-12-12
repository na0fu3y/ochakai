package domain

import (
	"reflect"
	"testing"
)

// SPEC §6.1: reference-style links are links, and an inline link may
// spell its destination in angle brackets or carry a title.
func TestLinksFromBodyLinkForms(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []Link
	}{
		{
			name: "full reference",
			body: "See [revenue][r].\n\n[r]: /metrics/revenue.md",
			want: []Link{{Target: "metrics/revenue", Text: "revenue"}},
		}, {
			name: "collapsed and shortcut references, labels matched without case",
			body: "[Revenue][] and [ORDERS].\n\n[revenue]: /metrics/revenue.md \"the metric\"\n[orders]: <../tables/orders.md>\n",
			want: []Link{{Target: "metrics/revenue", Text: "Revenue"}, {Target: "tables/orders", Text: "ORDERS"}},
		}, {
			name: "a bracket with no definition is not a link, nor is a footnote",
			body: "A [todo] item and a note[^1].\n\n[^1]: /metrics/revenue.md\n",
		}, {
			name: "an unused definition makes no link",
			body: "Nothing here.\n\n[r]: /metrics/revenue.md\n",
		}, {
			name: "angle-bracket destination with a space",
			body: "See [mine](<my concept.md>).",
			want: []Link{{Target: "metrics/my concept", Text: "mine"}},
		}, {
			name: "titles in all three quotings",
			body: `[a](a.md "t") [b](b.md 't') [c](c.md (t))`,
			want: []Link{{Target: "metrics/a", Text: "a"}, {Target: "metrics/b", Text: "b"}, {Target: "metrics/c", Text: "c"}},
		}, {
			name: "a link around an image (a badge) is a link",
			body: "[![badge](badge.png)](/metrics/revenue.md)",
			want: []Link{{Target: "metrics/revenue", Text: "![badge](badge.png)"}},
		}, {
			name: "percent-encoded target is decoded (SPEC §6)",
			body: "[x](my%20concept.md) [y](/a/%E5%A3%B2%E4%B8%8A.md) [z](/a/100%25.md) [h](/a/%23tag.md)",
			want: []Link{
				{Target: "metrics/my concept", Text: "x"}, {Target: "a/売上", Text: "y"},
				{Target: "a/100%", Text: "z"}, {Target: "a/#tag", Text: "h"},
			},
		}, {
			name: "a bare percent that does not decode is read as written",
			body: "[x](/a/50%off.md)",
			want: []Link{{Target: "a/50%off", Text: "x"}},
		}, {
			name: "a decoded control character is not a target",
			body: "[x](/a/%0Ab.md)",
		}, {
			name: "references in code are not read",
			body: "`[r]` and\n```\n[r][]\n```\n\n[r]: /metrics/revenue.md",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LinksFromBody("metrics/self", tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("LinksFromBody(%q) = %v, want %v", tc.body, got, tc.want)
			}
		})
	}
}

func TestFilesFromBodyReferencesAndEncoding(t *testing.T) {
	body := "![chart][c] and [the data](<rows 2026.csv> \"rows\").\n\n[c]: chart%20v2.png\n"
	got := FilesFromBody("metrics/revenue", body)
	want := []string{"metrics/chart v2.png", "metrics/rows 2026.csv"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
}

// A move rewrites the target wherever it is spelled — an inline link or a
// reference definition — encoded the way a target must be, and keeps the
// rest of the author's spelling: the title, the angle brackets, the label.
func TestRewriteBodyLinksForms(t *testing.T) {
	body := "[a][r] [b](<./revenue.md> \"t\") [c](/metrics/revenue.md#x 'u') `[d](/metrics/revenue.md)`\n\n" +
		"[r]: /metrics/revenue.md \"title\"\n[o]: /tables/orders.md\n"
	want := "[a][r] [b](</new%20place/revenue%20%28v2%29.md> \"t\") [c](/new%20place/revenue%20%28v2%29.md#x 'u') `[d](/metrics/revenue.md)`\n\n" +
		"[r]: /new%20place/revenue%20%28v2%29.md \"title\"\n[o]: /tables/orders.md\n"
	got := RewriteBodyLinks("metrics/x", body, "metrics/revenue", "new place/revenue (v2)")
	if got != want {
		t.Errorf("RewriteBodyLinks =\n%q\nwant\n%q", got, want)
	}
	// What the rewrite wrote reads back as the new id.
	for _, l := range LinksFromBody("metrics/x", got) {
		if l.Target != "new place/revenue (v2)" && l.Target != "tables/orders" {
			t.Errorf("rewritten link reads as %q", l.Target)
		}
	}
	// An encoded target is matched decoded.
	if got := RewriteBodyLinks("a/x", "[m](my%20concept.md)", "a/my concept", "b/c"); got != "[m](/b/c.md)" {
		t.Errorf("encoded target not rewritten: %q", got)
	}
}

func TestAbsolutizeBodyLinksEncodes(t *testing.T) {
	body := "[m](<my concept.md>)\n\n[r]: ./other%23one.md\n"
	want := "[m](</metrics/my%20concept.md>)\n\n[r]: /metrics/other%23one.md\n"
	if got := AbsolutizeBodyLinks("metrics/x", body); got != want {
		t.Errorf("AbsolutizeBodyLinks =\n%q\nwant\n%q", got, want)
	}
}

func TestEncodeTarget(t *testing.T) {
	for in, want := range map[string]string{
		"metrics/revenue.md":     "metrics/revenue.md",
		"my concept.md":          "my%20concept.md",
		"a/b (old)#1?%.md":       "a/b%20%28old%29%231%3F%25.md",
		"指標/売上.md":               "指標/売上.md",
		"a　b.md":                 "a%E3%80%80b.md",
		"x/[draft]<v>\"q\"`.md":  "x/%5Bdraft%5D%3Cv%3E%22q%22%60.md",
		"keep-._~!$&'*+,;=:@.md": "keep-._~!$&'*+,;=:@.md",
	} {
		got := EncodeTarget(in)
		if got != want {
			t.Errorf("EncodeTarget(%q) = %q, want %q", in, got, want)
		}
		if back := DecodeTarget(got); back != in {
			t.Errorf("DecodeTarget(EncodeTarget(%q)) = %q", in, back)
		}
	}
}

func TestEscapeLinkText(t *testing.T) {
	if got := EscapeLinkText("Revenue [old]\nversion \\ x"); got != `Revenue \[old\] version \\ x` {
		t.Errorf("EscapeLinkText = %q", got)
	}
}

// SPEC §6.4: a path field that resolves to a concept is an edge.
func TestPathFieldLinks(t *testing.T) {
	k := &Knowledge{
		ID:          "metrics/revenue",
		Body:        "See [orders](/tables/orders.md).",
		Resource:    "/tables/orders.md",
		Computation: "../computations/revenue%20ytd.md#sql",
		Sources: []Source{
			{Resource: "./definitions.md"},
			{Resource: "all queries in project x.md"}, // a scope descriptor
			{Resource: "https://example.com/wiki.md"},
			{Resource: "/references/notes.pdf"},
		},
		Executor: &Executor{Resource: "/references/run.md"},
		Attester: &Attester{Resource: "/references/attesters/eq.py"},
		Attrs:    Extra{SupersededByKey: "/metrics/revenue-v2.md"},
	}
	want := []Link{
		{Target: "tables/orders", Text: "resource"},
		{Target: "metrics/definitions", Text: "sources[].resource"},
		{Target: "computations/revenue ytd", Text: "computation"},
		{Target: "references/run", Text: "executor.resource"},
		{Target: "metrics/revenue-v2", Text: SupersededByKey},
	}
	if got := PathFieldLinks(k); !reflect.DeepEqual(got, want) {
		t.Errorf("PathFieldLinks = %v\nwant %v", got, want)
	}
	all := DeriveLinks(k)
	if len(all) != 1+len(want) || all[0] != (Link{Target: "tables/orders", Text: "orders"}) {
		t.Errorf("DeriveLinks = %v, want the body link first and then the path fields", all)
	}
	// A path field naming the concept itself is no edge.
	if got := PathFieldLinks(&Knowledge{ID: "a/b", Resource: "./b.md"}); got != nil {
		t.Errorf("self edge: %v", got)
	}
}

func TestMovePathValueEncoding(t *testing.T) {
	moves := ConceptMoves("metrics/my concept", "new place/revenue",
		map[string]string{"metrics/my concept/eq#1.py": "new place/revenue/eq#1.py"})
	if got, ok := MovePathValue("metrics/x", "my%20concept.md", moves, false); !ok || got != "/new%20place/revenue.md" {
		t.Errorf("encoded value: %q, %v", got, ok)
	}
	if got, ok := MovePathValue("metrics/x", "/metrics/my%20concept/eq%231.py", moves, false); !ok || got != "/new%20place/revenue/eq%231.py" {
		t.Errorf("namespace value: %q, %v", got, ok)
	}
	// Decoded to match: a relative value spelling the file encoded is
	// the file that moved.
	if got, ok := MovePathValue("metrics/my concept/child", "eq%231.py", moves, false); !ok || got != "/new%20place/revenue/eq%231.py" {
		t.Errorf("relative encoded file: %q, %v", got, ok)
	}
	// A concept under the namespace stays, however it is spelled.
	if got, ok := MovePathValue("metrics/x", "/metrics/my%20concept/child.md", moves, false); ok {
		t.Errorf("a concept under the namespace moved: %q", got)
	}
}
