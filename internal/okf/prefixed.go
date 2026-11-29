package okf

import (
	"reflect"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The names ochakai wrote into documents before it prefixed its own keys
// (decision 0164), and the names it writes now. These maps are for one
// job: moving a base's own stored documents onto the new names
// (RenameRetiredKeys). Nothing reads a document by the old names any
// more — arriving in a document, each is a producer's extension key.
var (
	// retiredTopKeys are top-level keys.
	retiredTopKeys = map[string]string{
		"received":    ClaimKey,
		"status_note": StatusNoteKey,
		"created_by":  CreatedByKey,
	}
	// retiredEventKeys are keys inside a generated mapping and inside each
	// verified entry — this instance's own, not the ones under a claim,
	// which are what some document asserted and stay as it wrote them.
	retiredEventKeys = map[string]string{
		"via":      "x-ochakai-via",
		"producer": "x-ochakai-producer",
	}
)

// RenameRetiredKeys moves a document ochakai stored itself onto the key
// names it writes now: received, status_note and created_by at the top
// level, via and producer inside generated and each verified entry. It
// reports whether anything changed.
//
// It is meant for a base's own bytes — the stored documents and the
// revisions recorded before the rename — where every one of those keys
// was written by this instance or read by it as its own: a stored
// `received` is the claim block MoveServerKeys wrote, and a stored
// `status_note` was read back into the status note column, whoever typed
// it. Applied to a document from outside it would take a producer's keys
// for ochakai's, which is why only the store's migration calls it.
//
// It is the same surgery the rest of this file does: the key's own token
// is rewritten where it stands, and every other byte — values, comments,
// order, quoting — stays. A key whose new name is already present is
// left alone rather than made a duplicate. And it checks its own work:
// the result must parse to exactly the original with the keys renamed,
// or the document comes back as it was. A document whose frontmatter the
// surgery cannot address (mappingKeys) is returned unchanged too.
func RenameRetiredKeys(doc []byte) ([]byte, bool) {
	fm, rest, ok := splitFrontmatter(string(doc))
	if !ok || fm == "" {
		return doc, false
	}
	pairs, ok := mappingKeys(fm)
	if !ok {
		return doc, false
	}
	var edits []keyEdit
	edits = append(edits, renameIn(pairs, retiredTopKeys)...)
	for i := 0; i+1 < len(pairs); i += 2 {
		switch v := pairs[i+1]; pairs[i].Value {
		case "generated":
			if v.Kind == yaml.MappingNode {
				edits = append(edits, renameIn(v.Content, retiredEventKeys)...)
			}
		case "verified":
			if v.Kind == yaml.SequenceNode {
				for _, e := range v.Content {
					if e.Kind == yaml.MappingNode {
						edits = append(edits, renameIn(e.Content, retiredEventKeys)...)
					}
				}
			}
		}
	}
	if len(edits) == 0 {
		return doc, false
	}
	out, ok := applyKeyEdits(fm, edits)
	if !ok || !renamedAsExpected(fm, out) {
		return doc, false
	}
	return []byte("---\n" + out + "---\n" + rest), true
}

// keyEdit is one key token to rewrite: where the parser says the key
// starts (1-based line and column, as YAML counts them), and the name it
// becomes.
type keyEdit struct {
	line, col int
	from, to  string
}

// renameIn lists the edits for one mapping's keys. A key whose new name
// the mapping already holds is skipped: renaming it would write a
// duplicate key, which is a document that no longer parses.
func renameIn(content []*yaml.Node, names map[string]string) []keyEdit {
	present := map[string]bool{}
	for i := 0; i+1 < len(content); i += 2 {
		present[content[i].Value] = true
	}
	var out []keyEdit
	for i := 0; i+1 < len(content); i += 2 {
		k := content[i]
		if to, ok := names[k.Value]; ok && !present[to] {
			out = append(out, keyEdit{line: k.Line, col: k.Column, from: k.Value, to: to})
		}
	}
	return out
}

// applyKeyEdits rewrites each key token in place. The token must be
// exactly where the parser put it — plain, or single- or double-quoted —
// or nothing is rewritten at all. Columns count characters, as the
// parser does, so a key after multi-byte text on its line is still found.
func applyKeyEdits(fm string, edits []keyEdit) (string, bool) {
	lines := strings.Split(fm, "\n")
	// Right to left within a line, so an earlier edit does not move a
	// later one's column.
	sort.Slice(edits, func(i, j int) bool {
		if edits[i].line != edits[j].line {
			return edits[i].line < edits[j].line
		}
		return edits[i].col > edits[j].col
	})
	for _, e := range edits {
		if e.line < 1 || e.line > len(lines) {
			return "", false
		}
		line := []rune(lines[e.line-1])
		at := e.col - 1
		if at < 0 || at > len(line) {
			return "", false
		}
		head, tail := string(line[:at]), string(line[at:])
		matched := false
		for _, tok := range []string{e.from, `"` + e.from + `"`, "'" + e.from + "'"} {
			if strings.HasPrefix(tail, tok) {
				lines[e.line-1] = head + e.to + tail[len(tok):]
				matched = true
				break
			}
		}
		if !matched {
			return "", false
		}
	}
	return strings.Join(lines, "\n"), true
}

// renamedAsExpected reports whether after says what before says with the
// retired keys renamed, and nothing else changed.
func renamedAsExpected(before, after string) bool {
	var a, b map[string]any
	if yaml.Unmarshal([]byte(before), &a) != nil || yaml.Unmarshal([]byte(after), &b) != nil {
		return false
	}
	renameMap(a, retiredTopKeys)
	if g, ok := a["generated"].(map[string]any); ok {
		renameMap(g, retiredEventKeys)
	}
	if vs, ok := a["verified"].([]any); ok {
		for _, v := range vs {
			if m, ok := v.(map[string]any); ok {
				renameMap(m, retiredEventKeys)
			}
		}
	}
	return reflect.DeepEqual(a, b)
}

func renameMap(m map[string]any, names map[string]string) {
	for from, to := range names {
		v, ok := m[from]
		if !ok {
			continue
		}
		if _, taken := m[to]; taken {
			continue
		}
		delete(m, from)
		m[to] = v
	}
}
