package domain

import (
	"reflect"
	"testing"
)

// A body is CommonMark (OKF SPEC §4.2), and a link is CommonMark's
// `[text](target)` or reference-style link (SPEC §6.1). Each case below
// is settled by the CommonMark spec (0.31.2): §6.3 for links and their
// destinations, §4.7 for link reference definitions, §4.5 for fenced
// code. Links and files are read from the same walk, so each case states
// both.
func TestBodyLinksFollowCommonMark(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		links      []Link
		files      []string
	}{
		// Unterminated at the end of the input: text, and no index past it.
		{name: "destination without a closing paren", body: "[a](b.md"},
		{name: "nothing after the paren", body: "[a]("},
		{name: "only blanks after the paren", body: "[a](   "},
		{name: "a title left open", body: `[a](b.md "t`},
		{name: "a single-quoted title left open", body: `[a](b.md 't`},
		{name: "a parenthesised title left open", body: `[a](b.md (t`},
		{name: "a title and no closing paren", body: `[a](b.md "t"`},
		{name: "an angle destination left open", body: "[a](<b.md"},
		{name: "an angle destination and no closing paren", body: "[a](<b.md>"},
		{name: "a bracket left open", body: "x [a"},
		{name: "a reference label left open", body: "[a][r\n\n[r]: b.md"},
		{name: "a trailing backslash", body: `[a](b.md\`},

		// §6.3: a title must be quoted or parenthesised, and a bare
		// destination's parentheses must balance.
		{name: "an unquoted word after the destination", body: "[a](b.md c)"},
		{name: "an unbalanced paren in the destination", body: `[a](b(c.md "t")`},
		{
			name:  "balanced parens in the destination",
			body:  "[a](b(c).md)",
			links: []Link{{Target: "m/b(c)", Text: "a"}},
			files: []string{"m/b(c).md"},
		},
		// An image is an embed, not a link (SPEC §3.2 rule 3, §6.1).
		{name: "an image of a .md path", body: "![a](b.md)", files: []string{"m/b.md"}},
		// A bracket in a bare destination is a character of it, and the
		// link's text ends at the first unescaped "]".
		{name: "a bracket inside a destination", body: "[a](x[)](y.md)", files: []string{"m/x["}},
		{
			name:  "the inner of two openers is the link",
			body:  "[a [b](c]d.md)",
			links: []Link{{Target: "m/c]d", Text: "b"}},
			files: []string{"m/c]d.md"},
		},
		{
			name:  "a collapsed reference, then text in parens",
			body:  "[foo][](bar.md)\n\n[foo]: x2.md",
			links: []Link{{Target: "m/x2", Text: "foo"}},
			files: []string{"m/x2.md"},
		},

		// §4.7: a definition's destination is CommonMark's — a bare one
		// does not start with "<" and balances its parentheses.
		{name: "a definition whose angle bracket never closes", body: "[r]\n\n[r]: <a.md"},
		{name: "a definition with an unbalanced paren", body: "[r]\n\n[r]: a(.md"},
		{name: "a definition with a stray closing paren", body: "[r]\n\n[r]: a).md"},
		{
			name:  "a definition with balanced parens",
			body:  "[r]\n\n[r]: a(b).md",
			links: []Link{{Target: "m/a(b)", Text: "r"}},
			files: []string{"m/a(b).md"},
		},
		{
			name:  "a definition with an escaped paren",
			body:  "[r]\n\n[r]: a\\(.md",
			links: []Link{{Target: "m/a(", Text: "r"}},
			files: []string{"m/a(.md"},
		},
		{
			name:  "a definition with an escaped angle bracket inside the brackets",
			body:  "[r]\n\n[r]: <a\\>b.md>",
			links: []Link{{Target: "m/a>b", Text: "r"}},
			files: []string{"m/a>b.md"},
		},
		{name: "a definition of nothing", body: "[r]\n\n[r]: <>"},
		{name: "a definition whose bare destination ends in >", body: "[r]\n\n[r]: a.md>", files: []string{"m/a.md>"}},
		{name: "a control character in a target", body: "[a](x%01.png)"},

		// §4.5: a fence closes only on the same character, at least as
		// long as it opened, with nothing after it.
		{name: "a shorter fence inside a longer one", body: "````md\n```\n[x](a.md)\n```\n````"},
		{name: "a fence with an info string does not close", body: "```sql\n```js\n[x](a.md)\n```"},
		{name: "a backtick fence inside a tilde block", body: "~~~\n```\n[x](a.md)\n```\n~~~"},
		{name: "a block left open runs to the end", body: "```\n[x](a.md)"},
		{
			name:  "a longer fence closes, as does one with trailing blanks",
			body:  "```\n[x](a.md)\n`````\n[y](b.md)\n~~~\n[z](c.md)\n~~~  \n[w](d.md)",
			links: []Link{{Target: "m/b", Text: "y"}, {Target: "m/d", Text: "w"}},
			files: []string{"m/b.md", "m/d.md"},
		},
		{
			name:  "a backtick in a backtick fence's info string opens nothing",
			body:  "```x```\n[y](b.md)",
			links: []Link{{Target: "m/b", Text: "y"}},
			files: []string{"m/b.md"},
		},
		{
			name:  "a tilde fence's info string may hold a backtick",
			body:  "~~~ a`b\n[x](a.md)\n~~~\n[y](b.md)",
			links: []Link{{Target: "m/b", Text: "y"}},
			files: []string{"m/b.md"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LinksFromBody("m/x", tc.body); !reflect.DeepEqual(got, tc.links) {
				t.Errorf("LinksFromBody(%q) = %v, want %v", tc.body, got, tc.links)
			}
			if got := FilesFromBody("m/x", tc.body); !reflect.DeepEqual(got, tc.files) {
				t.Errorf("FilesFromBody(%q) = %q, want %q", tc.body, got, tc.files)
			}
		})
	}
}

// A rewrite reads the body the way the link walk does: what is code, or
// not a link, is left exactly as written.
func TestRewritesLeaveWhatIsNotALinkAlone(t *testing.T) {
	for _, body := range []string{
		"[a](b.md", "[a](", "[a](   ", `[a](b.md "t`, "[a](<b.md", "x [a",
		"[a](b.md c)", "````md\n```\n[x](a.md)\n```\n````",
		"```sql\n```js\n[x](a.md)\n```", "[r]: <a.md", "[r]: a(.md",
	} {
		if got := RewriteBodyLinks("m/x", body, "m/a", "n/a"); got != body {
			t.Errorf("RewriteBodyLinks(%q) = %q, want it unchanged", body, got)
		}
		if got := AbsolutizeBodyLinks("m/x", body); got != body {
			t.Errorf("AbsolutizeBodyLinks(%q) = %q, want it unchanged", body, got)
		}
	}
	// What follows a block a fence closed is prose again.
	body := "````\n```\n[x](./a.md)\n````\n[y](./a.md)"
	want := "````\n```\n[x](./a.md)\n````\n[y](/m/a.md)"
	if got := AbsolutizeBodyLinks("m/x", body); got != want {
		t.Errorf("AbsolutizeBodyLinks =\n%q\nwant\n%q", got, want)
	}
}

func TestAbsolutizeBodyLinksBadgeAndAbsolute(t *testing.T) {
	for in, want := range map[string]string{
		// A link around an image: both destinations, at their own offsets.
		"[![b](./img.png)](./a.md)": "[![b](/m/img.png)](/m/a.md)",
		// An absolute target is already what a move cannot reinterpret,
		// and its spelling is the author's.
		"[a](/x%2Dy.md)": "[a](/x%2Dy.md)",
		"[a](#sec)":      "[a](#sec)",
		"[a](?q=1)":      "[a](?q=1)",
	} {
		if got := AbsolutizeBodyLinks("m/x", in); got != want {
			t.Errorf("AbsolutizeBodyLinks(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMovePathValueLeavesWhatNoMoveCarries(t *testing.T) {
	moves := PrefixMoves("m", "n")
	for _, tc := range []struct {
		id, value  string
		absolutize bool
	}{
		{"m/x", "https://e.test/a", false},
		{"m/x", "https://e.test/a", true},
		{"m/x", "#sec", false},
		{"m/x", "#sec", true},
		// "./" from the root names the root, a directory nothing moves.
		{"x", "./", true},
		{"x", ".", true},
	} {
		if got, changed := MovePathValue(tc.id, tc.value, moves, tc.absolutize); changed || got != tc.value {
			t.Errorf("MovePathValue(%q, %q, absolutize=%v) = %q, %v; want it unchanged",
				tc.id, tc.value, tc.absolutize, got, changed)
		}
	}
}

// DecodeTarget removes CommonMark's backslash escapes and then
// percent-decodes (SPEC §6) — from the first byte on.
func TestDecodeTargetFromTheFirstByte(t *testing.T) {
	for in, want := range map[string]string{
		`\_x`:    "_x",
		"%41.md": "A.md",
		`\%41`:   "A",   // the escape goes first, and what it leaves decodes
		`a\b`:    `a\b`, // only punctuation can be escaped
		`a\!b`:   "a!b", // and "!" is punctuation
		`a\`:     `a\`,  // a backslash at the end escapes nothing
		"":       "",
	} {
		if got := DecodeTarget(in); got != want {
			t.Errorf("DecodeTarget(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"z": "z", "Z": "Z", "a~": "a~", "{": "%7B"} {
		if got := EncodeTarget(in); got != want {
			t.Errorf("EncodeTarget(%q) = %q, want %q", in, got, want)
		}
	}
}
