package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/store"
)

// Directory browsing (design docs 0014, 0016): the human-facing
// complement to search. IDs are full bundle paths, and this reads that
// hierarchy one level at a time; the root is the top-level segments.
// Not a search — no usage is recorded: walking the tree to see what
// exists is not the demand signal search hits measure.

// BrowseResult is one level of the tree: the subdirectories, concepts and
// files directly under the prefix — the three sections the index.md OKF
// SPEC §8 describes carries (design doc 0046 §3.7).
type BrowseResult struct {
	Dirs      []store.DirCount      `json:"dirs,omitempty"`
	Concepts  []store.BrowseConcept `json:"concepts,omitempty"`
	Files     []store.BrowseFile    `json:"files,omitempty"`
	Truncated bool                  `json:"truncated,omitempty"`

	// Cursor is where the next page resumes, absent on the last one —
	// the same contract every other listing has (design doc 0068 §2.1).
	// It travels beside Truncated rather than replacing it: the flag is
	// in the frozen contract, still true of the page it describes, and
	// removing it is 1.0's work (design doc 0101 §3).
	Cursor string `json:"cursor,omitempty"`
}

// browseListing names this listing inside a cursor, so one from another
// listing — or from another directory — is refused rather than resuming
// somewhere surprising (design doc 0050 §2.1).
const browseListing = "bundle"

// Browse lists one page of one level of the knowledge hierarchy: the
// subdirectories, concepts and files directly under prefix ("" is the
// root). prefix accepts "a/b" or "a/b/"; cursor is empty for the first
// page and otherwise the one the previous page returned.
func (s *Service) Browse(ctx context.Context, prefix, cursor string) (*BrowseResult, error) {
	prefix, err := normalizePrefix(prefix)
	if err != nil {
		return nil, err
	}
	if prefix != "" {
		prefix += "/"
	}
	after, err := decodeBrowseCursor(cursor, prefix)
	if err != nil {
		return nil, err
	}
	// A level is three lists assembled by three queries, none of which
	// takes the search filter, so the scope goes down into them (design
	// doc 0109 §4). A directory the caller can see nothing under
	// disappears rather than showing as empty — its name is part of what
	// a boundary hides — and a directory they can see part of is counted
	// by that part.
	sc, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	if !sc.Everything() && len(sc.Read) == 0 {
		return &BrowseResult{}, nil
	}
	lvl, err := s.Store.Browse(ctx, prefix, after, sc.Read)
	if err != nil {
		return nil, err
	}
	if len(lvl.Dirs) > 0 {
		paths := make([]string, len(lvl.Dirs))
		for i, d := range lvl.Dirs {
			paths[i] = prefix + d.Name
		}
		described, err := s.Store.DirectoryDescriptions(ctx, paths)
		if err != nil {
			return nil, err
		}
		for i := range lvl.Dirs {
			lvl.Dirs[i].Description = described[paths[i]]
		}
	}
	return &BrowseResult{
		Dirs: lvl.Dirs, Concepts: lvl.Concepts, Files: lvl.Files,
		Truncated: lvl.Truncated, Cursor: nextBrowseCursor(prefix, lvl),
	}, nil
}

// decodeBrowseCursor reads a cursor back as a position in this level.
// The directory travels inside it because a level is a listing per
// prefix: resuming "sales/" from a cursor that walked "glossary/" would
// silently skip rows in both.
func decodeBrowseCursor(cursor, prefix string) (*store.BrowseAfter, error) {
	after, err := decodeCursor(cursor, browseListing, []cursorKey{keyText, keyText})
	if err != nil || after == nil {
		return nil, err
	}
	if after.ID != prefix {
		return nil, Invalidf("cursor belongs to the listing of %q; it cannot resume %q",
			dirName(after.ID), dirName(prefix))
	}
	return &store.BrowseAfter{Concepts: after.Keys[0], Files: after.Keys[1]}, nil
}

// nextBrowseCursor packs where each kind stopped, or "" when neither had
// rows behind it — the absence is how a caller learns the level is done
// (design doc 0068 §2.1).
func nextBrowseCursor(prefix string, lvl *store.Level) string {
	if !lvl.MoreConcepts && !lvl.MoreFiles {
		return ""
	}
	// A kind that ran out is packed as absent, so the next page does not
	// ask its query again. The two runs end independently, which is why
	// one cursor carries two positions rather than one.
	var concepts, files *string
	if lvl.MoreConcepts {
		concepts = &lvl.Concepts[len(lvl.Concepts)-1].ID
	}
	if lvl.MoreFiles {
		files = &lvl.Files[len(lvl.Files)-1].Path
	}
	return encodeCursor(browseListing, []*string{concepts, files}, prefix)
}

// dirName spells a level for a person: the root has no name of its own,
// and every other prefix carries the trailing slash the store keys by.
func dirName(prefix string) string {
	if prefix == "" {
		return "the bundle root"
	}
	return strings.TrimSuffix(prefix, "/")
}

// normalizePrefix cleans one path prefix, for every surface that takes
// one — browsing a directory and scoping a search to it (design doc 0041)
// must agree on what a path is, or a directory the tree can open would be
// rejected as a filter. NFC because stored ids are (design doc 0022) and
// a path pasted from a macOS filesystem arrives decomposed; no trailing
// slash because "a/b/" and "a/b" name the same directory. The empty
// prefix is the root, and valid.
// NormalizePrefix is normalizePrefix for callers outside this package —
// the archive face reads a bundle path as a subtree scope, and what a
// scope means has to be decided in one place (design doc 0015 §2).
func NormalizePrefix(p string) (string, error) { return normalizePrefix(p) }

func normalizePrefix(p string) (string, error) {
	p = domain.Normalize(strings.TrimSuffix(p, "/"))
	if !domain.ValidIDPrefix(p) {
		return "", Invalidf(`invalid prefix %q (slug segments separated by "/")`, p)
	}
	return p, nil
}

// IndexDocument renders one directory as the index.md OKF SPEC §8
// defines (design doc 0046 §3.7). It is the same listing Browse
// returns — one level, subdirectories with counts, entries with their
// descriptions, files with their size and type, cut off at the same
// limit — in the shape the format already has a place for.
//
// The files carry a heading and the other two do not. A subdirectory
// line ends in "/" and a concept line does not, so those two read
// unambiguously as one list; a file line would not, and the heading is
// where the reader is told which kind they are looking at. It also
// leaves every index.md of a bundle that holds no loose files
// byte-for-byte as it was.
//
// Two representations of one thing, at one address: a caller that wants
// to render the tree asks for JSON, a caller that wants the file gets
// the file. The JSON is not a second surface, it is the same listing
// without asking a browser to parse markdown.
func (s *Service) IndexDocument(ctx context.Context, prefix string) ([]byte, error) {
	// The document is one level, whole as far as the cap reaches: SPEC §8
	// gives index.md no way to say "continued", so the markdown keeps the
	// truncation note it has always had and the JSON is the
	// representation that pages (design doc 0101 §4).
	res, err := s.Browse(ctx, prefix, "")
	if err != nil {
		return nil, err
	}
	dir, err := normalizePrefix(prefix)
	if err != nil {
		return nil, err
	}
	var dirs, concepts []okf.IndexLine
	for _, d := range res.Dirs {
		noun := "concepts"
		if d.Count == 1 {
			noun = "concept"
		}
		// What somebody wrote the directory is for, when anybody has
		// (decision 0154); otherwise how much is in it, which is the
		// honest line nobody had to write.
		desc := d.Description
		if desc == "" {
			desc = fmt.Sprintf("%d %s", d.Count, noun)
		}
		dirs = append(dirs, okf.IndexLine{Text: d.Name + "/", Target: d.Name + "/index.md", Description: desc})
	}
	for _, e := range res.Concepts {
		name := e.ID
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		title := e.Title
		if title == "" {
			title = name // the filename is the name (design doc 0022)
		}
		concepts = append(concepts, okf.IndexLine{Text: title, Target: name + ".md", Description: e.Description})
	}
	// A file is listed by the name it lives under, described by what it
	// is: OKF's §8 line wants a description, and for a file the honest
	// one is its media type and size rather than prose nobody wrote.
	var files []okf.IndexLine
	for _, f := range res.Files {
		files = append(files, okf.FileIndexLine(f.Name, f.MediaType, f.Size))
	}
	var notes []string
	if res.Truncated {
		// The cut-off says so in the document. A listing that stops
		// silently is a listing that misdescribes the directory
		// (design doc 0014's decision, now visible to whoever reads
		// the file rather than only to whoever read the JSON).
		notes = append(notes, fmt.Sprintf("_This listing was cut off at %d concepts._", store.MaxBrowseEntries))
	}
	// The root carries what the bundle says about itself (SPEC §8.1).
	var meta string
	if dir == "" {
		if meta, err = s.Store.BundleMetadata(ctx); err != nil {
			return nil, err
		}
	}
	return okf.IndexDocument(dir, meta, []okf.IndexSection{
		{Lines: dirs}, {Lines: concepts}, {Heading: okf.FileSection, Lines: files},
	}, notes...), nil
}

// LogDocument renders a subtree's history as the log.md OKF SPEC §9
// defines (design doc 0046 §3.8): date-grouped, newest first.
//
// It publishes an instance ledger, which is why an import skips it: the
// history of what happened here is this instance's observation, exactly
// as generated and verified are (design doc 0009). Publishing it makes
// it readable by whoever holds the bundle; reading it back would make it
// a claim anyone could assert.
func (s *Service) LogDocument(ctx context.Context, prefix string, limit int) ([]byte, error) {
	prefix, err := normalizePrefix(prefix)
	if err != nil {
		return nil, err
	}
	limit, err = checkedLimit(limit, MaxLogLines, MaxLogLines)
	if err != nil {
		return nil, err
	}
	rows, err := s.scopedRevisionsUnder(ctx, prefix, limit)
	if err != nil {
		return nil, err
	}
	return RenderLog(prefix, rows), nil
}

// LogRows is LogDocument's listing without the rendering: the same
// changes under the same path, for the caller that wants to draw its
// own history rather than read OKF's (design doc 0046 §3.8).
//
// The structured form of a generated file is the same thing the file
// says — that is what "two representations at one address" means. It
// used to be the ledger of the *one concept* named by the directory,
// which made the JSON at a directory or at the root a 404 while the
// markdown beside it answered; the per-object ledger has its own
// address now (§3.5's `?history`).
func (s *Service) LogRows(ctx context.Context, prefix string, limit int) ([]store.LogRow, error) {
	prefix, err := normalizePrefix(prefix)
	if err != nil {
		return nil, err
	}
	limit, err = checkedLimit(limit, MaxLogLines, MaxLogLines)
	if err != nil {
		return nil, err
	}
	return s.scopedRevisionsUnder(ctx, prefix, limit)
}

// RenderLog is the log.md of one directory, given the ledger rows under
// it. Split from the read above because the export renders the same
// file from a snapshot of its own (design doc 0046 §3.8), and a log.md
// whose shape depended on which caller asked would be two formats — the
// same reason the index.md renderer is shared.
//
// prefix is already normalized, and is both the title and the directory
// the links are relative to — this file is written into it. The root's
// document is titled for what it is; every other one is titled by its
// path, which is what a reader extracting the bundle sees above the list.
func RenderLog(prefix string, rows []store.LogRow) []byte {
	title := "Update Log"
	if prefix != "" {
		title = prefix
	}
	lines := make([]okf.LogLine, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, okf.LogLine{
			At: r.ChangedAt, Change: r.Change, Path: r.Path, Title: r.Title, By: r.ChangedBy,
			Note: r.Note,
		})
	}
	return okf.LogDocument(title, prefix, lines)
}

// ObjectHistory is the changes to the one object at a bundle path — the
// ledger behind ?history (design doc 0046 §3.5), for a file as much as
// for a concept. ErrNotFound when nothing ever happened at the path,
// because a history of an object that never existed is not an empty
// history.
func (s *Service) ObjectHistory(ctx context.Context, path string, limit int) ([]store.LogRow, error) {
	limit, err := checkedLimit(limit, MaxLogLines, MaxLogLines)
	if err != nil {
		return nil, err
	}
	path = domain.Normalize(path)
	sc, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	// Refused before the store when neither reading of the path is in
	// scope. The concept reading widens nothing but the one address a
	// grant is named after: id p/growth is under p/growth and its path
	// p/growth.md is not, and every other markdown path is under a grant
	// exactly when its id is.
	if id, isMarkdown := domain.ConceptID(path); !sc.MayRead(path) && (!isMarkdown || !sc.MayRead(id)) {
		return nil, store.ErrNotFound
	}
	rows, err := s.Store.ListRevisionsAt(ctx, path, limit)
	if err != nil {
		return nil, err
	}
	// Which reading applies is the row's to say: a file at p/growth.md
	// stays outside a grant on p/growth.
	rows = scopeRows(sc, rows, logRowAddress)
	if len(rows) == 0 {
		return nil, store.ErrNotFound
	}
	return rows, nil
}

// scopedRevisionsUnder is the ledger under a directory with the rows the
// caller may not read removed. A log line names a path and a title, so
// the generated log.md is a listing like any other and is narrowed like
// one (design doc 0109 §4).
//
// The limit is applied by the store before the scope is, so a caller
// with a narrow grant under a busy directory can see fewer than limit
// lines while more exist. That is the same shape as the truncation the
// document already carries, and closing it would mean paging the ledger
// in the store on behalf of a filter the store does not have.
func (s *Service) scopedRevisionsUnder(ctx context.Context, prefix string, limit int) ([]store.LogRow, error) {
	rows, err := s.Store.ListRevisionsUnder(ctx, prefix, limit)
	if err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	return scopeRows(sc, rows, logRowAddress), nil
}

// logRowAddress is what a read scope is checked against for one ledger
// row: a concept's id, which is what Get checks, and a file's own path.
// Checking a concept's path instead hid the concept named after a
// granted directory — p/growth.md is not under p/growth, though the
// concept p/growth is (a concept and a directory may share a name,
// design doc 0075 §2).
func logRowAddress(r store.LogRow) string {
	if id, ok := domain.ConceptID(r.Path); ok && r.Concept {
		return id
	}
	return r.Path
}

// MaxLogLines bounds a generated history the way the tree listing is
// bounded: a log is for reading, and a directory with a hundred thousand
// changes under it does not become more readable by containing all of
// them. The whole ledger is still there — ask a narrower path.
//
// The export applies it per directory too, so a log.md in an archive
// says the same thing the one at its address says.
const MaxLogLines = 1000
