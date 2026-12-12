package domain

import (
	"maps"
	"slices"
	"strings"
	"unicode"
)

// PathFieldKeys are the top-level frontmatter keys whose values name a
// path (OKF SPEC §6.2): resource, sources[].resource, computation,
// executor.resource, attester.resource and superseded_by (§5.4). A value there is an absolute
// URL, a bundle-relative path beginning with "/", or a path relative to
// the concept's own directory — the same three forms a body link takes,
// read by the same rules.
var PathFieldKeys = []string{"resource", "sources", "computation", "executor", "attester", SupersededByKey}

// SupersededByKey is the path from a deprecated concept to the one that
// replaces it (OKF SPEC §5.4). ochakai keeps it among the document's own
// keys rather than in a column of its own: it is read, rewritten by a
// move and asked by fm., and nothing else here acts on it.
const SupersededByKey = "superseded_by"

// PathMove is one rename a move performs, as bundle paths: either one
// object (Old "metrics/revenue.md") or everything under a directory (Old
// "metrics/revenue/", with its trailing slash).
type PathMove struct {
	Old, New string
}

// ConceptMoves are the renames moving one concept performs: its own
// document, and each file that went with it from its namespace (design
// doc 0075 §5) — files maps the old bundle path of each to its new one,
// as the move found them.
//
// One rename per file rather than one for the namespace directory,
// because a path under the namespace may name a concept, which a
// one-concept move leaves where it is, and a value naming it has to keep
// naming it. Only what really moved says which (RewriteBodyFileLinks
// reads body links the same way).
func ConceptMoves(oldID, newID string, files map[string]string) []PathMove {
	moves := make([]PathMove, 0, 1+len(files))
	moves = append(moves, PathMove{Old: ConceptPath(oldID), New: ConceptPath(newID)})
	for _, old := range slices.Sorted(maps.Keys(files)) {
		moves = append(moves, PathMove{Old: old, New: files[old]})
	}
	return moves
}

// PrefixMoves is the rename moving a directory performs: everything
// under it (design doc 0132).
func PrefixMoves(oldPrefix, newPrefix string) []PathMove {
	return []PathMove{{Old: oldPrefix + "/", New: newPrefix + "/"}}
}

// MovePathValue rewrites one path-valued field of the concept at id so it
// follows moves, and reports whether it changed. A value that names
// something a move carried comes back bundle-absolute, the form a move
// cannot reinterpret — the rule body links follow (RewriteBodyLinks).
//
// absolutize is for the concept that moved itself: its relative values
// were written against the directory it used to sit in (id is that old
// id), so each one comes back absolute whether or not its target moved,
// or it would start meaning something else in the new directory
// (AbsolutizeBodyLinks says the same of its body).
//
// A URL, an empty value and a path that climbs out of the bundle are left
// alone, and so, in practice, is a scope descriptor in sources[].resource
// ("all queries in BigQuery project X"): read as a relative path it names
// nothing a move carries, and only a value a move carries is rewritten.
func MovePathValue(id, value string, moves []PathMove, absolutize bool) (string, bool) {
	target, frag := splitFragment(strings.TrimSpace(value))
	if target == "" || schemeRe.MatchString(target) {
		return value, false
	}
	// A value is a URI reference (SPEC §6): it is compared decoded, and
	// what a move writes back is encoded the way a target must be.
	p, ok := resolvePath(id, DecodeTarget(target))
	if !ok {
		return value, false
	}
	p = Normalize(p)
	for _, m := range moves {
		switch {
		case strings.HasSuffix(m.Old, "/") && strings.HasPrefix(p, m.Old):
			return "/" + EncodeTarget(m.New+strings.TrimPrefix(p, m.Old)) + frag, true
		case p == m.Old:
			return "/" + EncodeTarget(m.New) + frag, true
		}
	}
	if absolutize && looksLikeRelativePath(target) {
		return "/" + EncodeTarget(p) + frag, true
	}
	return value, false
}

// PathFieldLinks is the other half of the bundle graph (SPEC §6.4): an
// edge from the concept at k.ID to each concept one of its path fields
// names — resource, sources[].resource, computation, executor.resource,
// attester.resource and superseded_by. A value addresses a concept when
// it resolves (SPEC §6) to a .md path in the bundle; a URL, a file and a
// path outside the bundle do not, and neither does a scope descriptor in
// sources[].resource ("all queries in BigQuery project X"), which is
// told apart by the whitespace a URI reference may not hold unencoded.
//
// The edge's text is the field it came from, spelled the way SPEC §6.2
// spells it: there is no anchor text to carry, and the key is what says
// which relationship the edge is — superseded_by reads as itself.
func PathFieldLinks(k *Knowledge) []Link {
	var links []Link
	add := func(key, value string) {
		value = strings.TrimSpace(value)
		if value == "" || strings.ContainsFunc(value, unicode.IsSpace) {
			return
		}
		target := Normalize(resolveTarget(k.ID, value))
		if target == "" || target == k.ID {
			return
		}
		l := Link{Target: target, Text: key}
		if !slices.Contains(links, l) {
			links = append(links, l)
		}
	}
	add("resource", k.Resource)
	for _, s := range k.Sources {
		add("sources[].resource", s.Resource)
	}
	add("computation", k.Computation)
	if k.Executor != nil {
		add("executor.resource", k.Executor.Resource)
	}
	if k.Attester != nil {
		add("attester.resource", k.Attester.Resource)
	}
	if v, ok := k.Attrs[SupersededByKey].(string); ok {
		add(SupersededByKey, v)
	}
	return links
}

// DeriveLinks is every edge the bundle graph has out of k (SPEC §6.4):
// the links its body makes, then the concepts its path fields name. It
// is what the links column holds, and so what linked_from and links_to
// answer from.
func DeriveLinks(k *Knowledge) []Link {
	links := LinksFromBody(k.ID, k.Body)
	for _, l := range PathFieldLinks(k) {
		if !slices.Contains(links, l) {
			links = append(links, l)
		}
	}
	return links
}

// looksLikeRelativePath tells a relative path from the other things a
// path-valued field may hold. Rewriting a value because it named
// something that moved needs no such test — only a path can name one —
// but absolutizing every value of the moved concept would turn a scope
// descriptor ("all queries in BigQuery project X") or a bare warehouse
// name ("project.dataset.table") into a path nobody wrote. So only a
// value that says it is a path — no whitespace, and "./", "../" or a
// directory in it — is absolutized; a bare "eq.py" is left as written.
func looksLikeRelativePath(target string) bool {
	if strings.HasPrefix(target, "/") || strings.ContainsAny(target, " \t\n") {
		return false
	}
	return strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") || strings.Contains(target, "/")
}
