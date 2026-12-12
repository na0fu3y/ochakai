package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// A status is the producer's string as written (decision 0166), so it
// may span lines or carry a tab or surrounding space. Every line of the
// CLI's output is one record, and a value printed bare would break that
// — so such a value prints Go-quoted, and an ordinary one as it is.
func TestStatusFieldKeepsOneRecordPerLine(t *testing.T) {
	for in, want := range map[domain.Status]string{
		domain.StatusDraft: string(domain.StatusDraft),
		"retired":          "retired",
		"in review":        "in review",
		"レビュー中":            "レビュー中",
		"in\nreview\n":     `"in\nreview\n"`,
		"  retired  ":      `"  retired  "`,
		"a\tb":             `"a\tb"`,
		`"quoted"`:         `"\"quoted\""`,
		"":                 `""`,
	} {
		if got := statusField(in); got != want {
			t.Errorf("statusField(%q) = %s, want %s", in, got, want)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"concepts":{"total":2,"status":{"draft":1,"in\nreview":1},"trust":{}}}`)
	}))
	defer srv.Close()
	orig := os.Stdout
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = pw
	err = cmdStats(context.Background(), []string{"--url", srv.URL})
	pw.Close()
	os.Stdout = orig
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(pr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "\"in\\nreview\"\t1\n") || strings.Contains(string(out), "in\nreview") {
		t.Errorf("a two-line status broke the stats lines:\n%s", out)
	}
}

// A type is the producer's string as written too (decision 0167), and
// `browse` prints one per concept line: a block scalar's type must not
// split its line into two records.
func TestTypeFieldKeepsOneRecordPerLine(t *testing.T) {
	for in, want := range map[string]string{
		"BigQuery Table":   "BigQuery Table",
		"acme/Table":       "acme/Table",
		"Data\nContract\n": `"Data\nContract\n"`,
		" Runbook ":        `" Runbook "`,
	} {
		if got := typeField(in); got != want {
			t.Errorf("typeField(%q) = %s, want %s", in, got, want)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"concepts":[{"id":"x/c","type":"Data\nContract\n","status":"draft","title":"C"}]}`)
	}))
	defer srv.Close()
	orig := os.Stdout
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = pw
	err = cmdBrowse(context.Background(), []string{"--url", srv.URL, "x"})
	pw.Close()
	os.Stdout = orig
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(pr)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n"); len(lines) != 1 ||
		!strings.Contains(lines[0], "\t\"Data\\nContract\\n\"\tdraft\t") {
		t.Errorf("a two-line type broke the browse line:\n%s", out)
	}
}
