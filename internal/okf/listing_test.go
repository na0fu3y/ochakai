package okf

import (
	"strings"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// log.md (SPEC §9): entries grouped under ISO 8601 date headings, newest
// date first, no frontmatter. The whole document is pinned, so a heading
// repeated or dropped, a reason lost, or a default title gone shows.
func TestLogDocumentWhole(t *testing.T) {
	by := domain.Actor{Kind: domain.ActorHuman, Name: "sato"}
	day1 := time.Date(2026, 5, 15, 9, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 5, 22, 23, 30, 0, 0, time.FixedZone("JST", 9*3600)) // 14:30Z, still the 22nd
	lines := []LogLine{
		{At: day1, Change: "create", Path: "metrics/a.md", Title: "A", By: by},
		{At: day2, Change: "update", Path: "metrics/a.md", Title: "A", By: by},
		{At: day2.Add(-time.Hour), Change: "reject", Path: "metrics/b.md", By: by, Note: "not\n  a metric"},
	}
	want := "# Update Log\n" +
		"\n## 2026-05-22\n\n" +
		"* **Update**: [A](a.md) — human:sato\n" +
		"* **Reject**: [metrics/b.md](b.md) — human:sato: not a metric\n" +
		"\n## 2026-05-15\n\n" +
		"* **Create**: [A](a.md) — human:sato\n"
	if got := string(LogDocument("", "metrics", lines)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := string(LogDocument("Metrics log", "metrics", nil)); got != "# Metrics log\n" {
		t.Errorf("a titled empty log = %q", got)
	}
}

func TestRelativeTo(t *testing.T) {
	for _, tc := range []struct{ dir, target, want string }{
		{"metrics", "metrics/a/b.md", "a/b.md"},
		{"metrics", "metrics.md", "../metrics.md"},
		{"", "metrics/a.md", "metrics/a.md"},
		{"a/b", "a/c/d.md", "../c/d.md"},
		{"a/b", "a/b", "../b"}, // a file named as the directory it sits beside
	} {
		if got := relativeTo(tc.dir, tc.target); got != tc.want {
			t.Errorf("relativeTo(%q, %q) = %q, want %q", tc.dir, tc.target, got, tc.want)
		}
	}
}

// The root index.md is the bundle's (SPEC §8.1); a subtree archive's root
// says which subtree it is; every deeper index.md is the plain listing.
func TestIndexHeadings(t *testing.T) {
	sections := []IndexSection{{Lines: []IndexLine{{Text: "a", Target: "a.md"}}}}
	if got := string(IndexDocument("", "", sections)); !strings.HasPrefix(got, "---\nokf_version: \"0.3\"\n---\n\n# ochakai knowledge bundle\n\n") {
		t.Errorf("root index:\n%s", got)
	}
	if got := string(IndexDocument("metrics", "", sections)); got != "# metrics\n\n* [a](a.md)\n" {
		t.Errorf("directory index:\n%q", got)
	}
	if got := string(SubtreeIndexDocument("metrics", "", sections)); !strings.Contains(got, "# ochakai knowledge bundle: metrics\n") {
		t.Errorf("subtree root index:\n%s", got)
	}

	entries := []domain.Knowledge{
		{ID: "metrics/a", Type: domain.TypeMetrics},
		{ID: "metrics/one/x", Type: domain.TypeMetrics},
		{ID: "metrics/two/x", Type: domain.TypeMetrics},
		{ID: "metrics/two/y", Type: domain.TypeMetrics},
	}
	files := []domain.File{
		{Path: "metrics/z.csv", Name: "z.csv", MediaType: "text/csv", Size: 3},
		{Path: "metrics/b.csv", Name: "b.csv", MediaType: "text/csv", Size: 2},
	}
	idx := Indexes(entries, files, "metrics", "", nil)
	if root := string(idx["index.md"]); !strings.Contains(root, "# ochakai knowledge bundle: metrics\n") {
		t.Errorf("a subtree archive's root index does not name the subtree:\n%s", root)
	}
	want := "# metrics\n\n" +
		"* [one/](one/index.md) - 1 concept\n" +
		"* [two/](two/index.md) - 2 concepts\n\n" +
		"* [a](a.md)\n\n" +
		"## Files\n\n" +
		"* [b.csv](b.csv) - text/csv, 2 B\n" +
		"* [z.csv](z.csv) - text/csv, 3 B\n"
	if got := string(idx["metrics/index.md"]); got != want {
		t.Errorf("metrics/index.md:\n%s\nwant:\n%s", got, want)
	}
}
