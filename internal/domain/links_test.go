package domain

import (
	"reflect"
	"slices"
	"testing"
)

// The two forms SPEC §6 defines (design docs 0024 §3.3, 0046 §3.6), and
// the things that look like links but are not: external URLs,
// files, anchors.
func TestLinksFromBody(t *testing.T) {
	for _, tc := range []struct {
		name, id, body string
		want           []Link
	}{
		{
			name: "bundle-absolute markdown link",
			id:   "insights/seasonality",
			body: "See [revenue](/metrics/revenue.md) for the definition.",
			want: []Link{{Target: "metrics/revenue", Text: "revenue"}},
		}, {
			name: "relative link resolves against the entry's directory",
			id:   "metrics/revenue",
			body: "Compare [gross](./gross.md) and [orders](../tables/orders.md).",
			want: []Link{{Target: "metrics/gross", Text: "gross"}, {Target: "tables/orders", Text: "orders"}},
		}, {
			// The retired scheme is a URI like any other now: it addresses
			// something outside the bundle, which is exactly what it did
			// for every consumer that was not ochakai (design doc 0046
			// §3.6). A migration rewrote the bodies that used it.
			name: "the ochakai:// scheme is not a link between entries",
			id:   "insights/a",
			body: "See [revenue](ochakai://metrics/revenue), <ochakai://metrics/revenue>, and bare ochakai://tables/orders.",
		}, {
			name: "external URLs are not entry links",
			id:   "insights/a",
			body: "See [the dashboard](https://example.com/metrics/revenue) and https://example.com/x.",
		}, {
			name: "files are not entry links",
			id:   "tables/orders",
			body: "![chart](orders/chart.png) and [the csv](orders/rows.csv).",
		}, {
			name: "self-links are dropped",
			id:   "metrics/revenue",
			body: "This is [itself](/metrics/revenue.md).",
		}, {
			name: "anchors and queries are trimmed off the target",
			id:   "insights/a",
			body: "See [schema](/tables/orders.md#schema).",
			want: []Link{{Target: "tables/orders", Text: "schema"}},
		}, {
			name: "exact duplicates collapse, distinct anchor texts do not",
			id:   "insights/a",
			body: "[revenue](/metrics/revenue.md), [revenue](/metrics/revenue.md), [売上](/metrics/revenue.md)",
			want: []Link{
				{Target: "metrics/revenue", Text: "revenue"},
				{Target: "metrics/revenue", Text: "売上"},
			},
		}, {
			name: "a target climbing above the bundle root is not an entry",
			id:   "a",
			body: "[up](../../elsewhere.md)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LinksFromBody(tc.id, tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("LinksFromBody(%q) = %v, want %v", tc.body, got, tc.want)
			}
		})
	}
}

// Documented examples must not become edges — the reason the extractor
// reads prose rather than raw text (design doc 0024 §3.4).
func TestLinksFromBodySkipsCode(t *testing.T) {
	body := "Real: [revenue](/metrics/revenue.md)\n\n" +
		"```\n[fake](/metrics/fake.md)\nochakai://metrics/also-fake\n```\n\n" +
		"Inline `[nope](/metrics/nope.md)` and `ochakai://metrics/nope2` stay put.\n\n" +
		"~~~md\n[tilde-fenced](/metrics/tilde.md)\n~~~\n"
	want := []Link{{Target: "metrics/revenue", Text: "revenue"}}
	if got := LinksFromBody("insights/a", body); !reflect.DeepEqual(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}

// A "# Links" section is ordinary prose now: its links are read like any
// other, and its non-entry links are ignored like any other.
// Fenced and inline code are skipped; indented code is not. Pinned so the
// gap is a decision rather than a surprise (see proseLines).
func TestLinksFromBodyIndentedCodeIsRead(t *testing.T) {
	body := "Example:\n\n    [r](/metrics/revenue.md)\n"
	links := LinksFromBody("insights/a", body)
	if len(links) != 1 || links[0].Target != "metrics/revenue" {
		t.Errorf("links = %+v, want the indented link read as prose", links)
	}
}

func TestLinksFromBodyReadsLegacyLinksSection(t *testing.T) {
	body := "Intro.\n\n# Links\n\n- [about](/metrics/revenue.md)\n- [the dashboard](https://example.com)\n"
	want := []Link{{Target: "metrics/revenue", Text: "about"}}
	if got := LinksFromBody("insights/a", body); !reflect.DeepEqual(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}

func TestRewriteBodyLinks(t *testing.T) {
	for _, tc := range []struct {
		name, id, body, want string
	}{
		{
			name: "bundle-absolute target",
			id:   "insights/a",
			body: "See [revenue](/metrics/revenue.md).",
			want: "See [revenue](/finance/revenue.md).",
		}, {
			// Not an edge any more, so a move leaves it exactly where it
			// is — like any other URI in the prose (design doc 0046 §3.6).
			name: "the retired scheme is left alone",
			id:   "insights/a",
			body: "See ochakai://metrics/revenue and <ochakai://metrics/revenue>.",
			want: "See ochakai://metrics/revenue and <ochakai://metrics/revenue>.",
		}, {
			name: "a relative target normalizes to bundle-absolute",
			id:   "metrics/gross",
			body: "See [revenue](./revenue.md).",
			want: "See [revenue](/finance/revenue.md).",
		}, {
			name: "code is left alone",
			id:   "insights/a",
			body: "Real [r](/metrics/revenue.md), inline `[r](/metrics/revenue.md)`\n```\n[r](/metrics/revenue.md)\n```",
			want: "Real [r](/finance/revenue.md), inline `[r](/metrics/revenue.md)`\n```\n[r](/metrics/revenue.md)\n```",
		}, {
			name: "unrelated links are untouched",
			id:   "insights/a",
			body: "See [orders](/tables/orders.md) and https://example.com/metrics/revenue.",
			want: "See [orders](/tables/orders.md) and https://example.com/metrics/revenue.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := RewriteBodyLinks(tc.id, tc.body, "metrics/revenue", "finance/revenue")
			if got != tc.want {
				t.Errorf("RewriteBodyLinks =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

// Several rewrites on one line must all land.
func TestRewriteBodyLinksMultiplePerLine(t *testing.T) {
	body := "[a](/metrics/revenue.md) then [r](/metrics/revenue.md) then [c](./revenue.md)"
	want := "[a](/m/r.md) then [r](/m/r.md) then [c](/m/r.md)"
	if got := RewriteBodyLinks("metrics/x", body, "metrics/revenue", "m/r"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A move changes what a relative target means, because links are derived
// from the body against the entry's own id. Absolutizing against the old
// id is what keeps the edge pointing where the author pointed it.
func TestAbsolutizeBodyLinks(t *testing.T) {
	for _, tc := range []struct {
		name, id, body, want string
	}{
		{
			name: "relative target resolves against the old location",
			id:   "metrics/revenue",
			body: "See [gross](./gross.md) and [net](net.md).",
			want: "See [gross](/metrics/gross.md) and [net](/metrics/net.md).",
		}, {
			name: "a parent-relative target too",
			id:   "metrics/sales/revenue",
			body: "See [orders](../orders.md).",
			want: "See [orders](/metrics/orders.md).",
		}, {
			name: "an absolute target is already stable",
			id:   "metrics/revenue",
			body: "See [g](/metrics/gross.md).",
			want: "See [g](/metrics/gross.md).",
		}, {
			name: "targets outside the bundle are left alone",
			id:   "metrics/revenue",
			body: "See [site](https://example.com/x.md), [top](#summary), [up](../../x.png).",
			want: "See [site](https://example.com/x.md), [top](#summary), [up](../../x.png).",
		}, {
			// A file breaks the same way a concept does when the entry
			// changes directory, so it is made absolute the same way.
			name: "a file and an image too",
			id:   "metrics/revenue",
			body: "See [csv](../seeds/orders.csv) and ![chart](revenue/chart.png).",
			want: "See [csv](/seeds/orders.csv) and ![chart](/metrics/revenue/chart.png).",
		}, {
			name: "a fragment survives the rewrite",
			id:   "metrics/revenue",
			body: "See [gross](./gross.md#caveats).",
			want: "See [gross](/metrics/gross.md#caveats).",
		}, {
			name: "code is left alone",
			id:   "metrics/revenue",
			body: "Real [g](./gross.md), inline `[g](./gross.md)`\n```\n[g](./gross.md)\n```",
			want: "Real [g](/metrics/gross.md), inline `[g](./gross.md)`\n```\n[g](./gross.md)\n```",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := AbsolutizeBodyLinks(tc.id, tc.body)
			if got != tc.want {
				t.Errorf("AbsolutizeBodyLinks =\n%q\nwant\n%q", got, tc.want)
			}
			// The point of the exercise: the edges read the same from the
			// new location as they did from the old one.
			before := LinksFromBody(tc.id, tc.body)
			after := LinksFromBody("elsewhere/revenue", got)
			if len(before) != len(after) {
				t.Fatalf("edge count changed: %v -> %v", before, after)
			}
			for i := range before {
				if before[i].Target != after[i].Target {
					t.Errorf("edge %d moved: %q -> %q", i, before[i].Target, after[i].Target)
				}
			}
		})
	}
}

func TestLinkDisplayText(t *testing.T) {
	if got := (Link{Target: "metrics/revenue", Text: "売上"}).DisplayText(); got != "売上" {
		t.Errorf("DisplayText = %q, want the anchor text", got)
	}
	// No anchor text: the target's last segment is the name (design doc 0022).
	if got := (Link{Target: "metrics/revenue"}).DisplayText(); got != "revenue" {
		t.Errorf("DisplayText = %q, want the target's last segment", got)
	}
}

// The non-concept half of what a body points at (design doc 0046 §3.3):
// the images it shows and the files it links, resolved to bundle paths.
// A markdown target is a concept and belongs to LinksFromBody, and a
// target outside the bundle belongs to neither.
func TestFilesFromBody(t *testing.T) {
	const id = "metrics/revenue"
	body := "見た目は ![chart](revenue/chart.png)。\n" +
		"定義は [方針](/policies/revenue.md) に従う。\n" +
		"元データは [CSV](/seeds/orders.csv)、控えは [同じ](revenue/chart.png)。\n" +
		"外部は [外](https://example.com/a.png) と [印](mailto:a@example.com)。\n" +
		"上には [出ない](../../etc/passwd)。\n" +
		"`![例](code/only.png)` は例示。\n"
	got := FilesFromBody(id, body)
	// The .md target is here as well as among the links: whether it names
	// a concept or a markdown file is what sits at the path (SPEC §6.1,
	// decision 0165), which the body cannot say.
	want := []string{"metrics/revenue/chart.png", "policies/revenue.md", "seeds/orders.csv"}
	if !slices.Equal(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
	if links := LinksFromBody(id, body); len(links) != 1 || links[0].Target != "policies/revenue" {
		t.Errorf("links = %+v, want the .md target as a concept link too", links)
	}
	// The entry's own document is not a file it points at.
	if got := FilesFromBody(id, "[me](revenue.md) and [me again](/metrics/revenue.md#top)"); len(got) != 0 {
		t.Errorf("files = %q, want none for a link to the entry itself", got)
	}
}

// A move carries files, and a body that named one names where it went —
// a markdown file as well as any other, and only a file that moved.
func TestRewriteBodyFileLinks(t *testing.T) {
	moved := map[string]string{
		"metrics/revenue/chart.png": "metrics/income/chart.png",
		"metrics/revenue/README.md": "metrics/income/README.md",
	}
	for _, tc := range []struct {
		name, id, body, want string
	}{
		{
			name: "a relative image and a relative markdown file",
			id:   "metrics/revenue",
			body: "![c](revenue/chart.png) and [readme](revenue/README.md#use).",
			want: "![c](/metrics/income/chart.png) and [readme](/metrics/income/README.md#use).",
		}, {
			name: "an absolute and a percent-encoded target",
			id:   "insights/x",
			body: "[c](/metrics/revenue/chart.png) [r](/metrics/revenue/READ%4DE.md)",
			want: "[c](/metrics/income/chart.png) [r](/metrics/income/README.md)",
		}, {
			name: "a reference definition",
			id:   "insights/x",
			body: "See [readme].\n\n[readme]: /metrics/revenue/README.md \"t\"",
			want: "See [readme].\n\n[readme]: /metrics/income/README.md \"t\"",
		}, {
			name: "what did not move, and code, are left alone",
			id:   "metrics/revenue",
			body: "[c](revenue/sub.md) [g](./gross.md) `[c](revenue/chart.png)`",
			want: "[c](revenue/sub.md) [g](./gross.md) `[c](revenue/chart.png)`",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := RewriteBodyFileLinks(tc.id, tc.body, moved); got != tc.want {
				t.Errorf("RewriteBodyFileLinks =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
	if got := RewriteBodyFileLinks("a", "[c](b.png)", nil); got != "[c](b.png)" {
		t.Errorf("no moves rewrote %q", got)
	}
}

// Targets that name a directory, a file with no name, or bytes that are
// not text name no concept and no file — and a move that absolutizes the
// body must not turn one into a link (found fuzzing the move's rewrite).
func TestTargetsThatNameNothingStayThatWay(t *testing.T) {
	for _, target := range []string{
		"orders.md/", "orders.md/.", "orders.md/..", ".md", "sub/.md",
		// Files named "..md" and "...md": cutting ".md" first read them as
		// the concept a directory above.
		"..md", "...md", "sub/..md", "./..md", "/a/..md",
	} {
		body := "[x](" + target + ")"
		if got := LinksFromBody("tables/shop", body); len(got) != 0 {
			t.Errorf("%s: an edge %+v", target, got)
		}
		if got := LinksFromBody("a/b/c", body); len(got) != 0 {
			t.Errorf("%s from a/b/c: an edge %+v", target, got)
		}
		if got := RewriteBodyLinks("tables/shop", body, "tables", "kpi"); got != body {
			t.Errorf("%s: a move of tables rewrote it to %q", target, got)
		}
		k := &Knowledge{ID: "tables/shop", Resource: target}
		if got := PathFieldLinks(k); len(got) != 0 {
			t.Errorf("%s as a resource: an edge %+v", target, got)
		}
		abs := AbsolutizeBodyLinks("tables/shop", body)
		if got := LinksFromBody("elsewhere/deeper/shop", abs); len(got) != 0 {
			t.Errorf("%s: absolutized to %q, it links %+v", target, abs, got)
		}
	}
	// A percent sequence that does not decode to text is read as written,
	// as a bare "%" is, and names the same concept from wherever the body
	// moves.
	if got := DecodeTarget("%80.md"); got != "%80.md" {
		t.Errorf("a percent sequence that is not UTF-8 decoded to %q", got)
	}
	before := LinksFromBody("tables/shop", "[x](%80.md)")
	after := LinksFromBody("elsewhere/deeper/shop", AbsolutizeBodyLinks("tables/shop", "[x](%80.md)"))
	if len(before) != 1 || len(after) != 1 || before[0].Target != after[0].Target {
		t.Errorf("%%80.md: %+v before, %+v after a move", before, after)
	}
}

// An id holds no control character, the C1 range included: a move could
// not carry the relative links of a concept whose address held one.
func TestAnIDHoldsNoControlCharacter(t *testing.T) {
	for _, id := range []string{"a/\u0084b", "\u009f", "a/\u0085"} {
		if ValidID(id) {
			t.Errorf("%q is a valid id", id)
		}
	}
	if !ValidID("用語/売上") {
		t.Error("a Japanese id is no longer valid")
	}
}

// A definition whose destination is an unfinished angle bracket is text,
// and reading it must not take the write down with it (found by
// FuzzLinksFromBody: "[0]:<" indexed past the end of the line).
func TestAnUnfinishedLinkDefinitionIsNoLink(t *testing.T) {
	for _, body := range []string{"[0]:<", "[a]: <", "[a]: <b", "[a]: <>\n[a]"} {
		_ = LinksFromBody("a/b", body)
	}
	if got := LinksFromBody("a/b", "[x]: <c.md>\n\nSee [x]."); len(got) != 1 || got[0].Target != "a/c" {
		t.Errorf("a bracketed destination no longer reads: %+v", got)
	}
}
