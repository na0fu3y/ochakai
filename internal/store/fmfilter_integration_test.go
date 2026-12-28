package store

import (
	"context"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A filter value means what the same text means in a frontmatter
// (docs/spec/okf.md, frontmatter の検索): the document's YAML reads `True`, `+5`,
// `0x1F` and `.5` as a boolean and numbers, so the index holds those, and
// a filter spelling them — or spelling the value another way YAML reads
// the same — finds the document. One that YAML reads as text finds only
// the text.
func TestFrontmatterFilterReadsValuesAsTheDocumentDoesIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, testdb.URL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	run := testdb.Unique(t, "stit-fmtyped-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "t"}
	put := func(id, doc string) {
		t.Helper()
		d, _, err := okf.Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		k := d.Knowledge
		k.ID, k.Doc, k.CreatedBy = id, doc, actor
		k.Status = k.Lifecycle()
		if err := s.Create(ctx, &k, false); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	// Valid YAML a JSON index cannot hold as a number: the document is
	// stored as written, and its value is indexed as the text it is.
	const infDoc = "---\ntype: Metric\nx: .inf\ny: -.Inf\nz: .NaN\n---\n"
	inf := run + "/inf"
	put(inf, infDoc)
	if k, err := s.Get(ctx, inf); err != nil {
		t.Fatal(err)
	} else if k.Doc != infDoc {
		t.Errorf("the document was not stored as written: %q", k.Doc)
	}
	if got, err := s.ListByAddress(ctx, Filter{Prefixes: []string{run}, Frontmatter: map[string]string{"y": "-.Inf"}}, nil, 10); err != nil {
		t.Fatal(err)
	} else if len(got) != 1 || got[0].ID != inf {
		t.Errorf("fm.y=-.Inf found %d concept(s), want %s", len(got), inf)
	}
	typed, quoted := run+"/typed", run+"/quoted"
	put(typed, "---\ntype: Metric\nflag: True\nn: +5\nmask: 0x1F\nratio: .5\n---\n")
	put(quoted, "---\ntype: Metric\nflag: \"True\"\nn: \"+5\"\nmask: \"0x1F\"\nratio: \".5\"\n---\n")

	for _, c := range []struct {
		key, value string
		want       []string
	}{
		{"flag", "True", []string{quoted, typed}},
		{"flag", "true", []string{typed}},
		{"n", "+5", []string{quoted, typed}},
		{"n", "5", []string{typed}},
		{"mask", "0x1F", []string{quoted, typed}},
		{"mask", "31", []string{typed}},
		{"ratio", ".5", []string{quoted, typed}},
		{"ratio", "0.5", []string{typed}},
		{"flag", "yes", nil},
	} {
		f := Filter{Prefixes: []string{run}, Frontmatter: map[string]string{c.key: c.value}}
		got, err := s.ListByAddress(ctx, f, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, k := range got {
			ids = append(ids, k.ID)
		}
		if len(ids) != len(c.want) || (len(ids) > 0 && (ids[0] != c.want[0] || ids[len(ids)-1] != c.want[len(c.want)-1])) {
			t.Errorf("fm.%s=%s found %v, want %v", c.key, c.value, ids, c.want)
		}
	}
}
