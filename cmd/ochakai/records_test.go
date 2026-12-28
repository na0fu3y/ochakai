package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// contributing declares the ceilings a contributor reads (DECISION-LINES).
const contributing = "../../CONTRIBUTING.md"

// recordLedger resolves the numbers 0001–0152. The design records behind
// them were folded into docs/spec and deleted, and about three thousand
// comments go on citing them, so this table is what keeps a citation
// from meaning nothing (CONTRIBUTING.md, "Design: spec and decisions").
const recordLedger = "../../docs/decisions/records.md"

var (
	ledgerRowRe    = regexp.MustCompile(`(?m)^\| \[?(\d{4})\b.*$`)
	ledgerRecordRe = regexp.MustCompile(`^\| \[(\d{4})\]\(https://github\.com/na0fu3y/ochakai/blob/[0-9a-f]{40}/docs/design/(\d{4})-[a-z0-9-]+\.md\) \| \S.* \| \[[^\]]+\]\(\.\./(?:spec/|\.\./CONTRIBUTING\.md)`)
	ledgerUnusedRe = regexp.MustCompile(`^\| \d{4} \| 欠番 \| — \|$`)
)

// TestRecordLedgerResolvesEveryNumber holds the table to one row per
// number, each naming the original at a fixed commit and the document
// that holds the rule now. Whether the second link lands is
// TestManualLinksResolve's.
func TestRecordLedgerResolvesEveryNumber(t *testing.T) {
	body, err := os.ReadFile(recordLedger)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, m := range ledgerRowRe.FindAllStringSubmatch(string(body), -1) {
		if _, dup := rows[m[1]]; dup {
			t.Errorf("%s has two rows for %s", recordLedger, m[1])
		}
		rows[m[1]] = m[0]
	}
	for n := 1; n < firstDecision; n++ {
		number := fmt.Sprintf("%04d", n)
		row, ok := rows[number]
		if !ok {
			t.Errorf("%s has no row for %s", recordLedger, number)
			continue
		}
		delete(rows, number)
		if ledgerUnusedRe.MatchString(row) {
			continue
		}
		if m := ledgerRecordRe.FindStringSubmatch(row); m == nil || m[1] != number || m[2] != number {
			t.Errorf("%s: the row for %s does not link its original and where it lives now:\n\t%s", recordLedger, number, row)
		}
	}
	for number := range rows {
		t.Errorf("%s has a row for %s, which is docs/decisions' number", recordLedger, number)
	}
}

// TestNothingPointsIntoDocsDesign catches a path into the deleted
// directory: a number resolves through the ledger, a path does not. A
// permalink to a commit that still had the directory is fine.
func TestNothingPointsIntoDocsDesign(t *testing.T) {
	permalink := regexp.MustCompile(`blob/[0-9a-f]{40}/docs/design/`)
	path := regexp.MustCompile(`docs/design/|\]\((?:\.\./)*design/`)
	for _, file := range repoTextFiles(t) {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for line := range strings.SplitSeq(string(body), "\n") {
			if path.MatchString(permalink.ReplaceAllString(line, "")) {
				t.Errorf("%s points into docs/design, which is gone — cite docs/spec, or the number\n\t%s", file, strings.TrimSpace(line))
			}
		}
	}
}
