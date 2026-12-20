package okf

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// SPEC §5.1 gives usage_window as { from, to }; a window that names one
// end is kept with that end, and one that names neither is no window
// (SPEC §11.2: an empty value is an absent key).
func TestUsageWindowWithOneEnd(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want *domain.UsageWindow
	}{
		{`{from: "2026-06-01"}`, &domain.UsageWindow{From: "2026-06-01"}},
		{`{to: "2026-06-30"}`, &domain.UsageWindow{To: "2026-06-30"}},
		{`{from: "", to: ""}`, nil},
	} {
		d, _, err := Parse([]byte("---\ntype: Metric\nusage_window: " + tc.in + "\n---\n"))
		if err != nil {
			t.Fatalf("Parse(%s): %v", tc.in, err)
		}
		if !reflect.DeepEqual(d.UsageWindow, tc.want) {
			t.Errorf("usage_window %s = %+v, want %+v", tc.in, d.UsageWindow, tc.want)
		}
	}
}

// A receipt field that is only blanks names no field (SPEC §11.2).
func TestABlankReceiptFieldIsNone(t *testing.T) {
	d, _, err := Parse([]byte("---\ntype: Attested Computation\nexecutor:\n  resource: run.md\n  receipt: [\"  \", \" job_id \"]\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Executor == nil || !reflect.DeepEqual(d.Executor.Receipt, []string{"job_id"}) {
		t.Errorf("executor = %+v, want receipt [job_id]", d.Executor)
	}
}

// SPEC §3.2 rule 1: a concept is a .md whose frontmatter has a non-empty
// type; rule 2: one without is not.
func TestCarriesType(t *testing.T) {
	for doc, want := range map[string]bool{
		"---\ntype: Metric\n---\n":    true,
		"---\ntitle: x\n---\n":        false,
		"---\ntype: \"  \"\n---\n":    false,
		"# README\n":                  false,
		"---\ntype: [a, b]\n---\nx\n": false,
	} {
		if got := CarriesType([]byte(doc)); got != want {
			t.Errorf("CarriesType(%q) = %v, want %v", doc, got, want)
		}
	}
}

func TestIsObservationOfNoConcept(t *testing.T) {
	claim := map[string]any{"generated": map[string]any{"by": "human:a"}}
	if IsObservation(claim, nil) {
		t.Error("a claim compared with no concept is an observation")
	}
}

// SPEC §5.2 makes generated.by REQUIRED in generated, and §7 has no form
// for an actor that is nobody: a concept composed without one gets no
// `by` and no created-by key, never a bare ":".
func TestAZeroActorWritesNoActor(t *testing.T) {
	k := &domain.Knowledge{ID: "metrics/a", Type: domain.TypeMetrics,
		ContentChangedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}
	out, err := Document(k)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(out)
	if strings.Contains(doc, "by:") || strings.Contains(doc, CreatedByKey) || strings.Contains(doc, `":"`) {
		t.Errorf("a zero actor reached the document:\n%s", doc)
	}
	if !strings.Contains(doc, "at: \"2026-06-01T00:00:00Z\"") {
		t.Errorf("generated.at is missing:\n%s", doc)
	}
}

// docs/spec/files.md: a file of at most 5 MiB, not an empty one.
func TestLoadableAtTheSizeLimit(t *testing.T) {
	if err := loadable("a/b.csv", make([]byte, domain.MaxFileSize)); err != nil {
		t.Errorf("a file of exactly MaxFileSize: %v", err)
	}
	if err := loadable("a/b.csv", make([]byte, domain.MaxFileSize+1)); err == nil {
		t.Error("a file one byte over MaxFileSize was loadable")
	}
	if err := loadable("a/b.csv", nil); err == nil {
		t.Error("an empty file was loadable")
	}
}

// A file the body of A refers to is A's, even sitting in B's namespace:
// reference wins over location (docs/spec/okf.md). A `.md` in a
// namespace is not attributed by location — what it is is decided on
// read. An empty file is no file. The result is ordered by concept, then
// by name.
func TestResolveFilesAttribution(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n")
	a := &domain.Knowledge{ID: "m/a", Body: "![c](b/chart.png) and [e](empty.csv)"}
	b := &domain.Knowledge{ID: "m/b"}
	files := map[string][]byte{
		"m/b/chart.png": png,
		"m/b/z.png":     png,
		"m/b/a.png":     png,
		"m/a/zz.png":    png,
		"m/b/notes.md":  []byte("# notes\n"),
		"m/empty.csv":   nil,
	}
	atts, used := resolveFiles(files, []*domain.Knowledge{b, a})
	var got []string
	for _, f := range atts {
		got = append(got, f.ID+" "+f.Path)
	}
	want := []string{"m/a m/b/chart.png", "m/a m/a/zz.png", "m/b m/b/a.png", "m/b m/b/z.png"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("attributed = %q, want %q", got, want)
	}
	if used["m/b/notes.md"] || used["m/empty.csv"] {
		t.Errorf("used = %v", used)
	}
}
