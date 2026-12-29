package domain

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestValidID(t *testing.T) {
	valid := []string{
		"revenue", "monthly-revenue", "sales/orders", "a/b/c",
		"GA_sessions_2017", "notes/2026/q3", "v1.2", "sales/index-page",
		"index/foo", "log/foo", // "index"/"log" are only reserved as the final segment
		// OKF prescribes no character set (design doc 0019): underscores
		// lead BigQuery hidden datasets, and foreign bundles may use any
		// language or spaces in filenames.
		"_intraday/events", "tables/_yesterday", "用語/売上", "notes/My Notes",
	}
	for _, id := range valid {
		if !ValidID(id) {
			t.Errorf("ValidID(%q) = false, want true", id)
		}
	}
	invalid := []string{
		"", "/", "a/", "/a", "a//b", "../etc", "a/../b",
		".hidden", "a/.hidden", "index", "sales/index", "log", "sales/log",
		"a\x00b", "a\tb", "\xff", // control characters and invalid UTF-8 stay out
		strings.Repeat("a", 129), "a/" + strings.Repeat("b/", 300),
	}
	for _, id := range invalid {
		if ValidID(id) {
			t.Errorf("ValidID(%q) = true, want false", id)
		}
	}
}

func TestValidIDPrefix(t *testing.T) {
	valid := []string{
		"", "sales", "sales/orders", "index", "a/index", // "index" only names a directory here
		"GA_sessions_2017", "notes/2026", "_intraday", "用語",
	}
	for _, p := range valid {
		if !ValidIDPrefix(p) {
			t.Errorf("ValidIDPrefix(%q) = false, want true", p)
		}
	}
	invalid := []string{
		"/", "a/", "/a", "a//b", "../etc", ".hidden", "a\x00b",
		strings.Repeat("a", 129), strings.Repeat("a/", 300) + "a",
	}
	for _, p := range invalid {
		if ValidIDPrefix(p) {
			t.Errorf("ValidIDPrefix(%q) = true, want false", p)
		}
	}
}

// Title is a display-name override (design doc 0022): absent, the id's
// last segment is the name.
func TestDisplayTitle(t *testing.T) {
	k := &Knowledge{ID: "insights/サンプル"}
	if got := k.DisplayTitle(); got != "サンプル" {
		t.Errorf("DisplayTitle() = %q, want the last id segment", got)
	}
	k.Title = "書き添えた題"
	if got := k.DisplayTitle(); got != "書き添えた題" {
		t.Errorf("DisplayTitle() = %q, want the title override", got)
	}
	if got := DisplayTitle("", "revenue"); got != "revenue" {
		t.Errorf("DisplayTitle root-level = %q, want the id itself", got)
	}
}

// Normalize pins NFC as the stored form of byte-compared keys (design
// doc 0022): macOS filesystems hand paths back NFD-decomposed.
func TestNormalize(t *testing.T) {
	nfd := "サンプル" // プ decomposed into フ + combining handakuten
	if got := Normalize(nfd); got != "サンプル" {
		t.Errorf("Normalize(%q) = %q, want the composed spelling", nfd, got)
	}
	if got := Normalize("sales/orders"); got != "sales/orders" {
		t.Errorf("Normalize left ASCII changed: %q", got)
	}
}

// TestSameContent pins the no-op-update predicate: authored content
// decides, server-managed provenance and timestamps never do, and attrs
// compare by value across decoders (YAML ints vs JSON float64s).
func TestSameContent(t *testing.T) {
	base := func() *Knowledge {
		return &Knowledge{
			Type: TypeMetrics, ID: "revenue", Title: "Revenue",
			Description: "monthly revenue", Tags: []string{"sales"},
			Status: StatusStable, StatusNote: "checked",
			Sources: []Source{
				{Resource: "policies/revenue.md", ID: "rev", UsageCount: new(0)},
				{Resource: "https://example.test/ga4", LastModified: "2026-05-30"},
			},
			UsageWindow: &UsageWindow{From: "2026-06-01", To: "2026-06-30"},
			Runtime:     "bigquery",
			Parameters:  []Parameter{{Name: "year", Type: "integer", Required: true}},
			Executor:    &Executor{Resource: "skills/run.md", Receipt: []string{"job_id"}},
			Attester:    &Attester{Resource: "attesters/revenue.py"},
			Links:       []Link{{Target: "model/sales", Text: "sales model"}},
			Attrs:       map[string]any{"threshold": 5, "model": "sales"},
			Body:        "Sum of order totals.",
		}
	}

	same := base()
	// Server-managed fields must not count as content: an import payload
	// never carries them, the stored entry always does.
	now := time.Now()
	actor := Actor{Kind: ActorHuman, Name: "na0"}
	same.CreatedBy = actor
	same.CreatedAt, same.UpdatedAt = now, now
	same.Verifications = []Verification{{By: actor, At: now}}
	same.Files = []File{{Name: "chart.png"}}
	// The same number decoded from JSONB arrives as float64, from YAML as
	// int — both are the value 5.
	same.Attrs = map[string]any{"threshold": float64(5), "model": "sales"}
	if !base().SameContent(same) {
		t.Error("entries differing only in server-managed fields and attr number types must compare equal")
	}

	nilVsEmpty := base()
	nilVsEmpty.Tags, nilVsEmpty.Links, nilVsEmpty.Attrs = []string{}, []Link{}, map[string]any{}
	nilVsEmpty.Sources, nilVsEmpty.Parameters = []Source{}, []Parameter{}
	empty := base()
	empty.Tags, empty.Links, empty.Attrs = nil, nil, nil
	empty.Sources, empty.Parameters = nil, nil
	if !nilVsEmpty.SameContent(empty) {
		t.Error("nil and empty tags/links/attrs/sources/parameters must compare equal")
	}

	for name, mutate := range map[string]func(*Knowledge){
		"title":       func(k *Knowledge) { k.Title = "Net Revenue" },
		"description": func(k *Knowledge) { k.Description = "net" },
		"tags":        func(k *Knowledge) { k.Tags = []string{"sales", "finance"} },
		"status":      func(k *Knowledge) { k.Status = StatusDraft },
		"status_note": func(k *Knowledge) { k.StatusNote = "" },
		"links":       func(k *Knowledge) { k.Links[0].Target = "model/billing" },
		"attrs":       func(k *Knowledge) { k.Attrs["threshold"] = 6 },
		"body":        func(k *Knowledge) { k.Body = "Sum of order totals, net of refunds." },
		// OKF v0.2 families are authored content too (design doc 0036): a
		// write that only edits the citations must not be swallowed.
		"source title":  func(k *Knowledge) { k.Sources[0].Title = "Revenue policy" },
		"source order":  func(k *Knowledge) { k.Sources[0], k.Sources[1] = k.Sources[1], k.Sources[0] },
		"source drop":   func(k *Knowledge) { k.Sources = k.Sources[:1] },
		"usage_window":  func(k *Knowledge) { k.UsageWindow.To = "2026-07-31" },
		"window unset":  func(k *Knowledge) { k.UsageWindow = nil },
		"runtime":       func(k *Knowledge) { k.Runtime = "postgres" },
		"computation":   func(k *Knowledge) { k.Computation = "queries/revenue.sql" },
		"param order":   func(k *Knowledge) { k.Parameters = append(k.Parameters, Parameter{Name: "q", Type: "string"}) },
		"param require": func(k *Knowledge) { k.Parameters[0].Required = false },
		"receipt":       func(k *Knowledge) { k.Executor.Receipt = []string{"job_id", "result"} },
		"executor drop": func(k *Knowledge) { k.Executor = nil },
		"attester":      func(k *Knowledge) { k.Attester.Resource = "attesters/other.py" },
	} {
		changed := base()
		mutate(changed)
		if base().SameContent(changed) {
			t.Errorf("a %s change must not compare equal", name)
		}
	}

	// A usage_count of zero is a count, not the absence of one: a source
	// exercised zero times over the window says something an uncounted
	// source does not (design doc 0036 §3.1).
	counted, uncounted := base(), base()
	uncounted.Sources[0].UsageCount = nil
	if counted.SameContent(uncounted) {
		t.Error("usage_count 0 and an absent usage_count must not compare equal")
	}
}

// The OKF v0.2 families carry their own shape rules (SPEC §5.1, §10.2).
// domain holds the predicate; service turns a false into a 400 and the
// bundle parser turns it into a note (design doc 0036 §3.4).
func TestOKFFamilyValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		ok    bool
		valid func() bool
	}{
		"source needs a resource":     {false, func() bool { return Source{ID: "rev"}.Valid() }},
		"a resource is enough":        {true, func() bool { return Source{Resource: "policies/rev.md"}.Valid() }},
		"source date must be a date":  {false, func() bool { return Source{Resource: "r", LastModified: "2026-06"}.Valid() }},
		"source date may be absent":   {true, func() bool { return Source{Resource: "r"}.Valid() }},
		"usage_count may not be < 0":  {false, func() bool { return Source{Resource: "r", UsageCount: new(-1)}.Valid() }},
		"usage_count may be 0":        {true, func() bool { return Source{Resource: "r", UsageCount: new(0)}.Valid() }},
		"per-source window is dated":  {false, func() bool { return Source{Resource: "r", UsageWindow: &UsageWindow{From: "nope"}}.Valid() }},
		"parameter needs a name":      {false, func() bool { return Parameter{Type: "integer"}.Valid() }},
		"parameter needs a type":      {false, func() bool { return Parameter{Name: "year"}.Valid() }},
		"parameter with both is fine": {true, func() bool { return Parameter{Name: "year", Type: "integer"}.Valid() }},
		"executor needs a resource":   {false, func() bool { return (&Executor{Receipt: []string{"job_id"}}).Valid() }},
		// SPEC §10.2 marks only runtime REQUIRED, and describes receipt
		// with no requirement word; §11 forbids rejecting a concept for a
		// missing optional field. ochakai demanded one until 0079, citing
		// a §10.2 rule §10.2 does not state.
		"executor without a receipt is fine": {true, func() bool { return (&Executor{Resource: "run.md"}).Valid() }},
		"absent executor is fine":            {true, func() bool { return (*Executor)(nil).Valid() }},
		"attester needs a resource":          {false, func() bool { return (&Attester{}).Valid() }},
		"absent attester is fine":            {true, func() bool { return (*Attester)(nil).Valid() }},
		"absent window is fine":              {true, func() bool { return (*UsageWindow)(nil).Valid() }},
	} {
		if got := tc.valid(); got != tc.ok {
			t.Errorf("%s: Valid() = %v, want %v", name, got, tc.ok)
		}
	}
}

func TestValidType(t *testing.T) {
	// Types are the OKF vocabulary verbatim (design doc 0023), so spaces,
	// case, and non-ASCII are all ordinary — a type is spoken vocabulary,
	// not a path.
	for _, typ := range []Type{
		"BigQuery Table", "Golden Query", "runbook", "data-contract", "GA4",
		"日本語", "Data Contract", ".hidden",
		// A namespaced type is legal OKF: SPEC §4.1 registers no
		// taxonomy and requires a consumer to tolerate unknown types,
		// and §11 forbids rejecting a bundle over one (design doc 0064).
		"acme/Table", "a/b",
		// OKF sets no line, length or character limit on a type, so
		// neither does ochakai (decision 0167): a block scalar's lines and
		// final break, a quoted value's surrounding space, a tab, and a
		// value past 128 bytes are all types.
		"a\nb", "a\rb", "Metric\n", " Metric ", "a\tb", "a\x7fb",
		Type(strings.Repeat("x", 129)), Type(strings.Repeat("型", 300)),
	} {
		if !ValidType(typ) {
			t.Errorf("ValidType(%q) = false, want true", typ)
		}
	}
	// Rejected: what names no kind — empty, or whitespace only, which
	// SPEC §3.2 does not count as a type — and what is not text.
	for _, typ := range []Type{"", "   ", "\n\t", "\u3000", "a\x00b", "\xff\xfe"} {
		if ValidType(typ) {
			t.Errorf("ValidType(%q) = true, want false", typ)
		}
	}
	for _, typ := range Types {
		if !BuiltinType(typ) || !ValidType(typ) {
			t.Errorf("recommended type %q must be builtin and valid", typ)
		}
	}
	if BuiltinType("runbook") {
		t.Error(`BuiltinType("runbook") = true, want false`)
	}
	// Retired from the vocabulary but still perfectly valid to write
	// (design doc 0038): the narrowing must not have left either spelling
	// half-in, recommended by one surface and unknown to the next.
	for _, retired := range []Type{"Semantic Model", "Golden Query"} {
		if BuiltinType(retired) {
			t.Errorf("BuiltinType(%q) = true, want false: 0038 retired it", retired)
		}
		if !ValidType(retired) {
			t.Errorf("ValidType(%q) = false: a retired type stays writable as a free type", retired)
		}
	}
}

// Filters match types case-insensitively so a caller need not reproduce
// the exact casing, while storage keeps the spelling the writer used
// (design doc 0023 §3.3).
func TestTypeMatchingIsCaseInsensitive(t *testing.T) {
	if !EqualType("bigquery table", TypeTables) || !EqualType("  BIGQUERY TABLE  ", TypeTables) {
		t.Error("EqualType must ignore case and surrounding space")
	}
	if EqualType("BigQuery Tables", TypeTables) {
		t.Error("EqualType must not match a different type")
	}
	if !BuiltinType("attested computation") {
		t.Error(`BuiltinType("attested computation") = false, want true`)
	}
}

// FoldType is the same rule in the form the store needs: one comparison
// key per kind, so a filter can be matched against a folded column.
func TestFoldType(t *testing.T) {
	if got := FoldType("  BigQuery Table "); got != "bigquery table" {
		t.Errorf("FoldType = %q, want %q", got, "bigquery table")
	}
	// Free types fold too — the tolerance is not limited to the built-ins.
	if FoldType("DATA CONTRACT") != FoldType("Data Contract") {
		t.Error("FoldType must fold a free type")
	}
	if FoldType("BigQuery Tables") == FoldType(TypeTables) {
		t.Error("FoldType must keep distinct types distinct")
	}
	// The key is NFC, matching how the write path stores the type, so a
	// decomposed filter still lands on the stored row (design doc 0022).
	if FoldType("\u30bf\u3099") != FoldType("\u30c0") { // decomposed vs composed
		t.Error("FoldType must normalize to NFC")
	}
}

// TypeSpace is what the store's btrim removes before it folds a stored
// type, and it has to be exactly what FoldType's TrimSpace removes, or a
// type written with a trailing line break (a block scalar's) would answer
// a filter on one surface and not on another (decision 0167).
func TestTypeSpaceIsWhatTrimSpaceRemoves(t *testing.T) {
	set := map[rune]bool{}
	for _, r := range TypeSpace {
		set[r] = true
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsSpace(r) != set[r] {
			t.Fatalf("U+%04X: IsSpace = %v, in TypeSpace = %v", r, unicode.IsSpace(r), set[r])
		}
	}
}

func TestToTypesAndToStatuses(t *testing.T) {
	types := ToTypes([]string{"Metric", "custom-type"})
	if len(types) != 2 || types[0] != TypeMetrics || types[1] != Type("custom-type") {
		t.Errorf("ToTypes = %v", types)
	}
	statuses := ToStatuses([]string{"stable", "draft"})
	if len(statuses) != 2 || statuses[0] != StatusStable || statuses[1] != StatusDraft {
		t.Errorf("ToStatuses = %v", statuses)
	}
	if got := ToTypes(nil); len(got) != 0 {
		t.Errorf("ToTypes(nil) = %v, want empty", got)
	}
}

// A status is the value its producer wrote (SPEC §5.4, decisions 0163
// and 0166): OKF sets no line, length or character limit, so every
// string that is text can be held — lines, surrounding space, any
// length. What is left out is what cannot be text: empty (absence, SPEC
// §11.2), bytes that are not UTF-8, and NUL.
func TestValidStatus(t *testing.T) {
	for _, s := range []Status{
		StatusDraft, StatusStable, StatusDeprecated,
		"verified", "rejected", "retired", "Stable", "レビュー中",
		" retired ", "   ", "in\nreview", "tab\there", "a\x7fb", "line one\nline two\n",
		Status(strings.Repeat("x", 300)), Status(strings.Repeat("あ", 10000)),
	} {
		if !ValidStatus(s) {
			t.Errorf("ValidStatus(%q) = false, want a value kept as written", s)
		}
	}
	for _, s := range []Status{"", "a\x00b", "\xff\xfe"} {
		if ValidStatus(s) {
			t.Errorf("ValidStatus(%q) = true, want refused: no concept can carry it", s)
		}
	}
	// A stable entry nobody confirmed keeps its lifecycle value. Until
	// 0.16 it was demoted to a draft, because with confirmation held as a
	// status there was no way to say "ready for consumption, unverified"
	// (design doc 0043 §3.2).
	if got := LifecycleOf(StatusStable); got != StatusStable {
		t.Errorf("an unconfirmed stable entry read as %q", got)
	}
}

// A status OKF does not define reads as itself — never as OKF's stable
// default, which belongs to absence alone — and is no ruling: only a
// verification or exactly `deprecated` makes a concept curated.
func TestUnknownStatusIsNotStableAndNotARuling(t *testing.T) {
	for _, s := range []Status{"retired", "Stable", "in review"} {
		if !ValidStatus(s) {
			t.Errorf("ValidStatus(%q) = false", s)
		}
		if DefinedStatus(s) {
			t.Errorf("DefinedStatus(%q) = true", s)
		}
		if got := LifecycleOf(s); got != s {
			t.Errorf("LifecycleOf(%q) = %q", s, got)
		}
		k := Knowledge{Status: s}
		if k.Curated() {
			t.Errorf("a concept whose status is %q reads as curated", s)
		}
	}
	// Spelled differently is a different value: surrounding space and a
	// second line are part of it, so neither reads as stable.
	for _, s := range []Status{" stable", "stable ", "stable\n", "a\nb"} {
		if DefinedStatus(s) || LifecycleOf(s) != s {
			t.Errorf("%q reads as an OKF value", s)
		}
	}
	if LifecycleOf("") != StatusStable {
		t.Error("absence no longer reads as stable")
	}
}

// Ruling is what the curation guards ask, and it is not a property of
// the status alone: one of the two is a ledger (design doc 0043 §3.2).
// Turning a concept down is not among them — that is a deletion carrying
// its reason, and it gates nothing (design doc 0135).
func TestRuling(t *testing.T) {
	at := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	v := []Verification{{By: Actor{Kind: ActorHuman, Name: "na0"}, At: at}}
	for _, tc := range []struct {
		what string
		k    Knowledge
		want Ruling
	}{
		{"a plain draft", Knowledge{Status: StatusDraft}, ""},
		{"a stable entry nobody checked", Knowledge{Status: StatusStable}, ""},
		{"a verified draft", Knowledge{Status: StatusDraft, Verifications: v}, RulingVerified},
		{"a deprecated entry", Knowledge{Status: StatusDeprecated}, RulingDeprecated},
	} {
		if got := tc.k.Ruling(); got != tc.want {
			t.Errorf("%s: Ruling() = %q, want %q", tc.what, got, tc.want)
		}
		if got := tc.k.Curated(); got != (tc.want != "") {
			t.Errorf("%s: Curated() = %v", tc.what, got)
		}
	}
}

// Both spellings SPEC allows, and nothing else. The instants are the
// half that used to be refused: SPEC §5 fixes every timestamp-valued key
// as "an ISO 8601 datetime with an explicit UTC offset", and the worked
// example of Appendix A writes stale_after that way (design doc 0133).
func TestValidStaleAfter(t *testing.T) {
	for _, ok := range []string{"", "2026-12-31", "2026-01-01",
		"2026-12-31T00:00:00Z", "2026-12-31T18:30:00Z", "2026-12-31T18:30:00+09:00"} {
		if !ValidStaleAfter(ok) {
			t.Errorf("ValidStaleAfter(%q) = false", ok)
		}
	}
	// An offset is what makes a datetime absolute, so a local one is
	// still refused — as are the loose spellings a date never took.
	for _, bad := range []string{"soon", "2026-13-01", "2026-02-30", "2026-1-2",
		"2026-12-31T18:30:00", "2026-12-31 18:30:00Z", "30 days"} {
		if ValidStaleAfter(bad) {
			t.Errorf("ValidStaleAfter(%q) = true", bad)
		}
	}
}

// A moment ochakai holds as a moment is spelled back in the one form
// SPEC §5 defines, whichever of the two it arrived in (design doc 0139
// §3.1). Both spellings still go in; a bare date does not come out.
func TestFormatInstantSpellsEveryMomentTheWaySpec5Does(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"2026-12-31T18:30:00Z", "2026-12-31T18:30:00Z"},
		// The collapse this replaces: a UTC midnight came back as the
		// date alone, which SPEC §5 no longer defines as a timestamp.
		{"2026-12-31T00:00:00Z", "2026-12-31T00:00:00Z"},
		// A bare date is still read, as the UTC midnight opening it. It
		// is the reading that survives; the spelling is not.
		{"2026-12-31", "2026-12-31T00:00:00Z"},
		// An offset is resolved rather than kept: what is held is the
		// instant, and 09:00+09:00 is the midnight that opens the day.
		{"2026-12-31T09:00:00+09:00", "2026-12-31T00:00:00Z"},
	} {
		at, ok := ParseInstant(c.in)
		if !ok {
			t.Fatalf("ParseInstant(%q) = false", c.in)
		}
		if got := FormatInstant(at); got != c.want {
			t.Errorf("FormatInstant(ParseInstant(%q)) = %q, want %q", c.in, got, c.want)
		}
	}
}

// SPEC Appendix A writes all four of its moments at UTC midnight, which
// is the case the collapse got wrong: the format's own worked example
// round-tripped through ochakai came back spelled in a form the format
// does not define, and OKF's reference agent reads that as no expiry.
func TestSpecAppendixASurvivesTheRoundTrip(t *testing.T) {
	for _, s := range []string{
		"2026-12-31T00:00:00Z", // stale_after
		"2026-04-02T00:00:00Z", // sources[0].last_modified
		"2026-06-01T00:00:00Z", // usage_window.from
		"2026-06-30T00:00:00Z", // usage_window.to
	} {
		at, ok := ParseInstant(s)
		if !ok {
			t.Fatalf("ParseInstant(%q) = false", s)
		}
		if back := FormatInstant(at); back != s {
			t.Errorf("Appendix A's %q reads back as %q", s, back)
		}
	}
}

// The recommended vocabulary is one list; every surface that names it
// reads from there, so adding a type cannot leave a stale copy behind.
func TestTypesHintCoversEveryBuiltin(t *testing.T) {
	hint := TypesHint()
	for _, ty := range Types {
		if !strings.Contains(hint, string(ty)) {
			t.Errorf("TypesHint() omits %q: %s", ty, hint)
		}
	}
	if !BuiltinType(TypeComputations) {
		t.Error("Attested Computation should be a recommended type (design doc 0036 §3.6)")
	}
}

// A type a write face names but cannot describe is a name an agent picks
// by guessing. The guide is a map, so a tenth type joins Types and lands
// on every surface with an empty sentence after its name unless this
// fails first.
func TestTypesGuideDescribesEveryBuiltin(t *testing.T) {
	g := TypesGuide()
	for _, ty := range Types {
		if guide[ty] == "" {
			t.Errorf("no guide for the recommended type %q", ty)
		}
		if !strings.Contains(g, "- "+string(ty)+": ") {
			t.Errorf("TypesGuide() omits %q:\n%s", ty, g)
		}
	}
	if len(guide) != len(Types) {
		t.Errorf("guide has %d entries for %d recommended types: a retired spelling is still described",
			len(guide), len(Types))
	}
	// The sentences are shown where somebody writes a concept, so they
	// have to say what goes in one. A bare restatement of the name is
	// what the filters already offer (TypesHint).
	for ty, s := range guide {
		if len(s) < len(string(ty)) {
			t.Errorf("the guide for %q says nothing the spelling did not: %q", ty, s)
		}
	}
}

func TestTypesBriefDescribesEveryBuiltin(t *testing.T) {
	b := TypesBrief()
	for _, ty := range Types {
		if brief[ty] == "" {
			t.Errorf("no brief for %q: MCP would name a type it does not explain", ty)
		}
		if !strings.Contains(b, string(ty)) {
			t.Errorf("TypesBrief() omits %q:\n%s", ty, b)
		}
	}
	// The brief exists to be smaller; if it stops being, the two
	// renderings have no reason to both exist.
	if len(b) >= len(TypesGuide()) {
		t.Errorf("TypesBrief() is %d bytes against TypesGuide()'s %d — the short form is not short",
			len(b), len(TypesGuide()))
	}
}

// SPEC §7's third actor form, as ochakai admits it: software and version,
// told apart from the two identity forms by the slash it uses and the
// colon it must not (design doc 0052 §3.2).
func TestValidProducer(t *testing.T) {
	for _, s := range []string{
		"insightflow/1.4.0",
		"claude-code/2026.07",     // no version grammar is imposed
		"ochakai/v0.15.0-3-gabc1", // nor is semver
		"x/y",
	} {
		if !ValidProducer(s) {
			t.Errorf("ValidProducer(%q) = false, want true", s)
		}
	}
	for _, s := range []string{
		"",
		"insightflow",               // no version
		"insightflow/",              // empty version
		"/1.4.0",                    // empty producer
		"a/b/c",                     // two slashes
		"insight flow/1.4.0",        // whitespace
		"insightflow/1.4.0\n",       // control character
		"process:insightflow/1.4.0", // would read as SPEC §7's identity form
		strings.Repeat("x", MaxProducer) + "/1",
	} {
		if ValidProducer(s) {
			t.Errorf("ValidProducer(%q) = true, want false", s)
		}
	}
}

// Provenance reads as one sentence on every surface, and each clause is
// dropped when there is nothing to say (design docs 0027, 0052 §3.5).
func TestActorString(t *testing.T) {
	for _, tc := range []struct {
		a    Actor
		want string
	}{
		{Actor{Kind: ActorHuman, Name: "tanaka@example.co.jp"}, "human:tanaka@example.co.jp"},
		{Actor{Kind: ActorProcess, Name: "sa@example.iam.gserviceaccount.com", Producer: "insightflow/1.4.0"},
			"process:sa@example.iam.gserviceaccount.com using insightflow/1.4.0"},
		{Actor{Kind: ActorHuman, Name: "tanaka@example.co.jp", Via: "process:app@example.iam.gserviceaccount.com",
			Producer: "insightflow/1.4.0"},
			"human:tanaka@example.co.jp via process:app@example.iam.gserviceaccount.com using insightflow/1.4.0"},
	} {
		if got := tc.a.String(); got != tc.want {
			t.Errorf("Actor%+v.String() = %q, want %q", tc.a, got, tc.want)
		}
	}
}

// A tier is derived from the verifications that stand — the rows at or
// after the last meaningful change (design doc 0138). A confirmation of
// content an edit has since replaced keeps its ledger row and loses its
// claim; a later confirmation restores the tier it earns.
func TestTrustOfCountsOnlyStandingVerifications(t *testing.T) {
	edit := time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)
	before, after := edit.Add(-time.Hour), edit.Add(time.Hour)
	human := Verification{By: Actor{Kind: ActorHuman, Name: "t"}, At: before}
	machine := Verification{By: Actor{Kind: ActorProcess, Name: "sa"}, At: after}
	for _, tc := range []struct {
		name string
		vs   []Verification
		want Trust
	}{
		{"no ledger", nil, TrustUnverified},
		{"human before the edit lapses", []Verification{human}, TrustUnverified},
		{"machine after the edit stands", []Verification{human, machine}, TrustMachine},
		{"human at the edit's own instant stands",
			[]Verification{{By: Actor{Kind: ActorHuman, Name: "t"}, At: edit}}, TrustHuman},
		{"human re-verification restores the tier",
			[]Verification{human, {By: Actor{Kind: ActorHuman, Name: "t"}, At: after}}, TrustHuman},
	} {
		if got := TrustOf(tc.vs, edit); got != tc.want {
			t.Errorf("%s: TrustOf = %s, want %s", tc.name, got, tc.want)
		}
	}
}

// The name a row shows beside its tier is the one the tier rests on, not
// the ledger's newest: a job that re-checks after a person has not become
// the reviewer, and a person whose confirmation an edit lapsed is not one.
func TestConfirmationOfNamesWhoTheTierRestsOn(t *testing.T) {
	edit := time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)
	at := func(kind, name string, hours int) Verification {
		return Verification{By: Actor{Kind: kind, Name: name}, At: edit.Add(time.Duration(hours) * time.Hour)}
	}
	for _, tc := range []struct {
		name string
		vs   []Verification
		want string
	}{
		{"no ledger", nil, ""},
		{"a lapsed person is nobody", []Verification{at(ActorHuman, "sato", -1)}, ""},
		{"a job after a lapsed person", []Verification{at(ActorHuman, "sato", -1), at(ActorProcess, "ci", 1)}, "ci"},
		{"a person outranks a later job", []Verification{at(ActorHuman, "sato", 1), at(ActorProcess, "ci", 2)}, "sato"},
		{"a person outranks an earlier job", []Verification{at(ActorProcess, "ci", 1), at(ActorHuman, "sato", 2)}, "sato"},
		{"the newer of two people", []Verification{at(ActorHuman, "ito", 2), at(ActorHuman, "sato", 1)}, "ito"},
	} {
		got := ""
		if c := ConfirmationOf(tc.vs, edit); c != nil {
			got = c.By.Name
		}
		if got != tc.want {
			t.Errorf("%s: ConfirmationOf names %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestSummaryOfFillsEveryField guards the one projection every listing
// and search row goes through: the store, the service and the bundle
// view all build rows with SummaryOf, so a Summary field it leaves unset
// is a field every row on every face reads as empty. An entry with every
// source value present must come out with every field present.
func TestSummaryOfFillsEveryField(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	k := &Knowledge{
		ID: "metrics/revenue", Type: TypeMetrics, Title: "Revenue", Description: "Net revenue",
		Resource: "bigquery://p/d/t", Tags: []string{"finance"}, Status: StatusStable,
		StaleAfter: "2027-01-01T00:00:00Z",
		CreatedBy:  Actor{Kind: "process", Name: "loader@example.iam.gserviceaccount.com"},
		Verifications: []Verification{
			{By: Actor{Kind: "human", Name: "tanaka@example.co.jp"}, At: at.Add(time.Hour)},
		},
		Links:       []Link{{Target: "metrics/orders"}},
		ContentHash: "sha256:x", CreatedAt: at, UpdatedAt: at, ContentChangedAt: at,
	}
	s := SummaryOf(k)
	v := reflect.ValueOf(s)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Errorf("SummaryOf left %s unset", v.Type().Field(i).Name)
		}
	}
	if s.CreatedBy != k.CreatedBy {
		t.Errorf("created_by = %v, want %v", s.CreatedBy, k.CreatedBy)
	}
}
