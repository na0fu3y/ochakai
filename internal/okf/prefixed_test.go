package okf

import (
	"testing"
)

// A base's own stored documents move onto the prefixed names, and the
// surgery leaves every other byte where it was (decision 0164).
func TestRenameRetiredKeys(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{
			name: "a stored document: the claim block and the status note",
			in: "---\n# kept\ntype: Metric\nstatus: deprecated\nstatus_note: 'FY2026 で置き換え'\n" +
				"received:\n    generated:\n        by: human:sato\n        via: process:x\n" +
				"---\n\n本文。\n",
			want: "---\n# kept\ntype: Metric\nstatus: deprecated\nx-ochakai-status-note: 'FY2026 で置き換え'\n" +
				"x-ochakai-received:\n    generated:\n        by: human:sato\n        via: process:x\n" +
				"---\n\n本文。\n",
		},
		{
			name: "a revision: this instance's own keys, nested ones included",
			in: "---\ntype: Metric\ngenerated:\n    by: process:sa\n    via: human:na0\n    producer: cli/1\n    at: \"2026-07-01T00:00:00Z\"\n" +
				"verified:\n    - by: human:na0\n      producer: cli/1\n      at: \"2026-07-02T00:00:00Z\"\n" +
				"created_by: process:sa via human:na0\n---\n",
			want: "---\ntype: Metric\ngenerated:\n    by: process:sa\n    x-ochakai-via: human:na0\n    x-ochakai-producer: cli/1\n    at: \"2026-07-01T00:00:00Z\"\n" +
				"verified:\n    - by: human:na0\n      x-ochakai-producer: cli/1\n      at: \"2026-07-02T00:00:00Z\"\n" +
				"x-ochakai-created-by: process:sa via human:na0\n---\n",
		},
		{
			name: "a quoted key and a flow mapping",
			in:   "---\ntype: Metric\n\"status_note\": x\ngenerated: {by: 田中, via: y}\n---\n",
			want: "---\ntype: Metric\nx-ochakai-status-note: x\ngenerated: {by: 田中, x-ochakai-via: y}\n---\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := RenameRetiredKeys([]byte(tc.in))
			if !changed || string(got) != tc.want {
				t.Errorf("changed = %v\n--- want ---\n%s\n--- got ---\n%s", changed, tc.want, got)
			}
			// Idempotent: a backfill that dies half-way resumes.
			if again, changed := RenameRetiredKeys(got); changed || string(again) != string(got) {
				t.Errorf("a second pass changed the document:\n%s", again)
			}
			// And what it produced reads the way ochakai reads its own.
			if _, _, err := Parse(got); err != nil {
				t.Errorf("the renamed document no longer parses: %v", err)
			}
		})
	}
}

// What the rename cannot do cleanly it does not do at all.
func TestRenameRetiredKeysLeavesWhatItCannotAddress(t *testing.T) {
	for _, in := range []string{
		"---\ntype: Metric\n---\n", // nothing to rename
		"---\ntype: Metric\nstatus_note: a\nx-ochakai-status-note: b\n---\n", // the new name is taken
		"---\n{type: Metric, status_note: a}\n---\n",                         // a flow mapping owns no lines
		"no frontmatter\nstatus_note: a\n",
		// A via that is not this instance's: under a claim, or under a
		// producer's own key.
		"---\ntype: Metric\nx-ochakai-received:\n  generated:\n    via: x\nsources:\n  - resource: a\n    via: b\n---\n",
	} {
		if got, changed := RenameRetiredKeys([]byte(in)); changed || string(got) != in {
			t.Errorf("RenameRetiredKeys(%q) = %q, %v; want it untouched", in, got, changed)
		}
	}
}
