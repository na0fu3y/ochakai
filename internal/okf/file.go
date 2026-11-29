package okf

import (
	"path"
	"sort"
	"strings"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// Files in OKF bundles (design docs 0008, 0013). The OKF spec is
// silent on non-markdown files — nothing forbids them, consumers must be
// permissive, and only the index.md / log.md *filenames* are reserved.
// Four rules keep ochakai consistent with that world:
//
//   - Attribution is reference-driven first: a file belongs to the entry
//     whose body links to it, wherever the file sits. Foreign bundles
//     keep their own layouts.
//   - ochakai's canonical export layout is the entry-named directory,
//     "<id>/<name>" next to "<id>.md" — everything about an entry lives
//     in its OKF namespace, and `<name>` relative links render on
//     GitHub. Sharing the directory with hierarchical child entries is
//     harmless: concept parsers ignore non-md files, and file
//     names may not end in .md.
//   - The canonical layout also reads backwards (design doc 0013): a
//     non-markdown file no body references, sitting at "<id>/<name>"
//     for an entry in the bundle, attaches to that entry. Data files next
//     to a concept document — a seeds.txt, an expected-results CSV —
//     round-trip without requiring a body link.
//   - A foreign file goes back where it came from, because that is where
//     it is: a file's path is its address (design doc 0046 §3.3), so
//     body links that use the original location keep working
//     byte-for-byte without a second field recording the difference.

// FilePath returns the bundle path for one file. It is the
// file's own path, and falls back to the canonical layout for a
// caller that composed one in memory without a path.
func FilePath(id string, att *domain.File) string {
	if att.Path != "" {
		return att.Path
	}
	return id + "/" + att.Name
}

// AttributedFile is one image found in a bundle, attributed to the
// entry whose body references it.
type AttributedFile struct {
	ID   string
	Name string // filename (last segment of Path)
	Path string // bundle path — the file's address, kept so it round-trips
	Data []byte
}

// resolveFiles walks each entry's body markdown links and collects
// the bundle files they reference: relative links resolve against the
// concept document's directory (its id), /-rooted links against the
// bundle root (both OKF SPEC §5 forms). A second pass attributes by the
// canonical namespace (design doc 0013): an unreferenced non-markdown
// file at "<id>/<name>" attaches to the bundle's entry <id>. Only files
// that pass the file allowlist (sniffed bytes, not *.md) and fit
// the size limit attach; everything else is left for the skip report.
// The returned used set holds the consumed bundle paths.
func resolveFiles(files map[string][]byte, concepts []*domain.Knowledge) (atts []AttributedFile, used map[string]bool) {
	used = map[string]bool{}
	index := map[string][]byte{}
	for p, data := range files {
		index[cleanPath(p)] = data
	}
	seen := map[*domain.Knowledge]map[string]bool{}
	attach := func(k *domain.Knowledge, p string, data []byte) {
		name := path.Base(p)
		if seen[k] == nil {
			seen[k] = map[string]bool{}
		}
		if seen[k][name] || domain.ValidateFile(name, len(data)) != nil {
			return
		}
		if _, err := domain.DetectFileMediaType(data); err != nil {
			return
		}
		seen[k][name] = true
		used[p] = true
		atts = append(atts, AttributedFile{ID: k.ID, Name: name, Path: p, Data: data})
	}
	for _, k := range concepts {
		// The same reading of the body the store gives it (design doc
		// 0046 §3.3): inline and reference-style links and images, code
		// excluded, targets percent-decoded (SPEC §6).
		for _, p := range domain.FilesFromBody(k.ID, k.Body) {
			data, exists := index[p]
			if !exists || strings.HasSuffix(strings.ToLower(p), ".md") {
				continue
			}
			attach(k, p, data)
		}
	}
	// Canonical-namespace pass: reference-driven attribution won, so only
	// still-unclaimed files are considered, in stable path order.
	byDir := map[string]*domain.Knowledge{}
	for _, k := range concepts {
		byDir[k.ID] = k
	}
	rest := make([]string, 0, len(index))
	for p := range index {
		rest = append(rest, p)
	}
	sort.Strings(rest)
	for _, p := range rest {
		if used[p] || strings.HasSuffix(strings.ToLower(p), ".md") {
			continue
		}
		if k, ok := byDir[path.Dir(p)]; ok {
			attach(k, p, index[p])
		}
	}
	sort.Slice(atts, func(i, j int) bool {
		if atts[i].ID != atts[j].ID {
			return atts[i].ID < atts[j].ID
		}
		return atts[i].Name < atts[j].Name
	})
	return atts, used
}
