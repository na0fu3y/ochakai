package service

import (
	"maps"
	"testing"

	"github.com/na0fu3y/ochakai/internal/okf"
)

func TestSubdirectoryOf(t *testing.T) {
	for _, c := range []struct {
		dir, target, want string
		ok                bool
	}{
		{"", "tables/", "tables", true},
		{"", "tables/index.md", "tables", true},
		{"", "./tables", "tables", true},
		{"", "/tables/", "tables", true},
		{"metrics", "sales/", "metrics/sales", true},
		{"metrics", "sales/index.md#top", "metrics/sales", true},
		{"metrics", "/metrics/sales/index.md", "metrics/sales", true},
		// A target is percent-encoded where the name needs it (SPEC §6).
		{"metrics", "sales%20q1/", "metrics/sales q1", true},
		{"", "売上%28税抜%29/index.md", "売上(税抜)", true},
		{"metrics", "revenue.md", "", false},
		{"metrics", "./", "", false},
		{"metrics", "/other/", "", false},
		{"metrics", "sales/deeper/", "", false},
		{"metrics", "../tables/", "", false},
		{"", "https://example.com/x/", "", false},
		{"", "a/b/", "", false},
	} {
		got, ok := subdirectoryOf(c.dir, c.target)
		if got != c.want || ok != c.ok {
			t.Errorf("subdirectoryOf(%q, %q) = %q, %v; want %q, %v", c.dir, c.target, got, ok, c.want, c.ok)
		}
	}
}

// TestDescribedSubdirectoriesReadsBackTheGeneratedIndex is the round
// trip: what ochakai writes into an index.md is what it reads back out
// of it. A directory whose name the link has to encode keeps its
// description under its own name, and a file's line, which has the
// shape of a subdirectory's, is not read as one.
func TestDescribedSubdirectoriesReadsBackTheGeneratedIndex(t *testing.T) {
	doc := okf.IndexDocument("metrics", "", []okf.IndexSection{
		{Lines: []okf.IndexLine{
			{Text: "売上(税抜)/", Target: "売上(税抜)/index.md", Description: "税抜の売上"},
			{Text: "sales q1/", Target: "sales q1/index.md", Description: "3 concepts"},
		}},
		{Lines: []okf.IndexLine{{Text: "Revenue", Target: "revenue.md", Description: "a concept"}}},
		{Heading: okf.FileSection, Lines: []okf.IndexLine{okf.FileIndexLine("data.csv", "text/csv", 12)}},
	})
	got := describedSubdirectories("metrics", doc)
	want := map[string]string{
		"metrics/売上(税抜)":   "税抜の売上",
		"metrics/sales q1": "",
	}
	if !maps.Equal(got, want) {
		t.Errorf("describedSubdirectories read\n%s\nas %v, want %v", doc, got, want)
	}
}
