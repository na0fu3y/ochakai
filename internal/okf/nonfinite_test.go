package okf

import (
	"encoding/json"
	"testing"
)

// YAML reads `.inf`, `-.Inf` and `.NaN` as floats, which JSON — the
// attributes and the fm. index — cannot hold. A document saying them is
// still one ochakai takes (SPEC §11), so they are kept as the text the
// producer wrote, the way a timestamp is.
func TestNonFiniteFloatsAreKeptAsWritten(t *testing.T) {
	doc := []byte("---\ntype: Metric\nx: .inf\ny: -.Inf\nz: .NaN\nlist: [1, .nan]\nfine: 1.5\n---\n")
	d, _, err := Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"x": ".inf", "y": "-.Inf", "z": ".NaN"} {
		if got := d.Attrs[k]; got != want {
			t.Errorf("attrs.%s = %#v, want the text %q", k, got, want)
		}
	}
	fm := Frontmatter(doc)
	if fm["fine"] != 1.5 {
		t.Errorf("a finite float became %#v; only the ones JSON cannot hold are kept as text", fm["fine"])
	}
	if _, err := json.Marshal(fm); err != nil {
		t.Errorf("the index of a document with non-finite floats does not encode: %v", err)
	}
	if _, err := json.Marshal(d.Attrs); err != nil {
		t.Errorf("the attributes do not encode: %v", err)
	}
}

// TypedScalar reads a filter value as the same text would be read in a
// frontmatter: a boolean or a number in any spelling YAML gives one, and
// nothing for text, null, a non-finite float, or anything that is not one
// plain scalar spelled exactly as given.
func TestTypedScalar(t *testing.T) {
	for in, want := range map[string]string{
		"true": "true", "True": "true", "FALSE": "false",
		"5": "5", "+5": "5", "-1.5": "-1.5", "0x1F": "31", "0o17": "15", ".5": "0.5", "007": "7",
		"1e3": "1000", "12345678901234567890": "12345678901234567890",
		"yes": "", "on": "", "null": "", "~": "", "": "", ".inf": "", ".NaN": "",
		"finance": "", `"5"`: "", "'5'": "", " 5": "", "5 # five": "", "[5]": "", "{a: 5}": "",
		"2026-12-31": "", "a: 5": "",
	} {
		got, ok := TypedScalar(in)
		if want == "" {
			if ok {
				t.Errorf("TypedScalar(%q) = %s, want no typed reading", in, got)
			}
			continue
		}
		if !ok || string(got) != want {
			t.Errorf("TypedScalar(%q) = %s, %v; want %s", in, got, ok, want)
		}
	}
}
