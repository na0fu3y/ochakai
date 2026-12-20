package domain

import (
	"maps"
	"testing"
)

// SameContent decides whether a write moves generated.by and
// generated.at — OKF SPEC §5.2's "last meaningful change to the
// content" — and with them whether the standing verifications lapse
// (§5.3). A false "same" credits an edit to the previous author and
// keeps a human-reviewed tier on text no human read, so every field a
// writer controls has to count on its own, in both directions.
//
// What is content: everything a document says about itself, which is
// every key SPEC §4.1, §5 and §10.2 define plus the extension keys a
// producer MUST keep (§4.1, at any level, so the Extra inside a source,
// a parameter, an executor and an attester as well as Attrs), and the
// id, since a move lapses a verification the way an edit does
// (docs/spec/loop.md).
func TestSameContentCountsEveryAuthoredField(t *testing.T) {
	base := func() *Knowledge {
		return &Knowledge{
			Type: TypeMetrics, ID: "metrics/revenue", Title: "Revenue",
			Sources: []Source{{
				Resource: "policies/revenue.md", ID: "rev", Title: "Policy",
				UsageWindow: &UsageWindow{From: "2026-06-01", To: "2026-06-30"},
				Extra:       Extra{"x-acme-owner": "fpa"},
			}},
			Runtime:    "bigquery",
			Parameters: []Parameter{{Name: "year", Type: "integer", Extra: Extra{"x-acme-hint": "fiscal"}}},
			Executor:   &Executor{Resource: "skills/run.md", Extra: Extra{"x-acme-pool": "a"}},
			Attester:   &Attester{Resource: "attesters/eq.py", Extra: Extra{"x-acme-lang": "py"}},
			Body:       "Sum of order totals.",
		}
	}
	for name, mutate := range map[string]func(*Knowledge){
		"id alone":                  func(k *Knowledge) { k.ID = "metrics/net-revenue" },
		"a source's resource alone": func(k *Knowledge) { k.Sources[0].Resource = "policies/other.md" },
		"a source's usage_window":   func(k *Knowledge) { k.Sources[0].UsageWindow.To = "2026-07-31" },
		"a source's window dropped": func(k *Knowledge) { k.Sources[0].UsageWindow = nil },
		"a source's extra":          func(k *Knowledge) { k.Sources[0].Extra["x-acme-owner"] = "tax" },
		"a source's extra emptied":  func(k *Knowledge) { k.Sources[0].Extra = nil },
		"a parameter's name alone":  func(k *Knowledge) { k.Parameters[0].Name = "fiscal_year" },
		"a parameter's type alone":  func(k *Knowledge) { k.Parameters[0].Type = "string" },
		"a parameter's extra":       func(k *Knowledge) { k.Parameters[0].Extra = nil },
		"the executor's resource":   func(k *Knowledge) { k.Executor.Resource = "skills/other.md" },
		"the executor's extra":      func(k *Knowledge) { k.Executor.Extra = Extra{} },
		"the attester's extra":      func(k *Knowledge) { k.Attester.Extra = nil },
		"the attester dropped":      func(k *Knowledge) { k.Attester = nil },
		"attrs from none to some":   func(k *Knowledge) { k.Attrs = map[string]any{"x-acme-owner": "fpa"} },
	} {
		a, b := base(), base()
		mutate(b)
		if a.SameContent(b) {
			t.Errorf("%s: an edit compares as the same content", name)
		}
		if b.SameContent(a) {
			t.Errorf("%s: an edit compares as the same content read the other way", name)
		}
	}

	// An Extra that is nil and one that is empty both say no producer
	// key was written.
	a, b := base(), base()
	a.Sources[0].Extra, b.Sources[0].Extra = nil, Extra{}
	a.Attrs, b.Attrs = nil, map[string]any{}
	if !a.SameContent(b) || !b.SameContent(a) {
		t.Error("a nil and an empty set of extension keys must compare equal")
	}
	// Equal maps that are distinct values are equal.
	b = base()
	b.Sources[0].Extra = maps.Clone(b.Sources[0].Extra)
	if !base().SameContent(b) {
		t.Error("a copy of the same extension keys must compare equal")
	}
}
