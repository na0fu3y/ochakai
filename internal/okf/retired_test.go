package okf

import "testing"

// The rename's edges: the first line of the frontmatter, two keys on one
// line, a taken name beside one that is free, and a document whose keys
// repeat (SPEC §4 forbids that, and the rename does not choose for it).
func TestRenameRetiredKeysAtItsEdges(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{
			name: "a retired key on the frontmatter's first line",
			in:   "---\nstatus_note: x\ntype: M\n---\n",
			want: "---\nx-ochakai-status-note: x\ntype: M\n---\n",
		},
		{
			name: "two retired keys on one line",
			in:   "---\ntype: M\ngenerated: {via: a, producer: b}\n---\n",
			want: "---\ntype: M\ngenerated: {x-ochakai-via: a, x-ochakai-producer: b}\n---\n",
		},
		{
			name: "a taken name beside a free one",
			in:   "---\nstatus_note: a\nx-ochakai-status-note: b\ncreated_by: c\n---\n",
			want: "---\nstatus_note: a\nx-ochakai-status-note: b\nx-ochakai-created-by: c\n---\n",
		},
		{
			name: "a verified entry beside a taken one",
			in:   "---\nverified:\n  - {by: a, via: b, x-ochakai-via: c}\n  - {by: d, via: e}\n---\n",
			want: "---\nverified:\n  - {by: a, via: b, x-ochakai-via: c}\n  - {by: d, x-ochakai-via: e}\n---\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := RenameRetiredKeys([]byte(tc.in))
			if !changed || string(got) != tc.want {
				t.Errorf("changed = %v\ngot  %q\nwant %q", changed, got, tc.want)
			}
		})
	}
	for _, in := range []string{
		"---\nstatus_note: a\nstatus_note: b\n---\n",
		"---\n---\n",
	} {
		if got, changed := RenameRetiredKeys([]byte(in)); changed || string(got) != in {
			t.Errorf("RenameRetiredKeys(%q) = %q, %v; want it untouched", in, got, changed)
		}
	}
}
