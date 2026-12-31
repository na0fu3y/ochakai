package agent

import (
	"reflect"
	"strings"
	"testing"
)

func TestAnAtNamesAConcept(t *testing.T) {
	for text, want := range map[string][][]string{
		"@metrics/revenue の定義は?":         {{"metrics/revenue"}},
		"＠metrics/revenue　は?":            {{"metrics/revenue"}},
		"@/metrics/revenue.md":           {{"metrics/revenue"}},
		"(@metrics/revenue)。":            {{"metrics/revenue"}},
		"@metrics/v1.2":                  {{"metrics/v1.2"}},
		"@metrics/revenueの定義":            {{"metrics/revenueの定義", "metrics/revenue"}},
		"@指標/売上、@指標/原価":                  {{"指標/売上、@指標/原価", "指標/売上"}, {"指標/原価"}},
		`@"docs/how we count"を読んで`:       {{"docs/how we count"}},
		`@"docs/how we count`:            nil,
		"/triage @a と @b":                {{"a"}, {"b"}},
		"sato@example.co.jp":             nil,
		"https://example.com/@sato/post": nil,
		"SELECT @@project_id":            nil,
		"@ のあと":                          nil,
		"売上は?":                           nil,
	} {
		if got := mentions(text); !reflect.DeepEqual(got, want) {
			t.Errorf("mentions(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestACatalogLineIsOneBoundedLine(t *testing.T) {
	if got := catalogLine("a/b", "", ""); got != "- a/b" {
		t.Errorf("a bare Skill = %q", got)
	}
	got := catalogLine("a/b", "締め", "一行目\n二行目"+strings.Repeat("あ", maxSkillDescription))
	if strings.Contains(got, "\n") || !strings.HasPrefix(got, "- a/b「締め」: 一行目 二行目") || !strings.HasSuffix(got, "あ…") {
		t.Errorf("a long Skill = %q", got)
	}
	// One that just fits is whole, and does not say it was cut.
	fits := strings.Repeat("あ", maxSkillDescription)
	if got := catalogLine("a/b", "", fits); got != "- a/b: "+fits {
		t.Errorf("a Skill whose description just fits = %q", got)
	}
}
