package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestNothingUnfinishedIsReleased is what lets work spread over several
// pull requests merge as it goes (docs/decisions/0173): the part that is
// not there yet is written under `### Unfinished` in the changelog's
// Unreleased section, which is green, and the same lines under a released
// version are red — so the pull request that prepares the release is
// where it stops.
//
// A tag allows none anywhere. Moving the lines up into the fresh
// Unreleased would satisfy the first rule while the code ships all the
// same. A fix cut from the last release's tag passes, because the
// changelog it carries is that release's.
func TestNothingUnfinishedIsReleased(t *testing.T) {
	const pending = "## [Unreleased]\n\n### Unfinished\n\n- a\n\n## [0.2.0] - 2026-01-02\n\n- b\n"
	const dated = "## [Unreleased]\n\n## [0.2.0] - 2026-01-02\n\n### Unfinished\n\n- a\n"
	for _, c := range []struct {
		name, changelog string
		tagged          bool
		want            []string
	}{
		{"between releases", pending, false, nil},
		{"prepared for release", dated, false, []string{"[0.2.0] - 2026-01-02"}},
		{"tagged with it left in Unreleased", pending, true, []string{"[Unreleased]"}},
		{"tagged with nothing unfinished", "## [Unreleased]\n\n## [0.2.0] - 2026-01-02\n\n- b\n", true, nil},
	} {
		if got := unfinishedSections(c.changelog, c.tagged); !slices.Equal(got, c.want) {
			t.Errorf("%s: unfinished work found under %q, want %q", c.name, got, c.want)
		}
	}

	content, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	// GitHub sets it, and release.yaml's gate is the only run on a tag.
	tagged := os.Getenv("GITHUB_REF_TYPE") == "tag"
	for _, section := range unfinishedSections(string(content), tagged) {
		t.Errorf("CHANGELOG.md lists unfinished work under %s, and this would release it. "+
			"Finish it or take it out; an urgent fix goes out from the last release's tag instead "+
			"(CONTRIBUTING.md, Releases)", section)
	}
}

// unfinishedSections names the version headings that hold unfinished work
// they may not.
func unfinishedSections(changelog string, tagged bool) []string {
	var found []string
	section := ""
	for line := range strings.Lines(changelog) {
		line = strings.TrimSpace(line)
		if version, ok := strings.CutPrefix(line, "## "); ok {
			section = version
		}
		if strings.HasPrefix(strings.ToLower(line), "### unfinished") &&
			(tagged || section != "[Unreleased]") {
			found = append(found, section)
		}
	}
	return found
}
