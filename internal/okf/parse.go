package okf

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// Parse is the inverse of Document: it reads an OKF concept document
// (YAML frontmatter + markdown body) into a knowledge entry, so
// `ochakai get` output round-trips through `ochakai put`. Server-owned
// keys (generated, verified, x-ochakai-created-by, and the v0.1
// spellings) never reach a ledger — provenance comes from authentication,
// never from the payload (design doc 0009) — but they are not thrown away
// either: what the document said about itself is kept as a claim under
// ClaimKey (MoveServerKeys). Links are not read here either:
// they are derived from the body's markdown links when the entry is
// written (design doc 0024), so a "# Links" section is just prose that
// happens to contain links, and is picked up as such.
//
// notes carries what the parse decided, for the caller to report: nothing
// here rejects a document over a field value, per SPEC §11, but a
// reinterpreted field should not be silent either.
func Parse(doc []byte) (d *Doc, notes []string, err error) {
	d, rawType, notes, err := parseDoc(doc)
	if err != nil {
		return nil, nil, err
	}
	if d.Type == "" {
		return nil, nil, fmt.Errorf(`unusable type %q (a concept names its kind in non-empty text without a NUL; recommended: %s)`, rawType, domain.TypesHint())
	}
	return d, notes, nil
}

// Doc is one parsed OKF document: the knowledge it carries, plus what the
// trust family it arrived with turned into.
type Doc struct {
	domain.Knowledge
	// Verified reports that the document carried a verified key — or, in a
	// v0.1 document, verified_at. Under SPEC §5.3 the presence of that key
	// is the entire trust signal, and it is what decides how "stable"
	// lands here (design doc 0036 §3.4). Who verified and when stay out of
	// this instance's ledger: they are an assertion the document makes
	// about itself, kept as such under ClaimKey (design doc 0046 §2.2).
	Verified bool
	// Claimed names the server-owned keys that moved under ClaimKey, in
	// document order, and is empty when none did. A caller that can tell a
	// claim from its own observation (IsObservation) reports it — SPEC §11
	// asks a consumer to surface what it read differently than written.
	Claimed []string
}

// frontmatterMap decodes a frontmatter block into the plain map the rest
// of this package reads, with every timestamp kept as the text its
// producer wrote.
//
// YAML resolves an unquoted date or date-time to a time.Time, and a
// time.Time no longer says which spelling it arrived in — so a value had
// to be given one again on the way out, and whichever one was chosen was
// a spelling the producer had not necessarily written. Retagging the node
// a string first is what keepTimestampText already does on the claim path
// (design doc 0075 §3.1) and on the field editor's (design doc 0130); the
// reason is the same here, and it is the reason a document's own bytes
// are stored unread (design doc 0043 §3.1). ochakai does not choose a
// spelling for a value it was handed.
func frontmatterMap(fm []byte) (map[string]any, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(fm, &n); err != nil {
		return nil, err
	}
	keepTimestampText(&n)
	keepNonFiniteText(&n)
	var raw map[string]any
	if n.Kind == 0 { // an empty block decodes to nothing, not to an error
		return map[string]any{}, nil
	}
	if err := n.Decode(&raw); err != nil {
		return nil, err
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return raw, nil
}

// keepNonFiniteText makes every infinity and not-a-number under n decode
// as the text it was written as (`.inf`, `-.Inf`, `.NaN`), by retagging
// it a string in place.
//
// YAML reads those as floats, and nothing downstream can hold one: the
// attributes and the fm. index are JSON, which has no spelling for them,
// so a document that said `threshold: .inf` — valid YAML, and an OKF
// document a consumer may refuse only for unparseable frontmatter or a
// missing type (SPEC §11) — failed its write on the encoder. Kept as the
// producer's text instead, the way keepTimestampText keeps a date: the
// document's bytes still say what they said, and the index says it too.
func keepNonFiniteText(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!float" {
		var f float64
		if err := n.Decode(&f); err == nil && (math.IsInf(f, 0) || math.IsNaN(f)) {
			n.Tag = "!!str"
		}
	}
	for _, c := range n.Content {
		keepNonFiniteText(c)
	}
}

// TypedScalar reads text the way a frontmatter value spelled the same way
// is read into the index Frontmatter builds, and returns that value as
// JSON when it is a boolean or a number — the two kinds of scalar that
// reach the index as something other than text. It reports false for
// everything else: a string, a date (kept as text, frontmatterMap), null,
// a value JSON cannot carry (.inf, .nan), and anything that is not one
// plain scalar spelled exactly as given (a quoted string, a comment,
// surrounding space, a list or a mapping).
//
// It exists so the `fm.` filter and the index agree by construction: a
// document that wrote `flag: True` or `code: 0x1F` is indexed by what
// this YAML parser resolves those to, and a filter asking for the same
// text has to ask for the same value. Spelling that rule out twice — once
// here, once in a hand-written grammar — is how they came to disagree.
func TypedScalar(text string) ([]byte, bool) {
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(text), &n); err != nil || n.Kind != yaml.DocumentNode || len(n.Content) != 1 {
		return nil, false
	}
	s := n.Content[0]
	if s.Kind != yaml.ScalarNode || s.Style != 0 || s.Value != text ||
		s.LineComment != "" || s.HeadComment != "" || s.FootComment != "" || n.HeadComment != "" {
		return nil, false
	}
	switch s.ShortTag() {
	case "!!bool", "!!int", "!!float":
	default:
		return nil, false
	}
	var v any
	if err := s.Decode(&v); err != nil {
		return nil, false
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	return b, true
}

// yamlScalar renders decoded YAML values back as text, recursing into
// lists and mappings.
//
// The timestamp case is a backstop rather than the path taken:
// frontmatterMap retags every timestamp node a string before decoding, so
// a value that reached here as a time.Time came from somewhere that did
// not, and the one spelling ochakai chooses for itself is the one SPEC §5
// defines (domain.FormatInstant).
func yamlScalar(v any) any {
	switch v := v.(type) {
	case time.Time:
		return domain.FormatInstant(v)
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = yamlScalar(v[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = yamlScalar(e)
		}
		return out
	}
	return v
}

// scalarText renders a decoded YAML scalar as the text a producer wrote,
// reporting false for a mapping or a list — a collection is not a scalar
// misspelled, so there is nothing to read it as.
//
// It exists because SPEC §4.1 gives title, description, resource, status,
// stale_after, runtime and computation no YAML type, and
// §11 lets a consumer refuse a document only for unparseable frontmatter
// or a missing type. `title: 2026` and `status: 3` are documents ochakai
// must take (design doc 0079); this is what it takes them as.
func scalarText(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case bool:
		return strconv.FormatBool(v), true
	case int:
		return strconv.Itoa(v), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case uint64:
		return strconv.FormatUint(v, 10), true
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64), true
	case nil:
		return "", true
	}
	return "", false
}

// Frontmatter returns a document's frontmatter as a plain map, which is
// what the store indexes (design doc 0046 §3.11). Values come back the
// way the rest of this package reads them — a timestamp keeps the
// spelling its producer wrote (frontmatterMap) — so the index says what
// the document says, which is what `fm.stale_after` matches against.
//
// Server-owned keys are dropped: they are not in a stored document
// (design doc 0043 §2.2), and a filter that could match on one would be
// asking the index about provenance, which is the ledgers' answer. The
// claim under ClaimKey is not one of them — it is an ordinary key of the
// stored document, and indexing what a document said about itself is not
// indexing what this instance observed. Nothing queries it: `fm.` names
// the keys OKF defines (design doc 0047), and this is ochakai's own.
//
// A document whose frontmatter will not parse yields an empty map rather
// than an error. Storing an entry never depends on being able to index
// it: the document is the truth, and an index that cannot be built from
// it is a gap in querying, not a reason to refuse a write.
func Frontmatter(doc []byte) map[string]any {
	fm, _, ok := splitFrontmatter(string(NormalizeText(doc)))
	if !ok || fm == "" {
		return map[string]any{}
	}
	raw, err := frontmatterMap([]byte(fm))
	if err != nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		if serverOwnedKeys[k] {
			continue
		}
		out[k] = yamlScalar(v)
	}
	return out
}

// parseDoc parses one OKF document, also returning the frontmatter type
// verbatim so the caller can report an unusable one. k.Type is "" when the
// frontmatter carries no type a knowledge entry can hold.
//
// Frontmatter keys fall into three groups. Envelope keys \u2014 every key OKF
// v0.2 defines (domain.EnvelopeKeys: the base fields, sources and
// usage_window, the lifecycle pair, and the Attested Computation contract)
// \u2014 map to Knowledge fields. Server-owned keys (generated, verified,
// x-ochakai-created-by, and the v0.1 spellings timestamp / verified_by /
// verified_at) map to no field \u2014 provenance comes from authentication
// (design doc 0009) \u2014 and move under ClaimKey, where they are the
// document's claim rather than this instance's observation
// (MoveServerKeys). Everything else is a producer-defined extension key (OKF SPEC
// §4.1) and is kept as-is in attrs, so a foreign key survives a round-trip
// at its original top-level position — a key named attrs included,
// which older ochakai exports wrote and which is read as any other key
// since 0.9.0.
//
// No id is read here. A concept's id is its path (SPEC §2, design doc
// 0075) and every caller has one — the bundle path, or the address a
// write is aimed at — so Doc.ID is the caller's to fill in. `id` in
// frontmatter used to be an envelope key that set it, which meant a
// producer's own `id` was swallowed at one door and ignored at the
// others; it is an extension key like any other now.
//
// A malformed envelope value never costs the document: it is dropped and
// reported as a note, which the importer prints separately from its skip
// count (design doc 0036 §3.4).
//
// The one thing read out of the trust family is whether a verified key is
// present at all: under SPEC §5.3 that, not the status, is what says a
// concept was confirmed, so it decides how "stable" lands here (design doc
// 0036 §3.4). Its actors and timestamps are still not read into a ledger:
// they become a claim beside it, which nothing derives trust from.
func parseDoc(doc []byte) (*Doc, string, []string, error) {
	s := strings.TrimPrefix(string(doc), "\ufeff")
	// OKF specifies UTF-8 markdown but not line endings; normalize CRLF so
	// the delimiter scan below works on bundles authored on Windows.
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return nil, "", nil, fmt.Errorf("not an OKF document: missing --- frontmatter")
	}
	rest := strings.TrimPrefix(s, "---\n")
	end := strings.Index(rest, "\n---\n")
	var fmPart, body string
	switch {
	case strings.HasPrefix(rest, "---\n"): // empty frontmatter
		body = rest[len("---\n"):]
	case end >= 0:
		fmPart, body = rest[:end+1], rest[end+len("\n---\n"):]
	case strings.HasSuffix(rest, "\n---"): // document ends at the delimiter
		fmPart = rest[:len(rest)-len("---")]
	default:
		return nil, "", nil, fmt.Errorf("not an OKF document: unterminated frontmatter")
	}

	raw, err := frontmatterMap([]byte(fmPart))
	if err != nil {
		return nil, "", nil, fmt.Errorf("invalid frontmatter: %w", err)
	}
	var notes []string
	// SPEC §4.1 gives none of these keys a YAML type, and §11 makes an
	// unparseable frontmatter or a missing type the only reasons a
	// consumer may refuse a document — so `title: 2026` is a title a
	// producer wrote without quotes, not a broken document (design doc
	// 0079). The scalar is read as the text it is written as, with a
	// note; only a collection where a scalar belongs is dropped, because
	// there is no text to read it as.
	str := func(key string) string {
		v, ok := raw[key]
		if !ok || v == nil {
			return ""
		}
		scalar := yamlScalar(v)
		if s, ok := scalar.(string); ok {
			return s
		}
		s, ok := scalarText(scalar)
		if !ok {
			notes = append(notes, fmt.Sprintf("%s is not a scalar; dropped", key))
			return ""
		}
		notes = append(notes, fmt.Sprintf("%s is not a string; read as %q", key, s))
		return s
	}
	var fm struct {
		typ, resource, title, description, status, statusNote, staleAfter string
		runtime, computation                                              string
	}
	for _, f := range []struct {
		key string
		dst *string
	}{
		{"type", &fm.typ}, {"resource", &fm.resource},
		{"title", &fm.title}, {"description", &fm.description},
		{"status", &fm.status}, {StatusNoteKey, &fm.statusNote},
		{"stale_after", &fm.staleAfter},
		{"runtime", &fm.runtime}, {"computation", &fm.computation},
	} {
		*f.dst = str(f.key)
	}
	var tags []string
	if v, ok := raw["tags"]; ok && v != nil {
		switch v := yamlScalar(v).(type) {
		case []any:
			for i, t := range v {
				// An empty entry is an absent one (SPEC §11.2), not a tag
				// and not worth a note.
				if absent(t) {
					continue
				}
				if _, wasString := t.(string); wasString {
					tags = append(tags, t.(string))
					continue
				}
				// Not a string: a number is the tag its producer wrote, a
				// mapping and an empty entry are not tags at all.
				if s, ok := scalarText(t); ok && s != "" {
					notes = append(notes, fmt.Sprintf("tags[%d] is not a string; read as %q", i, s))
					tags = append(tags, s)
					continue
				}
				notes = append(notes, fmt.Sprintf("tags[%d] is not a tag; dropped", i))
			}
		default:
			// One value where a list was expected is a list of one
			// (SPEC §11.2), and the spec says in so many words not to
			// split it at commas: "tags: sales, orders" is one tag. A
			// bundle written for a reader that did split it says so in
			// a note, since its tags arrive as one string.
			s, ok := scalarText(v)
			if !ok {
				notes = append(notes, "tags is neither a list nor a scalar; dropped")
				break
			}
			if s = strings.TrimSpace(s); s != "" {
				tags = append(tags, s)
				if strings.Contains(s, ",") {
					notes = append(notes, fmt.Sprintf("tags is one string, read as the one tag %q: "+
						"OKF does not split it at commas (SPEC §11.2); write a list for several", s))
				}
			}
		}
	}

	var attrs map[string]any
	setAttr := func(key string, v any) {
		if attrs == nil {
			attrs = map[string]any{}
		}
		attrs[key] = yamlScalar(v)
	}
	for key, v := range raw {
		switch key {
		case "type", "resource", "title", "description", "tags", "status", StatusNoteKey, "stale_after",
			"sources", "usage_window", "runtime", "parameters", "computation", "executor", "attester":
			// envelope, extracted above and below
		default:
			// Server-owned keys (serverOwnedKeys) never come from the
			// payload — the v0.1 spellings among them are still read, and
			// still ignored, so bundles written before v0.2 import
			// unchanged (SPEC Appendix B). The unprefixed names ochakai
			// used to write (created_by, status_note, received,
			// rejected_*) are not among them: they are this document's
			// own extension keys (decision 0164).
			if !serverOwnedKeys[key] {
				setAttr(key, v)
			}
		}
	}
	// The frontmatter type is the type, verbatim (design doc 0023): what
	// YAML yields, untrimmed — a plain scalar comes back trimmed because
	// YAML trims it, a quoted one keeps its spaces, a block scalar its
	// lines. OKF sets no line, length or character limit on a type, so
	// nothing here does (decision 0167). Only a type that names no kind
	// (whitespace alone, SPEC §3.2) or cannot be text (a NUL spelled as an
	// escape) is no type.
	typ := domain.Type(fm.typ)
	if !domain.ValidType(typ) {
		typ = ""
	}

	_, hasVerified := raw["verified"]
	if !hasVerified {
		// A v0.1 document says the same thing with the flat keys.
		_, hasVerified = raw["verified_at"]
	}
	// The lifecycle value arrives unaltered: ochakai's vocabulary is OKF's
	// (design doc 0043 §3.2), so a producer's stable stays stable whether
	// or not anyone confirmed it. The trust signal rides beside it in
	// Doc.Verified rather than colliding with it, which is what forced the
	// old reading of an unconfirmed stable as a draft.
	// A value OKF does not define is kept as written and is not stable
	// (SPEC §5.4, decision 0163); the note is the warning a validator MAY
	// give, not a change to what is stored. Written means what YAML
	// yields: a plain scalar comes back trimmed because YAML trims it, a
	// quoted one keeps its spaces, a block scalar keeps its lines — OKF
	// limits none of that, so nothing here does (decision 0166). Only
	// the empty string is absence (SPEC §11.2), and absence stays unset
	// rather than becoming stable here: OKF's default is applied where
	// the value is read (domain.LifecycleOf), so the parser reports what
	// the document says, and this one says nothing.
	status := domain.Status(fm.status)
	if status != "" && !domain.DefinedStatus(status) {
		notes = append(notes, fmt.Sprintf("status %q is not one OKF defines (%s); kept as written, and not stable",
			fm.status, domain.StatusesHint()))
	}
	// A stale_after that is not an instant is never fresh (SPEC §5.5):
	// dropping it would read as no expiry at all. It reads as
	// domain.StaleAfterMalformed — due now, and shown as malformed — and
	// the producer's text stays in the stored document.
	if fm.staleAfter = strings.TrimSpace(fm.staleAfter); !domain.ValidInstant(fm.staleAfter) {
		notes = append(notes, fmt.Sprintf("stale_after %q is not %s; read as %s, which is stale now (SPEC §5.5)",
			fm.staleAfter, domain.InstantsHint, domain.StaleAfterMalformed))
		fm.staleAfter = domain.StaleAfterMalformed
	}

	sources, n := sourcesFrom(raw["sources"])
	notes = append(notes, n...)
	window, n := windowFrom(raw["usage_window"], "usage_window")
	notes = append(notes, n...)
	params, n := parametersFrom(raw["parameters"])
	notes = append(notes, n...)
	exec, n := executorFrom(raw["executor"])
	notes = append(notes, n...)
	att, n := attesterFrom(raw["attester"])
	notes = append(notes, n...)
	// SPEC §10.2 requires runtime on an Attested Computation, and what it
	// asks of a consumer when one is missing is that nothing about the
	// concept be shown as attested — not that the document be refused,
	// which §11 rules out for a shape issue (decision 0162). ochakai shows
	// nothing as attested in the first place, so the concept is kept and
	// the gap is said, the way every other shape issue is.
	if domain.EqualType(typ, domain.TypeComputations) && fm.runtime == "" {
		notes = append(notes, "an Attested Computation without a runtime is not attestable: "+
			"no consumer can tell how to run it or what its parameters mean (SPEC §10.2); kept as written")
	}

	// What was received, with the keys this instance owns moved under
	// ClaimKey: the document is stored as its writer wrote it (design doc
	// 0046 §2.2), the fields above are the index derived from it, and what
	// the document said about who generated and confirmed it stays in the
	// bytes as a claim rather than being destroyed.
	stored, claimed, claim := MoveServerKeys(NormalizeText([]byte(s)))
	if claim != nil {
		setAttr(ClaimKey, claim)
	}
	if key := ServerKeyLeft(stored); key != "" {
		return nil, "", nil, fmt.Errorf("the frontmatter says %s in a shape ochakai cannot keep apart from its own record "+
			"(a flow mapping, {…}): served as written it would claim a confirmation nobody here made. "+
			"Write the frontmatter as one key per line, or leave %s out", key, key)
	}

	return &Doc{
		Verified:    hasVerified,
		Claimed:     claimed,
		Type:        typ,
		Title:       fm.title,
		Description: fm.description,
		Resource:    fm.resource,
		Tags:        tags,
		Sources:     sources,
		UsageWindow: window,
		Status:      status,
		StatusNote:  fm.statusNote,
		StaleAfter:  fm.staleAfter,
		Runtime:     fm.runtime,
		Parameters:  params,
		Computation: fm.computation,
		Executor:    exec,
		Attester:    att,
		Attrs:       attrs,
		Body:        strings.TrimSpace(body),
		Doc:         string(stored),
	}, fm.typ, notes, nil
}

// The v0.2 family readers. All of them follow the same rule: never reject
// the document (SPEC's conformance section tells consumers to accept a
// concept without rejecting it, and design doc 0036 §3.12 fixed the same
// granularity), drop what cannot be read, and return a note so the
// importer can say what it did rather than reinterpreting in silence.
//
// Every value goes through yamlScalar first: YAML types an unquoted date,
// so last_modified and the usage_window bounds arrive as time.Time and
// have to come back as the plain day the producer wrote.

func mapOf(v any) (map[string]any, bool) {
	m, ok := yamlScalar(v).(map[string]any)
	return m, ok
}

func strOf(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func windowFrom(v any, where string) (*domain.UsageWindow, []string) {
	if v == nil {
		return nil, nil
	}
	m, ok := mapOf(v)
	if !ok {
		return nil, []string{fmt.Sprintf("%s is not a mapping of from/to; dropped", where)}
	}
	w := &domain.UsageWindow{From: strOf(m, "from"), To: strOf(m, "to")}
	var notes []string
	for _, f := range []struct {
		name string
		dst  *string
	}{{"from", &w.From}, {"to", &w.To}} {
		if !domain.ValidInstant(*f.dst) {
			notes = append(notes, fmt.Sprintf("%s.%s %q is not %s; dropped", where, f.name, *f.dst, domain.InstantsHint))
			*f.dst = ""
		}
	}
	if w.From == "" && w.To == "" {
		return nil, notes
	}
	return w, notes
}

// sourceKeys is the closed set SPEC §5.1 defines: the keys ochakai reads
// into fields of its own, which is what lets four surfaces describe one
// shape — the form editor and the tool schema are built from them
// (design doc 0036 §3.5). A producer key inside a source mapping is not
// one of them and is not dropped either: extraKeys carries it through
// untouched, because the document is the stored form and a key discarded
// here is a key no later release can recover (design doc 0043 §3.6).
var sourceKeys = map[string]bool{
	"resource": true, "id": true, "title": true, "author": true,
	"usage_count": true, "last_modified": true, "usage_window": true,
}

// listOf reads a list-valued family (SPEC §11.2): a list is itself, one
// mapping where a list belongs is a list of one, and an empty string is
// an absent key. ok is false for anything else.
func listOf(v any) ([]any, bool) {
	switch v := yamlScalar(v).(type) {
	case []any:
		return v, true
	case map[string]any:
		return []any{v}, true
	case string:
		return nil, strings.TrimSpace(v) == ""
	}
	return nil, false
}

// absent reports whether a list entry is one SPEC §11.2 reads as not
// there at all: null, or an empty string.
func absent(v any) bool {
	s, isString := v.(string)
	return v == nil || isString && s == ""
}

func sourcesFrom(v any) ([]domain.Source, []string) {
	if v == nil {
		return nil, nil
	}
	list, ok := listOf(v)
	if !ok {
		return nil, []string{"sources is not a list; dropped"}
	}
	var out []domain.Source
	var notes []string
	for i, item := range list {
		if absent(item) {
			continue
		}
		m, ok := item.(map[string]any)
		if !ok {
			notes = append(notes, fmt.Sprintf("sources[%d] is not a mapping; dropped", i))
			continue
		}
		s := domain.Source{
			Resource: strOf(m, "resource"),
			ID:       strOf(m, "id"),
			Title:    strOf(m, "title"),
			Author:   strOf(m, "author"),
		}
		if s.Resource == "" {
			notes = append(notes, fmt.Sprintf("sources[%d] names no resource; dropped", i))
			continue
		}
		if lm := strOf(m, "last_modified"); lm != "" {
			if domain.ValidInstant(lm) {
				s.LastModified = lm
			} else {
				notes = append(notes, fmt.Sprintf("sources[%d].last_modified %q is not %s; dropped", i, lm, domain.InstantsHint))
			}
		}
		if n, ok := intFrom(m["usage_count"]); ok && n >= 0 {
			s.UsageCount = &n
		} else if m["usage_count"] != nil {
			notes = append(notes, fmt.Sprintf("sources[%d].usage_count is not a non-negative whole number; dropped", i))
		}
		w, wn := windowFrom(m["usage_window"], fmt.Sprintf("sources[%d].usage_window", i))
		s.UsageWindow, notes = w, append(notes, wn...)
		s.Extra = extraKeys(m, sourceKeys)
		out = append(out, s)
	}
	return out, notes
}

var (
	parameterKeys = map[string]bool{"name": true, "type": true, "required": true}
	executorKeys  = map[string]bool{"resource": true, "receipt": true}
	attesterKeys  = map[string]bool{"resource": true}
)

func parametersFrom(v any) ([]domain.Parameter, []string) {
	if v == nil {
		return nil, nil
	}
	list, ok := listOf(v)
	if !ok {
		return nil, []string{"parameters is not a list; dropped"}
	}
	var out []domain.Parameter
	var notes []string
	for i, item := range list {
		if absent(item) {
			continue
		}
		m, ok := item.(map[string]any)
		if !ok {
			notes = append(notes, fmt.Sprintf("parameters[%d] is not a mapping; dropped", i))
			continue
		}
		p := domain.Parameter{Name: strOf(m, "name"), Type: strOf(m, "type")}
		if !p.Valid() {
			notes = append(notes, fmt.Sprintf("parameters[%d] needs both a name and a type; dropped", i))
			continue
		}
		var n string
		p.Required, n = requiredFrom(m["required"], i)
		if n != "" {
			notes = append(notes, n)
		}
		p.Extra = extraKeys(m, parameterKeys)
		out = append(out, p)
	}
	return out, notes
}

// requiredFrom reads parameters[i].required, which defaults to false
// (SPEC §10.2). A YAML boolean is the value; the words true and false
// written as strings read as what they say, and anything else as the
// default — each of those with a note, because a required parameter read
// as optional is a contract quietly loosened.
func requiredFrom(v any, i int) (bool, string) {
	switch r := v.(type) {
	case nil:
		return false, ""
	case bool:
		return r, ""
	case string:
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "true":
			return true, fmt.Sprintf("parameters[%d].required is the string %q, not a boolean; read as true", i, r)
		case "false":
			return false, fmt.Sprintf("parameters[%d].required is the string %q, not a boolean; read as false", i, r)
		case "":
			return false, ""
		}
	}
	return false, fmt.Sprintf("parameters[%d].required %v is not a boolean; read as false, the default (SPEC §10.2)", i, v)
}

func executorFrom(v any) (*domain.Executor, []string) {
	if v == nil {
		return nil, nil
	}
	m, ok := mapOf(v)
	if !ok {
		return nil, []string{"executor is not a mapping; dropped"}
	}
	e := &domain.Executor{Resource: strOf(m, "resource"), Extra: extraKeys(m, executorKeys)}
	switch r := m["receipt"].(type) {
	case []any:
		for _, f := range r {
			if s, ok := f.(string); ok && strings.TrimSpace(s) != "" {
				e.Receipt = append(e.Receipt, strings.TrimSpace(s))
			}
		}
	case string:
		// A single-field receipt written as a bare scalar rather than a
		// one-item list; SPEC §11's permissive reading says take it.
		if strings.TrimSpace(r) != "" {
			e.Receipt = []string{strings.TrimSpace(r)}
		}
	}
	// SPEC §10.2 names only runtime as REQUIRED; of executor it says
	// "`resource` names run instructions or code" and "`receipt` declares
	// the fields a run must return", with no requirement word on either.
	// The resource is what makes the key mean anything at all — an
	// executor naming nothing to run is not a contract — but a missing
	// receipt is a missing optional field, which §11 forbids rejecting
	// for (design doc 0079). ochakai used to cite §10.2 for a rule §10.2
	// does not state.
	if !e.Valid() {
		return nil, []string{"executor needs a resource (the run instructions or code); dropped"}
	}
	return e, nil
}

func attesterFrom(v any) (*domain.Attester, []string) {
	if v == nil {
		return nil, nil
	}
	m, ok := mapOf(v)
	if !ok {
		return nil, []string{"attester is not a mapping; dropped"}
	}
	a := &domain.Attester{Resource: strOf(m, "resource"), Extra: extraKeys(m, attesterKeys)}
	if !a.Valid() {
		return nil, []string{"attester needs a resource (SPEC §10.2); dropped"}
	}
	return a, nil
}

// intFrom reads a whole number however the decoder typed it: YAML gives
// int, and a value that has been through JSONB comes back float64.
func intFrom(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

// extraKeys collects the producer-defined keys of a structured object —
// everything the spec does not name (SPEC §4.1). They are kept rather
// than dropped: the document is the stored form, so a key discarded here
// is a key no later release can recover (design doc 0043 §3.6).
//
// Nothing is reported, because nothing was reinterpreted. A note is for a
// value read differently than written (design doc 0036 §3.4), and a key
// carried through untouched is not one.
func extraKeys(m map[string]any, known map[string]bool) domain.Extra {
	var extra domain.Extra
	for k, v := range m {
		if known[k] {
			continue
		}
		if extra == nil {
			extra = domain.Extra{}
		}
		extra[k] = yamlScalar(v)
	}
	return extra
}

// NotAConcept reports whether a `.md` document is one OKF SPEC §3.2
// rule 2 says is not a concept: it has no frontmatter at all, or a
// frontmatter that parses as a mapping and names no `type` — absent,
// null, an empty string or an empty list, which §11.2 reads as absent.
// Such a file "does not affect conformance" (§3.2, §11.1): a README.md,
// an AGENTS.md or a SKILL.md sits in a bundle as itself, so ochakai
// stores it as a file at its own `.md` path and hands the same bytes
// back (decision 0162).
//
// Everything else answers false, and is a concept or a refusal rather
// than a file: a non-empty `type` makes a concept (rule 1), and a
// frontmatter block that does not parse — unterminated, not YAML, not a
// mapping — is the shape §11.1 makes non-conformant, which a write is
// refused for and an import renames rather than stores at `.md`.
func NotAConcept(doc []byte) bool {
	s := string(NormalizeText(doc))
	if !strings.HasPrefix(s, "---\n") {
		return true
	}
	fm, _, ok := splitFrontmatter(s)
	if !ok {
		return false
	}
	raw, err := frontmatterMap([]byte(fm))
	if err != nil {
		return false
	}
	switch v := yamlScalar(raw["type"]).(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	}
	return false
}

// CarriesType reports whether a document's frontmatter names a type
// ochakai can hold, which is what makes it a concept (SPEC §3.2 rule 1).
// A markdown file without one is not a malformed concept — it is a file
// that happens to be markdown, and a bundle that carried one gets it
// back (design doc 0046 §3.2).
//
// It parses rather than greps: "type:" inside a fenced block in the body
// is prose, and the answer decides whether the bytes are stored as an
// entry or as a file.
func CarriesType(doc []byte) bool {
	d, _, err := Parse(doc)
	return err == nil && strings.TrimSpace(string(d.Type)) != ""
}
