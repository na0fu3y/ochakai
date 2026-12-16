package okf

// Property tests for the two directions of the OKF format (design doc
// 0035 §3.3). Parse is the only place ochakai reads bytes it did not
// write — a bundle from Git, from another instance, from a producer that
// is not ochakai at all — and design doc 0036 §3.12 lays out the
// round-trip rules ochakai holds itself to. Both are statements about
// every input, which is what a fuzz target can check and an example
// cannot.

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// FuzzParse asserts what Parse promises about anything it accepts, not
// merely that it survives. SPEC §11 forbids rejecting a concept over an
// unknown field value, so Parse reinterprets rather than refuses — and
// the postconditions below are what the store then relies on, having
// been told the entry came from a parser.
func FuzzParse(f *testing.F) {
	f.Add([]byte("---\ntype: Metric\ntitle: Revenue\n---\n\nThe headline number.\n"))
	f.Add([]byte("---\ntype: Attested Computation\nstatus: stable\nverified:\n  - by: human:a@b.c\n---\n"))
	f.Add([]byte("---\ntype: Insight\nstale_after: 2026-12-31\ntags: [sales, orders]\n---\nbody"))
	f.Add([]byte("---\ntype: Insight\ntags: sales, orders\nstatus: nonsense\n---\n"))
	f.Add([]byte("---\ntype: Reference\nsources:\n  - last_modified: 2026-01-02\n---\n"))
	f.Add([]byte("---\n---\n"))                   // empty frontmatter
	f.Add([]byte("\ufeff---\ntype: Metric\n---")) // BOM, and ending at the delimiter
	f.Add([]byte("---\r\ntype: Metric\r\n---\r\nbody"))
	f.Add([]byte("no frontmatter at all"))

	f.Fuzz(func(t *testing.T, doc []byte) {
		k, _, err := Parse(doc)
		if err != nil {
			if k != nil {
				t.Fatalf("Parse returned both an entry and an error: %v", err)
			}
			return
		}
		// Parse rejects a document whose type it cannot hold, so anything
		// that came back has one the rest of the system will accept.
		if !domain.ValidType(k.Type) {
			t.Errorf("accepted an unusable type %q", k.Type)
		}
		// stale_after is a date or nothing: an unparseable one is dropped
		// with a note, never passed through (SPEC §5.5).
		if !domain.ValidStaleAfter(k.StaleAfter) {
			t.Errorf("accepted stale_after %q", k.StaleAfter)
		}
		// The status is what YAML yielded — any text, OKF-defined or not
		// (decisions 0163, 0166) — or deliberately unset: "" means "the
		// document named none", which reads as OKF's stable default (SPEC
		// §5.4). A NUL spelled as an escape is the one value the parser
		// passes on that the write path then refuses: no store holds it.
		if k.Status != "" && !domain.ValidStatus(k.Status) && !strings.ContainsRune(string(k.Status), 0) {
			t.Errorf("accepted status %q", k.Status)
		}
		if b := strings.TrimSpace(k.Body); b != k.Body {
			t.Errorf("body is not trimmed: %q", k.Body)
		}
		// Server-owned provenance never comes from the payload (design
		// doc 0009): whatever the document claimed, Parse must not have
		// filled any of it in.
		if k.CreatedBy != (domain.Actor{}) || k.UpdatedBy != (domain.Actor{}) ||
			len(k.Verifications) != 0 {
			t.Errorf("Parse filled in provenance from the payload: %+v", k)
		}
		if len(k.Links) != 0 {
			t.Errorf("Parse read links from the document: %+v", k.Links) // derived from the body instead (0024)
		}
	})
}

// FuzzDocumentRoundTrip checks design doc 0036 §3.12's claim — that an
// ochakai export re-imports as what it says — over arbitrary field
// values rather than the handful an example can name. Writing then
// reading must return the same authored content.
//
// Three fields are outside the claim by construction. id is the file's
// path in the bundle, so Document does not write it (design doc 0017)
// and the importer takes it from the filename. Links are derived from
// the body on write, not stored (design doc 0024). Provenance belongs to
// the instance, not the bundle (design doc 0009).
//
// What this varies is the base envelope — type, title, description,
// tags, status, stale_after, body. The typed fields design doc 0036
// lifted out of attrs (sources and usage_window, §3.7; the Attested
// Computation contract, §3.8) are compared by SameContent but left at
// their zero values here, so the property does not yet say anything
// about them. Worth extending when someone next touches them.
func FuzzDocumentRoundTrip(f *testing.F) {
	f.Add("Metric", "Revenue", "The headline number", "sales,orders", "verified", "2026-12-31", "Body text.") // a status OKF does not define: kept as written (decision 0163); a date-only stale_after: kept as a date
	f.Add("Metric", "", "", "", "draft", "2026-12-31T09:00:00+09:00", "")                                     // a datetime at an offset: kept as written, not respelled in UTC
	f.Add("Attested Computation", "", "", "", "draft", "", "")
	f.Add("Attested Computation", "T", "D", "one", "rejected", "", "- a list\n- of things")
	f.Add("カスタム型", "タイトル", "説明", "タグ", "deprecated", "", "本文です。")
	f.Add("Insight", "  padded  ", "", "a,,b", "", "not-a-date", "  \n  ")
	f.Add("Metric ", "", "", "", "draft", "", "")                   // trailing space: kept as written (decision 0167)
	f.Add("Metric", "\nleading", "trailing\n", "", "draft", "", "") // newlines at either end: dropped before #183, kept now
	f.Add("Metric", "", "", " indented\nsecond", "draft", "", "")   // a tag whose first line is indented: the shape that broke the export
	f.Add("Metric", "", "", "", "draft", "", "first\r\nsecond")     // CRLF body: normalized to LF on read (0036 §3.12)

	f.Fuzz(func(t *testing.T, typ, title, desc, tags, status, staleAfter, body string) {
		k := &domain.Knowledge{
			// Every write path NFC-normalizes the type (service's
			// normalizeKeys), so this is the only form that can reach
			// storage — and therefore the only one an export can contain.
			// Nothing else is: not the casing (design doc 0046 §3.9), and
			// not surrounding space or line breaks (decision 0167), so
			// whatever the fuzzer produces has to survive as written.
			Type:  domain.Type(domain.Normalize(typ)),
			Title: title, Description: desc,
			Status: domain.Status(status), StaleAfter: staleAfter, Body: body,
		}
		for tag := range strings.SplitSeq(tags, ",") {
			if tag != "" {
				k.Tags = append(k.Tags, tag)
			}
		}
		// Only entries the write path would have accepted can round-trip;
		// the rest is not a promise anyone made.
		if !domain.ValidType(k.Type) || !domain.ValidStatus(k.Status) ||
			!domain.ValidStaleAfter(k.StaleAfter) {
			t.Skip()
		}

		doc, err := Document(k)
		if err != nil {
			t.Fatalf("Document(%+v): %v", k, err)
		}
		got, _, err := Parse(doc)
		if err != nil {
			t.Fatalf("Parse of our own Document output failed: %v\n%s", err, doc)
		}
		// A parse cannot tell this instance's keys from a producer's, so
		// it keeps them as a claim (design doc 0046 §2.2); against the
		// entry they were rendered from they are recognized for what
		// they are.
		if asStored(&got.Knowledge, k); got.Attrs[ClaimKey] != nil {
			t.Fatalf("our own export form was read as a foreign claim: %#v\n%s", got.Attrs[ClaimKey], doc)
		}

		// Compare on the terms the round-trip is stated in: the fields a
		// writer controls, minus the three the format carries elsewhere.
		want := *k
		// CRLF comes back as LF, by the rule design doc 0036 §3.12 states
		// for line endings: a bundle authored on Windows must import the
		// same as one authored anywhere else. It shows up in the body and
		// nowhere else — frontmatter values go through YAML, which escapes
		// the carriage return in a quoted scalar, so they arrive verbatim.
		want.Body = strings.TrimSpace(strings.ReplaceAll(k.Body, "\r\n", "\n"))
		// Status has no lossy step left: it is held as its producer wrote
		// it, so export and import are the identity on every value the
		// write path accepts (decision 0163).
		got.ID, want.ID = "", ""
		got.Links, want.Links = nil, nil
		if !got.SameContent(&want) {
			t.Errorf("round trip changed the entry:\n got %+v\nwant %+v\ndocument:\n%s", got.Knowledge, want, doc)
		}
		// A document ochakai wrote for an unverified entry carries no
		// verified key, so nothing claims a confirmation on the way back
		// in (SPEC §5.3, design doc 0043 §3.2).
		if got.Verified {
			t.Errorf("an export with no verifications read back as verified:\n%s", doc)
		}
	})
}

// FuzzSetFrontmatterKey asserts what the structured face promises about
// any document a form could be open on (design doc 0130 §3.4): the write
// half of a form is the half that can destroy prose, and "the block was
// replaced and nothing else moved" is a statement about every document,
// which is what a fuzz target can check and an example cannot.
func FuzzSetFrontmatterKey(f *testing.F) {
	f.Add([]byte("---\ntype: Metric\ntitle: Revenue\n---\n\nbody\n"), "title", "Monthly")
	f.Add([]byte("---\ntype: Metric\n# a comment\ntags:\n  - a\n  - b\nx: 1\n---\n"), "tags", "sales")
	f.Add([]byte("---\ntype: Metric\ndescription: >\n  folded\n  over lines\n---\n"), "description", "one line")
	f.Add([]byte("---\ntype: Metric\n---\n"), "stale_after", "2026-12-31")
	f.Add([]byte("---\n---\nbody"), "type", "Insight")
	f.Add([]byte("no frontmatter"), "type", "Metric")
	f.Add([]byte("---\ntype: Metric\n---\n"), "", "x")
	f.Add([]byte("---\ntype: Metric\n---\n"), "verified", "x") // server-owned
	// The shapes that broke it, each kept as the seed it was found from.
	// The last four are ones mappingKeys now declines outright; they stay
	// because what this target asserts about them is that the refusal is
	// a refusal, not a half-written document.
	f.Add([]byte("---\ntype: Metric\n---\n"), "\xa8", "0") // a key that is not UTF-8
	f.Add([]byte("---\n\t\n---\n"), "0", "0")              // a tab: YAML will not tokenize it
	f.Add([]byte("---\n\n---\nbody"), "0", "0")            // blank lines: a mapping with no keys
	f.Add([]byte("---\n0: |+\n    x\n\n---\n"), "0", "y")  // a kept trailing blank line
	f.Add([]byte("---\nnote: |\n  # not a comment\n---\n"), "note", "x")
	f.Add([]byte("---\n0:\n--- \n---\n"), "1", "0")           // a document marker inside
	f.Add([]byte("---\n\r \n---"), "0", "0")                  // a line break only the parser counts
	f.Add([]byte("---\n{type: Metric}\n---\n"), "title", "x") // a flow mapping
	f.Add([]byte("---\n---\n\r\r"), "0", "0")                 // a body ending in bare CRs

	f.Fuzz(func(t *testing.T, doc []byte, key, value string) {
		out, err := SetFrontmatterKeys(doc, set(key, string(mustJSON(value))), nil)
		if err != nil {
			if out != nil {
				t.Fatalf("returned both a document and an error: %v", err)
			}
			return
		}
		// What comes back is a document, and the key says what it was
		// told to say. A form whose save produces frontmatter the parser
		// can no longer read is the failure this target exists for.
		s, err := StructureOf(out)
		if err != nil {
			t.Fatalf("the result no longer parses (%v):\n%s", err, out)
		}
		// Compared against the value after a JSON round trip, not before
		// it: the wire here is JSON, so a string that is not UTF-8
		// cannot travel it — json.Marshal substitutes U+FFFD, and what
		// the document should hold is what arrived, not what was meant.
		var arrived string
		if err := json.Unmarshal(mustJSON(value), &arrived); err != nil {
			t.Fatalf("re-reading the JSON that was sent: %v", err)
		}
		if s.Values[key] != arrived {
			t.Errorf("%q = %#v, want %q\n%s", key, s.Values[key], arrived, out)
		}
		// The body is not the frontmatter's business — up to the
		// normalization the store applies anyway, which is not a fixed
		// point in one pass: a document ending in a bare CR grows a CRLF
		// from the newline the first pass appends.
		if got, want := Body(string(out)), Body(string(normalized(doc))); got != want {
			t.Errorf("body changed: %q → %q", want, got)
		}
		// Setting it again is a no-op: a form that rewrote the document
		// on every save would move the content hash without changing a
		// word (design doc 0075 §3.2).
		again, err := SetFrontmatterKeys(out, set(key, string(mustJSON(value))), nil)
		if err != nil || string(again) != string(out) {
			t.Errorf("not idempotent (%v):\n%s\n---\n%s", err, out, again)
		}
		// And removing it leaves a document without the key — or says it
		// cannot, which is the other allowed answer.
		gone, err := SetFrontmatterKeys(out, nil, []string{key})
		if err != nil {
			if gone != nil {
				t.Fatalf("returned both a document and an error: %v", err)
			}
			return
		}
		s2, err := StructureOf(gone)
		if err != nil {
			t.Fatalf("the result of a removal no longer parses (%v):\n%s", err, gone)
		}
		if _, still := s2.Values[key]; still {
			t.Errorf("%q survived its removal:\n%s", key, gone)
		}
	})
}

// normalized applies NormalizeText until it stops changing anything.
func normalized(doc []byte) []byte {
	for {
		next := NormalizeText(doc)
		if bytes.Equal(next, doc) {
			return doc
		}
		doc = next
	}
}

// A move rewrites the path fields of every document that names what it
// carried. Whatever the document looks like, a rewrite that changes
// nothing hands back the same bytes, and one that changes every path
// leaves a document that still parses as the concept it was, with the
// new values where the old ones were.
func FuzzRewritePathFields(f *testing.F) {
	f.Add("---\ntype: Metric\nresource: ../tables/orders.md\nsources:\n  - resource: /a/b.md\n    title: t\n---\nbody\n")
	f.Add("---\ntype: Attested Computation\nruntime: bigquery\nexecutor: {resource: x.md}\nattester:\n  resource: 'y.md' # c\n---\n")
	f.Add("---\ntype: Metric\nsuperseded_by: \"/metrics/new.md\"\ncomputation: q.sql\n---\n")
	f.Add("---\n{type: Metric, resource: a.md}\n---\n")
	f.Fuzz(func(t *testing.T, raw string) {
		d, _, err := Parse([]byte(raw))
		if err != nil {
			t.Skip()
		}
		same, changed, err := RewritePathFields([]byte(d.Doc), func(string) (string, bool) { return "", false })
		if err != nil || changed || string(same) != d.Doc {
			t.Fatalf("a rewrite that changes nothing changed %q: changed %v err %v\n%q", d.Doc, changed, err, same)
		}
		out, changed, err := RewritePathFields([]byte(d.Doc), func(v string) (string, bool) { return "/moved/x.md", v != "/moved/x.md" })
		if err != nil || !changed {
			return
		}
		back, _, err := Parse(out)
		if err != nil {
			t.Fatalf("the rewritten document no longer parses: %v\n--- in ---\n%q\n--- out ---\n%q", err, d.Doc, out)
		}
		if back.Type != d.Type || back.Title != d.Title || back.Body != d.Body {
			t.Errorf("the rewrite changed more than paths:\n--- in ---\n%q\n--- out ---\n%q", d.Doc, out)
		}
		if back.Resource != "" && d.Resource != "" && back.Resource != "/moved/x.md" {
			t.Errorf("resource %q was not rewritten:\n%q", back.Resource, out)
		}
	})
}
