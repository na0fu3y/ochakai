package agent

import "testing"

func TestASlashAtTheStartNamesASkill(t *testing.T) {
	for text, want := range map[string]string{
		"/triage":                     "triage",
		"  /triage teams/growth":      "triage",
		"／triage　先週の分":                "triage",
		"/triage\n先週の分":               "triage",
		"/skills/triage.md":           "skills/triage",
		"/":                           "",
		"/ triage":                    "",
		"売上は?":                        "",
		"metrics/revenue の /triage は": "",
	} {
		if got := commandName(text); got != want {
			t.Errorf("commandName(%q) = %q, want %q", text, got, want)
		}
	}
}
