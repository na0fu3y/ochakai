package okf

import (
	"strings"
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// SPEC §6: the targets a generated index.md and log.md write are URI
// references, so a name with a space or a reserved character in it is
// percent-encoded, and a title with brackets cannot break the link.
func TestReservedFilesEncodeTargets(t *testing.T) {
	idx := string(IndexDocument("metrics", "", []IndexSection{{Lines: []IndexLine{
		{Text: "Revenue [old]", Target: "my concept (v1)#2.md", Description: "d"},
		{Text: "売上", Target: "売上.md"},
		FileIndexLine("chart 1.png", "image/png", 10),
	}}}))
	for _, want := range []string{
		`* [Revenue \[old\]](my%20concept%20%28v1%29%232.md) - d`,
		`* [売上](売上.md)`,
		`* [chart 1.png](chart%201.png)`,
	} {
		if !strings.Contains(idx, want) {
			t.Errorf("index.md lacks %q:\n%s", want, idx)
		}
	}
	// What the index writes, the link reader reads back as the name.
	links := domain.LinksFromBody("metrics/index-reader", idx)
	if len(links) == 0 || links[0].Target != "metrics/my concept (v1)#2" {
		t.Errorf("index.md links read back as %v", links)
	}

	at := time.Date(2026, 7, 14, 0, 0, 0, 0, time.UTC)
	log := string(LogDocument("", "metrics", []LogLine{{
		At: at, Change: "update", Path: "metrics/a b%.md", Title: "A [b]",
		By: domain.Actor{Kind: domain.ActorHuman, Name: "sato@example.co.jp"},
	}}))
	if !strings.Contains(log, `[A \[b\]](a%20b%25.md)`) {
		t.Errorf("log.md does not encode its target:\n%s", log)
	}
}

// SPEC §11.2: an empty entry is an absent one; one mapping where a list
// belongs is a list of one; parameters[].required is a boolean, and a
// string spelling one is read with a note rather than silently as false.
func TestParseAbsentAndOddlyShapedValues(t *testing.T) {
	d, notes, err := Parse([]byte("---\ntype: Metric\ntags: [\"\", sales, null]\n" +
		"sources:\n  resource: /references/wiki.md\n" +
		"parameters:\n  - \"\"\n  - {name: a, type: string, required: \"true\"}\n" +
		"  - {name: b, type: string, required: \"no\"}\n  - {name: c, type: string, required: true}\n" +
		"  - {name: d, type: string}\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Tags) != 1 || d.Tags[0] != "sales" {
		t.Errorf("tags = %q, want the empty entries dropped", d.Tags)
	}
	if len(d.Sources) != 1 || d.Sources[0].Resource != "/references/wiki.md" {
		t.Errorf("sources = %+v, want one mapping read as a list of one", d.Sources)
	}
	want := map[string]bool{"a": true, "b": false, "c": true, "d": false}
	if len(d.Parameters) != len(want) {
		t.Fatalf("parameters = %+v", d.Parameters)
	}
	for _, p := range d.Parameters {
		if p.Required != want[p.Name] {
			t.Errorf("parameter %s required = %v, want %v", p.Name, p.Required, want[p.Name])
		}
	}
	var saidTrue, saidNo bool
	for _, n := range notes {
		saidTrue = saidTrue || strings.Contains(n, "parameters[1].required") && strings.Contains(n, "read as true")
		saidNo = saidNo || strings.Contains(n, "parameters[2].required") && strings.Contains(n, "read as false")
		if strings.Contains(n, "tags") || strings.Contains(n, "parameters[0]") {
			t.Errorf("an absent entry earned a note: %q", n)
		}
	}
	if !saidTrue || !saidNo {
		t.Errorf("notes = %q, want one for each non-boolean required", notes)
	}
}

// A file a body points at by an encoded or reference-style target is
// attributed to it on import, the same reading the store gives the body.
func TestImportAttributesEncodedFileTargets(t *testing.T) {
	concepts := []*domain.Knowledge{{ID: "metrics/revenue", Body: "![c][chart]\n\n[chart]: chart%201.png\n"}}
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	atts, used := resolveFiles(map[string][]byte{"metrics/chart 1.png": png}, concepts)
	if len(atts) != 1 || atts[0].ID != "metrics/revenue" || !used["metrics/chart 1.png"] {
		t.Errorf("attachments = %+v, used = %v", atts, used)
	}
}
