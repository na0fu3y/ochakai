package okf

import (
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
)

func movedTo(id string) func(string) (string, bool) {
	// The files the move found in the concept's namespace.
	files := map[string]string{}
	for _, f := range []string{"table.md", "it's.md", "run.py"} {
		files["computations/revenue/"+f] = "finance/revenue/" + f
	}
	moves := domain.ConceptMoves("computations/revenue", "finance/revenue", files)
	return func(v string) (string, bool) { return domain.MovePathValue(id, v, moves, false) }
}

// A path is swapped as a token: every other byte of the document — the
// indentation, the comments, the quoting of the values beside it, the
// body — is what the writer left.
func TestRewritePathFieldsSwapsOnlyTheToken(t *testing.T) {
	doc := `---
type: Attested Computation
# the contract
title: Revenue
resource: /computations/revenue/table.md
sources:
  - id: policy
    resource: ../computations/revenue.md   # the definition
    last_modified: 2026-07-24
  - resource: all queries in BigQuery project acme
  - resource: "/computations/revenue.md"
  - resource: '../computations/revenue/it''s.md'
runtime: bigquery
executor: {resource: /computations/revenue/run.py, receipt: [rows]}
attester:
  resource: https://example.com/attester.py
x-owner: finance
---

See [the check](/computations/revenue/run.py).
`
	want := strings.NewReplacer(
		"resource: /computations/revenue/table.md", "resource: /finance/revenue/table.md",
		"resource: ../computations/revenue.md   # the definition", "resource: /finance/revenue.md   # the definition",
		`resource: "/computations/revenue.md"`, `resource: "/finance/revenue.md"`,
		`resource: '../computations/revenue/it''s.md'`, `resource: '/finance/revenue/it''s.md'`,
		"executor: {resource: /computations/revenue/run.py,", "executor: {resource: /finance/revenue/run.py,",
	).Replace(doc)
	out, changed, err := RewritePathFields([]byte(doc), movedTo("metrics/revenue"))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	d, _, err := Parse(out)
	if err != nil {
		t.Fatalf("the rewritten document does not parse: %v", err)
	}
	if d.Executor == nil || d.Executor.Resource != "/finance/revenue/run.py" {
		t.Errorf("executor = %+v", d.Executor)
	}
	if again, changed, _ := RewritePathFields(out, movedTo("metrics/revenue")); changed || string(again) != string(out) {
		t.Error("a second pass changed a document with nothing left to move")
	}
}

// Two paths on one line are both swapped where they stand: the first
// swap moves the second's offset, and a swap that lost its place would
// leave the line to be rendered, which is not what the writer wrote.
func TestRewritePathFieldsSwapsTwoOnOneLine(t *testing.T) {
	doc := "---\ntype: Metric\nsources: [{resource: /computations/revenue.md}, {resource: /computations/revenue/run.py}]  # c\n---\n"
	want := strings.ReplaceAll(doc, "/computations/", "/finance/")
	out, changed, err := RewritePathFields([]byte(doc), movedTo("metrics/revenue"))
	if err != nil || !changed || string(out) != want {
		t.Errorf("changed=%v err=%v got:\n%s\nwant:\n%s", changed, err, out, want)
	}
}

// A value the token swap cannot find on one line — a block scalar — is
// still rewritten, by rendering its key's block again.
func TestRewritePathFieldsRendersWhatItCannotSwap(t *testing.T) {
	doc := "---\ntype: Metric\ncomputation: >-\n  /computations/revenue.md\ntitle: Revenue\n---\n\nbody\n"
	out, changed, err := RewritePathFields([]byte(doc), movedTo("metrics/revenue"))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	d, _, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if d.Computation != "/finance/revenue.md" {
		t.Errorf("computation = %q\n%s", d.Computation, out)
	}
	if !strings.Contains(string(out), "title: Revenue\n") || !strings.HasSuffix(string(out), "\n---\n\nbody\n") {
		t.Errorf("more than the computation block moved:\n%s", out)
	}
}

// A tag or an anchor is part of how the writer spelled the value: the
// parser places the scalar where its properties start, and the swap
// steps over them to the token, rather than giving up and rendering the
// block without them.
func TestRewritePathFieldsKeepsTagsAndAnchors(t *testing.T) {
	rewrite := func(v string) (string, bool) { return "metrics/b", v == "metrics/a" }
	for _, c := range []struct{ in, want string }{
		{"resource: !!str metrics/a\n", "resource: !!str metrics/b\n"},
		{"resource: !path metrics/a\n", "resource: !path metrics/b\n"},
		{`resource: !!str "metrics/a"` + "\n", `resource: !!str "metrics/b"` + "\n"},
		{"resource: &r 'metrics/a'\n", "resource: &r 'metrics/b'\n"},
		{"resource: ! metrics/a\n", "resource: ! metrics/b\n"},
		{"sources:\n  - resource: &r metrics/a\n    title: t\n", "sources:\n  - resource: &r metrics/b\n    title: t\n"},
		{"sources:\n  - resource: !!str &r metrics/a  # c\n", "sources:\n  - resource: !!str &r metrics/b  # c\n"},
	} {
		doc := "---\ntype: Metric\n" + c.in + "---\nbody\n"
		out, changed, err := RewritePathFields([]byte(doc), rewrite)
		if err != nil || !changed {
			t.Fatalf("%q: changed=%v err=%v", c.in, changed, err)
		}
		if want := "---\ntype: Metric\n" + c.want + "---\nbody\n"; string(out) != want {
			t.Errorf("got:\n%s\nwant:\n%s", out, want)
		}
	}
	// A block scalar is still rendered, and keeps the tag it was given.
	doc := "---\ntype: Metric\nresource: !path |-\n  metrics/a\n---\nbody\n"
	out, changed, err := RewritePathFields([]byte(doc), rewrite)
	if err != nil || !changed {
		t.Fatalf("block scalar: changed=%v err=%v", changed, err)
	}
	if want := "---\ntype: Metric\nresource: !path metrics/b\n---\nbody\n"; string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

// superseded_by is a path field (OKF SPEC §5.4, §6.2): a move of the
// concept it names repairs it the way it repairs a resource, so the
// pointer from a deprecated concept to its replacement survives the
// replacement being moved.
func TestRewritePathFieldsFollowsSupersededBy(t *testing.T) {
	doc := "---\ntype: Metric\nstatus: deprecated\nsuperseded_by: ../computations/revenue.md\n---\n\nRetired.\n"
	out, changed, err := RewritePathFields([]byte(doc), movedTo("metrics/revenue-legacy"))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	want := strings.Replace(doc, "superseded_by: ../computations/revenue.md", "superseded_by: /finance/revenue.md", 1)
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}
