// Package restapi serves /api/v1 so users can build their own web UIs
// (the bundled one lives in internal/webui). It is a superset of the MCP
// tools: the same read, write and usage operations plus the bulk export
// endpoint that makes no sense as an agent tool call, and human-facing
// endpoints (the reserved bundle files, the links_to reverse lookup)
// that stay off MCP by
// design (agents get search/get_context instead; design doc 0015 records
// the per-surface policy). The CLI covers this whole surface; the spec is
// committed at api/openapi.yaml.
//
// One object has one address: /api/v1/bundle/{path}, a concept at
// <id>.md (design doc 0046 §3.5). What is not an object of the bundle is
// addressed outside it — a ranking at /api/v1/search, a judgment at
// /api/v1/review, a measurement at /api/v1/usage.
package restapi

import (
	"context"
	// v1 writes the responses and keeps writing them: design doc 0122
	// moved what this package *reads*, and v2's marshaler differs in
	// ways the frozen wire would feel. The alias keeps which is which
	// visible at every call site rather than in the import block alone.
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/na0fu3y/ochakai/internal/agent"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/service"
	"github.com/na0fu3y/ochakai/internal/store"
)

// exportBatch is how many concepts the exporter holds at once. Small
// enough that a knowledge base of any size costs the same peak memory;
// large enough that the round trips disappear against the transfer.
const exportBatch = 100

// writeBundleArchive streams a subtree of the bundle as OKF: the tar.gz
// a caller asks for with Accept: application/gzip. The root is the whole
// knowledge base, which is what GET /api/v1/export was until design doc
// 0046 §3.5 folded it here — an archive is the bundle at a path, so it is
// answered at the address of that path rather than at an endpoint named
// after the act of downloading. `prefix` has already been normalized.
//
// Your knowledge is yours.
// archiveFilename names an archive after the subtree it carries, with
// the path's separators folded to hyphens so the name is one word on
// every filesystem. The whole bundle is "ochakai-okf.tar.gz", unchanged.
//
// This is the ASCII half of the name, and it is only half because an id
// is any valid UTF-8 (domain.validSegment) — which for this product's
// first audience means the subtree is usually spelled in Japanese
// (G5). Folding those characters to hyphens the way the unsafe ASCII
// ones are folded is what design doc 0134 exists to prevent: "営業"
// left nothing behind and came out as "ochakai-okf-.tar.gz", one
// hyphen from the whole-base name, and "teams/成長" came out as
// "ochakai-okf-teams.tar.gz" — an archive of one directory claiming to
// be the archive of every directory beside it. So a character that is
// not ASCII is percent-encoded rather than dropped: it stays uglier
// than the Japanese, and it stays true. archiveDisposition puts the
// unescaped name beside this one for the clients that can read it.
func archiveFilename(prefix string) string {
	if prefix == "" {
		return "ochakai-okf.tar.gz"
	}
	var safe strings.Builder
	for _, r := range prefix {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			safe.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			safe.WriteRune(r + ('a' - 'A'))
		case r < utf8.RuneSelf:
			safe.WriteByte('-')
		default:
			pctEncode(&safe, string(r))
		}
	}
	name := strings.Trim(safe.String(), "-")
	if name == "" {
		// Every character folded away, which ASCII alone can still do:
		// a directory named "_" leaves nothing. The name has to keep
		// saying "part of a base" even when it can no longer say which
		// part, because the whole point is that it is not the backup.
		name = "subtree"
	}
	return "ochakai-okf-" + name + ".tar.gz"
}

// archiveDisposition is the whole Content-Disposition header: the ASCII
// name every client understands, and — where it would say more — the
// exact one, as RFC 6266's filename* (which browsers have preferred over
// filename since IE9).
//
// Emitted only where the fold lost something, so the whole base and a
// subtree the ASCII name already spells exactly send the byte-identical
// header they sent before. No header name is added: filename* is a
// parameter of a Content-Disposition that is already counted
// (docs/surface.md, HEADER).
func archiveDisposition(prefix string) string {
	disp := `attachment; filename="` + archiveFilename(prefix) + `"`
	if prefix == "" {
		return disp
	}
	exact := "ochakai-okf-" + strings.ReplaceAll(prefix, "/", "-") + ".tar.gz"
	if exact == archiveFilename(prefix) {
		return disp
	}
	var enc strings.Builder
	pctEncode(&enc, exact)
	return disp + "; filename*=UTF-8''" + enc.String()
}

// pctEncode writes s percent-encoded to everything outside RFC 3986's
// unreserved set, which is a subset of RFC 8187's attr-char and so is
// safe both inside filename* and inside a quoted filename.
func pctEncode(b *strings.Builder, s string) {
	const unreserved = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	for _, c := range []byte(s) {
		if strings.IndexByte(unreserved, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(b, "%%%02X", c)
	}
}

func writeBundleArchive(w http.ResponseWriter, r *http.Request, svc *service.Service, prefix string) {
	// Every read below comes from one snapshot. Streaming means the id
	// list, the file metadata and the concepts are read at
	// different moments, and a write landing between them produces an
	// archive that disagrees with its own index — an index.md naming a
	// file that is not there, a concept that moved appearing twice or
	// not at all. The archive would look fine.
	// Parsed before the snapshot: a rejected parameter should not
	// have held a pooled connection open, however briefly.
	withFiles, err := queryBool(r.URL.Query(), "files", true)
	if err != nil {
		writeError(w, err)
		return
	}
	// The whole bundle stays the administrator's, and a subtree is
	// available to whoever may read it (design doc 0134). What made the
	// archive an administrator's operation was that a part of a base and
	// the whole of one arrived looking identical — same root index.md,
	// same filename — so a partial one could be kept as a backup and
	// found wanting on the day it was restored. The archive says which
	// it is now, in the two places its reader meets it, and the reason
	// to refuse the part went with it. Nothing new is disclosed: an
	// archive of a subtree carries what its caller could already fetch
	// one concept at a time.
	if err := svc.MayArchive(r.Context(), prefix); err != nil {
		writeError(w, err)
		return
	}
	snap, err := svc.Store.BeginExport(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	defer snap.Close(context.WithoutCancel(r.Context()))
	// index.md files need every id, but only the id, title and
	// description — never a body.
	rows, err := snap.IndexRows(r.Context(), prefix)
	if err != nil {
		writeError(w, err)
		return
	}
	var atts []domain.File
	if withFiles {
		// Metadata only; bytes are pulled one file at a time below.
		if atts, err = snap.FileMeta(r.Context(), prefix); err != nil {
			writeError(w, err)
			return
		}
	}
	// The generated index.md files list the concepts and the files that
	// sit beside them (design doc 0046 §3.7). With ?files=false
	// there are no file bytes to carry, and an index naming files the
	// archive does not contain would describe a bundle nobody received.
	// What the bundle says about itself and what its directories are
	// for travel too (SPEC §8.1, decision 0154): an archive's index.md
	// says what the one at its address says.
	meta, err := snap.BundleMetadata(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	described, err := snap.DirectoryDescriptions(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	indexes := okf.Indexes(rows, atts, prefix, meta, described) // also sorts rows by id
	ids := make([]string, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}

	// Past this point the status is already sent, so a failure can only
	// truncate the stream. Everything that can fail cheaply — the
	// listings above — has already run; everything below is logged,
	// because a silently short archive is the worst possible outcome
	// for the backup this endpoint exists to serve.
	w.Header().Set("Content-Type", "application/gzip")
	// The name says what is inside, because the person who meets this
	// archive again is reading a filename rather than unpacking it
	// (design doc 0134). A whole base keeps the name it has always had.
	w.Header().Set("Content-Disposition", archiveDisposition(prefix))
	tgz := okf.NewTarGzWriter(w, time.Now())
	written := make(map[string]bool, len(ids)+len(indexes))
	fail := func(what string, err error) {
		svc.Log.Error("export truncated after the response began",
			"at", what, "error", err, "files_written", len(written))
	}
	add := func(p string, data []byte) error {
		if err := tgz.Add(p, data); err != nil {
			return err
		}
		written[p] = true
		return nil
	}
	// Sorted so the archive's file order is stable across runs: map
	// iteration order is not an ordering. The bytes still differ run to
	// run — every tar header carries the export's timestamp — so this
	// buys a diffable listing, not a checksum.
	indexPaths := make([]string, 0, len(indexes))
	for path := range indexes {
		indexPaths = append(indexPaths, path)
	}
	sort.Strings(indexPaths)
	for _, path := range indexPaths {
		if err := add(path, indexes[path]); err != nil {
			fail("index "+path, err)
			return
		}
		// The other file OKF reserves, beside the one that names the
		// directory's contents (design doc 0046 §3.8). This is what
		// makes the history portable: an archive that carried the
		// bundle but not what happened to it left the ledger reachable
		// only from the instance that holds it, and a purge (0031) is
		// the only thing that ever removes a row from it.
		//
		// One query per directory, bounded the same way the address is,
		// so a log.md in an archive says what the one at its address
		// says. Against a file's bytes — a round trip to GCS each — the
		// cost of these does not register.
		//
		// An import never reads them back (§2.3): the history of what
		// happened here is this instance's observation, published the
		// way generated and verified are (design doc 0009).
		dir := strings.TrimSuffix(strings.TrimSuffix(path, "index.md"), "/")
		log, err := snap.RevisionsUnder(r.Context(), dir, service.MaxLogLines)
		if err != nil {
			fail("history "+dir, err)
			return
		}
		if err := add(strings.TrimSuffix(path, "index.md")+"log.md", service.RenderLog(dir, log)); err != nil {
			fail("log "+dir, err)
			return
		}
	}
	// Concepts in batches: one batch in memory at a time. The snapshot
	// does hold a pooled connection for the length of the download —
	// the trade a point-in-time backup makes (see ExportSnapshot);
	// batching bounds the memory, not the connection.
	for start := 0; start < len(ids); start += exportBatch {
		end := min(start+exportBatch, len(ids))
		batch, err := snap.ListByIDs(r.Context(), ids[start:end])
		if err != nil {
			fail(fmt.Sprintf("concepts %d-%d", start, end), err)
			return
		}
		for i := range batch {
			doc, err := okf.Document(&batch[i])
			if err != nil {
				fail("render "+batch[i].ID, err)
				return
			}
			if err := add(batch[i].ID+".md", doc); err != nil {
				fail("write "+batch[i].ID, err)
				return
			}
		}
	}
	// Files go where they live: a file's path is its address (design doc
	// 0046 §3.3), so the archive is the layout, and body links that use
	// it keep working byte-for-byte. A path a concept document already
	// took is skipped rather than written twice — one address holds one
	// object, and the concept is the one that answers there.
	for i := range atts {
		a := &atts[i]
		if written[a.Path] {
			continue
		}
		data, err := snap.FileBytes(r.Context(), a.SHA256)
		if err != nil {
			fail("fetch file "+a.Path, err)
			return
		}
		if err := add(a.Path, data); err != nil {
			fail("write file "+a.Path, err)
			return
		}
	}
	if err := tgz.Close(); err != nil {
		fail("close", err)
	}
}

func Handler(svc *service.Service) http.Handler {
	mux := http.NewServeMux()

	// GET /api/v1/search?q=...&type=...&status=...&tag=...&source=...&prefix=...&limit=...
	//
	// Named for what it returns rather than for what it returns them
	// from. Every other read in this file answers with an object of the
	// bundle at the address it lives at; this one answers with a
	// *ranking*, which is ochakai's own and is nowhere in the bundle
	// (design doc 0046 §3.5, the same posture as 0033). Under the old
	// spelling /api/v1/knowledge it looked like the collection that
	// /api/v1/knowledge/{id} indexed into, and that reading was wrong in
	// both directions: the ranking is not the collection, and the
	// collection is addressed as the bundle.
	//
	// With sort=verified_at, lists by verification age (oldest first)
	// instead of searching — the feed for canary runs.
	// source narrows to the concepts citing one resource — the reverse of
	// sources[].resource (design doc 0037 §2.3) — and composes with a
	// query or with any sort. links_to is the other reverse lookup, the
	// one /api/v1/backlinks/{id} used to be a face of its own for: what
	// points at this concept. Neither needs a query; on their own they list
	// in address order and page with a cursor, which backlinks could not
	// do (design doc 0046 §3.5, 0050). prefix narrows to the concepts addressed
	// under a path, repeatable and OR-ed, for scoping a search to a team's
	// subtree and the shared one at once (design doc 0041).
	// cursor walks a listing past the limit — a listing has a total order
	// to resume from, a search has a ranking window and refuses it
	// (design doc 0050).
	mux.HandleFunc("GET /api/v1/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if err := rejectUnknownParams(q,
			"limit", "type", "status", "tag", "source", "links_to",
			"prefix", "created_by", "trust", "q", "sort", "cursor", "fm."); err != nil {
			writeError(w, err)
			return
		}
		limit, err := queryInt(q, "limit")
		if err != nil {
			writeError(w, err)
			return
		}
		f := store.Filter{
			Types:       domain.ToTypes(q["type"]),
			Statuses:    domain.ToStatuses(q["status"]),
			Tags:        q["tag"],
			Source:      q.Get("source"),
			LinksTo:     q.Get("links_to"),
			Prefixes:    q["prefix"],
			CreatedBy:   q["created_by"],
			Trust:       domain.ToTrusts(q["trust"]),
			Frontmatter: frontmatterFilter(q),
		}
		page, err := svc.SearchOrList(r.Context(), q.Get("q"), q.Get("sort"), q.Get("cursor"), f, limit)
		if err != nil {
			writeError(w, err)
			return
		}
		writeHits(w, r, svc, page)
	})

	// GET /api/v1/bundle/{path...} — the two files OKF reserves, at the
	// paths it reserves them at (design doc 0046 §§3.7-3.8).
	//
	//	.../index.md   one level of the tree, as SPEC §8 lists a directory
	//	.../log.md     the changes under that path, as SPEC §9 logs them
	//
	// Both are derived: ochakai already held a tree to walk and a
	// revision ledger, and served them at addresses of its own invention
	// (/api/v1/browse, /api/v1/revisions/{id}) in shapes of its own
	// invention. The format had names for both all along.
	//
	// Accept decides the representation, not the address: markdown is the
	// file, JSON is the same listing with the markdown left out — for the
	// web UI's tree, which should not have to parse a document to draw a
	// sidebar. A representation is not a second surface.
	//
	// Every other path is an object of the bundle — a concept at
	// <id>.md, a file at its own path — and this is the only address any
	// of them has (design doc 0046 §3.5).
	mux.HandleFunc("GET /api/v1/bundle/{path...}", func(w http.ResponseWriter, r *http.Request) {
		path := r.PathValue("path")
		q := r.URL.Query()
		// An archive is the bundle at a path: everything under it, as
		// OKF, in the layout it lives at (design doc 0046 §3.5). The
		// root is the whole knowledge base, which is what
		// GET /api/v1/export was. Paths inside the archive are not
		// re-rooted — an export of metrics/ imports back to metrics/,
		// because this is a copy of a subtree and not a move of one.
		if wantsArchive(r) {
			// history addresses a different object than the archive
			// (the object's own log.md, not this subtree's), so
			// combining them is a 400 rather than the archive silently
			// winning — the six representations of §4 get a precedence
			// order because they are representations of the same
			// thing; this is not that (design doc 0064 §2 item 2).
			if err := rejectOutOfModeParams(q, "with Accept: application/gzip", "files"); err != nil {
				writeError(w, err)
				return
			}
			// A reserved name is a file the bundle generates, not a
			// directory in it, so there is no subtree at this address to
			// archive — the same refusal the write face makes, for the
			// same reason. Without it the path normalized to a directory
			// nothing lives under and the caller got an empty archive
			// with a 200 on it.
			if refuseReserved(w, path, "so there is no subtree here to archive; ask the directory it sits in") {
				return
			}
			scope, err := service.NormalizePrefix(path)
			if err != nil {
				writeError(w, err)
				return
			}
			// A concept or a file is an object at its own address, not a
			// directory: NormalizePrefix accepts it — dots are legal
			// inside a segment, so "metrics/revenue.md" is a legal prefix
			// — and nothing lives beneath an object's own address, so the
			// same empty-archive-with-a-200 the reserved names got fixed
			// above is still open here for every other object.
			refused, err := refuseObjectAsArchive(w, r, svc, scope)
			if err != nil {
				writeError(w, err)
				return
			}
			if refused {
				return
			}
			writeBundleArchive(w, r, svc, scope)
			return
		}
		// ?history is the log.md of one object, at the object's own
		// address (design doc 0046 §3.5). It is where a concept's
		// history belongs: <id>/log.md put it inside a directory named
		// after the concept — a directory that need not exist — and
		// took the only spelling the *subtree* history had for its JSON,
		// which is why asking a directory or the root for one was a 404.
		//
		// A file has a history too (§3.1), and this addresses it the
		// same way: the ledger is keyed by path, so "what happened to
		// this object" is one question with one answer whichever kind
		// it is.
		if q.Has("history") {
			if err := rejectOutOfModeParams(q, "with ?history", "history", "limit"); err != nil {
				writeError(w, err)
				return
			}
			// Nothing ever happened to a file that is generated on
			// demand, and "nothing ever happened here" (404) reads as a
			// fact about the bundle rather than about the address. The
			// history of what these two files *report* is the log.md
			// beside them.
			if refuseReserved(w, path, "so it has no history of its own; log.md is the history of its directory") {
				return
			}
			writeObjectHistory(w, r, svc, path)
			return
		}
		// A directory's own address — the bundle root, or any path ending
		// in "/" — is its index, as a static file server answers it and
		// as SPEC §8's own example links a subdirectory (`subdir/`).
		// Before this it read as a file and answered 501 or 404
		// (design doc 0153).
		if path == "" || strings.HasSuffix(path, "/") {
			path += "index.md"
		}
		dir, base := splitReserved(path)
		switch base {
		case "index.md":
			if err := rejectOutOfModeParams(q, "on index.md", "cursor"); err != nil {
				writeError(w, err)
				return
			}
			if wantsJSON(r) {
				res, err := svc.Browse(r.Context(), dir, q.Get("cursor"))
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, res)
				return
			}
			// The document form does not page (design doc 0101 §4), and a
			// cursor it accepted and ignored would be the silence design
			// doc 0064 §2 closed everywhere else: the caller asked for a
			// page and would receive the first one.
			if q.Has("cursor") {
				writeError(w, service.Invalidf(
					"cursor pages the JSON listing; index.md as a document is one level whole, "+
						"so ask for it with Accept: application/json"))
				return
			}
			doc, err := svc.IndexDocument(r.Context(), dir)
			if err != nil {
				writeError(w, err)
				return
			}
			writeMarkdown(w, doc)
		case "log.md":
			if err := rejectOutOfModeParams(q, "on log.md", "limit"); err != nil {
				writeError(w, err)
				return
			}
			limit, err := queryInt(q, "limit")
			if err != nil {
				writeError(w, err)
				return
			}
			if wantsJSON(r) {
				// The same changes the document lists, structured. The
				// two representations of one address say one thing,
				// which is what put the per-object ledger at ?history
				// above rather than here.
				rows, err := svc.LogRows(r.Context(), dir, limit)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, changeLog{Changes: asChanges(rows)})
				return
			}
			doc, err := svc.LogDocument(r.Context(), dir, limit)
			if err != nil {
				writeError(w, err)
				return
			}
			writeMarkdown(w, doc)
		default:
			if err := rejectOutOfModeParams(q, "on a concept or file's own address"); err != nil {
				writeError(w, err)
				return
			}
			// Every other path is an object of the bundle: a concept at
			// its own path, or a file (design doc 0046 §3.5). A concept
			// is answered by the concept surface's own writer, so one
			// address serves both kinds and neither has a shape of its
			// own here.
			id, isMarkdown := strings.CutSuffix(path, ".md")
			if isMarkdown {
				k, err := svc.Get(r.Context(), id)
				if err == nil {
					w.Header().Set("ETag", etagOf(k))
					// The answer carries what the ETag does not cover:
					// the verifications that stand, and in the View the
					// trust tier and the files. A cache that kept it
					// would revalidate, hear that the document is the
					// same, and serve yesterday's tier.
					w.Header().Set("Cache-Control", "no-store")
					// Both file branches below already answer a matched
					// If-None-Match with a 304; a concept computed the
					// same ETag and never compared it (design doc 0064
					// §14.2, issue #470). The spec declared the header
					// for this GET as a whole, not just for a file.
					fresh, err := unmodified(r, k.ContentHash)
					if err != nil {
						writeError(w, err)
						return
					}
					if fresh {
						w.WriteHeader(http.StatusNotModified)
						return
					}
					// The document is what lives at a concept's address,
					// so it is what a plain GET gets — the answer a static
					// file server gives, and what OKF says anyone serving a
					// bundle serves (design doc 0153). The JSON View is
					// the structured form, asked for by name.
					if wantsJSON(r) {
						writeView(w, k)
					} else {
						writeDocument(w, http.StatusOK, k)
					}
					return
				}
				// A markdown path holds a concept, or a markdown file
				// that is not one — a README.md, OKF SPEC §3.2 — which
				// the file branches below serve byte for byte (decision
				// 0162). On a server with nowhere to keep file bytes
				// there is no such file, and the question was about a
				// concept: its 404 is the answer, never the 501 that
				// says this deployment holds no files.
				if !errors.Is(err, store.ErrNotFound) || svc.Store == nil || !svc.Store.HasBlobStore() {
					writeError(w, err)
					return
				}
			}
			// application/json on a file's own address answers metadata,
			// not bytes: the only way to read a file's sha256 without
			// downloading it (design doc 0064; the table at 0046 §3.5
			// already promised this column).
			if wantsJSON(r) {
				att, err := svc.GetFileMeta(r.Context(), path)
				if err != nil {
					writeError(w, err)
					return
				}
				w.Header().Set("ETag", `"`+att.SHA256+`"`)
				w.Header().Set("Cache-Control", "private, no-cache")
				fresh, err := unmodified(r, att.SHA256)
				if err != nil {
					writeError(w, err)
					return
				}
				if fresh {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				writeJSON(w, http.StatusOK, att)
				return
			}
			att, data, err := svc.GetFile(r.Context(), path)
			if err != nil {
				writeError(w, err)
				return
			}
			w.Header().Set("ETag", `"`+att.SHA256+`"`)
			w.Header().Set("Cache-Control", "private, no-cache")
			fresh, err := unmodified(r, att.SHA256)
			if err != nil {
				writeError(w, err)
				return
			}
			if fresh {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("Content-Type", mediaTypeHeader(att.MediaType))
			serveDefensively(w, att.MediaType, att.Name)
			_, _ = w.Write(data)
		}
	})

	// PUT and DELETE /api/v1/bundle/{path...} — the write face of the one
	// address space (design doc 0046 §3.5), and now the only one: the
	// second spelling of a concept's address, /api/v1/knowledge/{id}, is
	// gone. It read, wrote and deleted exactly what this face does, one
	// suffix away, which meant a client had to know which of two names
	// ochakai preferred for the same object and an id was a bundle path
	// with the `.md` filed off.
	//
	// A PUT is create-or-replace, and states what the object should say.
	// Whether something already held the address is not part of that
	// statement, so there is no POST beside it: existence is expressed by
	// the preconditions (0030), If-None-Match "*" for "only if free" and
	// If-Match for "only if it still says this".
	//
	// The reserved names are the one refusal the address itself makes:
	// they are generated from the bundle rather than stored in it, so a
	// write there is a conflict with what the address is (409). Every
	// other path is an object, and what it becomes is decided by the
	// bytes rather than by the caller — see below.
	//
	// ?dry_run=true asks what the write would do instead of doing it
	// (design doc 0061): the same body, the same preconditions, the same
	// refusals and the same Ochakai-Note headers, answered from the same
	// code the write runs — and nothing stored. The answer is
	// Ochakai-Plan. It is a query parameter and not a header because a
	// header a proxy drops turns a dry run into a write.
	for _, m := range []string{"PUT", "DELETE"} {
		// purge is DELETE's own parameter (api/openapi.yaml declares it
		// there and not on PUT): a PUT that carries it is a caller who
		// meant the two-step delete-then-purge and sent it to the wrong
		// verb, and that deserves the 400 rejectUnknownParams gives every
		// other misdirected parameter — not the silent no-op it was
		// before (issue #409). dry_run stays allowed on both: DELETE's
		// own handling below turns it into a more specific refusal than
		// "unknown query parameter" would.
		allowed := []string{"dry_run"}
		if m == "DELETE" {
			// note is DELETE's too, and it is what makes the removal a
			// ruling rather than housekeeping (design doc 0135): the
			// reason a reviewer turned the concept down, kept against the
			// tombstone and rendered by the §9 log. On the query string
			// because DELETE bodies are dropped in transit by some
			// proxies — the cost, said plainly, is that the reason reaches
			// an access log on deployments that keep one.
			allowed = append(allowed, "purge", "note")
		}
		mux.HandleFunc(m+" /api/v1/bundle/{path...}", func(w http.ResponseWriter, r *http.Request) {
			path := r.PathValue("path")
			if err := rejectUnknownParams(r.URL.Query(), allowed...); err != nil {
				writeError(w, err)
				return
			}
			// A PUT of a directory's index.md keeps what the listing
			// says each subdirectory is for, and nothing else: the listing
			// is generated from what the directory holds, and SPEC §8 has
			// no other place for a directory's description (decision
			// 0154). The answer is the index as it now reads. log.md, and
			// a DELETE of either, stay refused.
			if dir, base := splitReserved(path); r.Method == http.MethodPut && domain.IndexBundleName(base) {
				if err := rejectUnknownParams(r.URL.Query(), "dry_run"); err != nil {
					writeError(w, err)
					return
				}
				dry, err := queryBool(r.URL.Query(), "dry_run", false)
				if err != nil {
					writeError(w, err)
					return
				}
				body, ok := readBody(w, r, maxDocument, fmt.Sprintf("index.md exceeds %d bytes", maxDocument))
				if !ok {
					return
				}
				plan, err := svc.DescribeDirectories(r.Context(), dir, body, httpauth.Actor(r.Context()), dry)
				if err != nil {
					writeError(w, err)
					return
				}
				doc, err := svc.IndexDocument(r.Context(), dir)
				if err != nil {
					writeError(w, err)
					return
				}
				w.Header().Set(planHeader, plan)
				writeMarkdown(w, doc)
				return
			}
			if refuseReserved(w, path, "and a generated file is not one anybody writes") {
				return
			}
			actor := httpauth.Actor(r.Context())
			dry, err := queryBool(r.URL.Query(), "dry_run", false)
			if err != nil {
				writeError(w, err)
				return
			}
			// A markdown path holds a concept or a markdown file that is
			// not one, and which of the two a write makes is the bytes'
			// answer (OKF SPEC §3.2, decision 0162): frontmatter with a
			// `type` is a concept — the same document, the same
			// preconditions, the same answer — and a `.md` with no
			// frontmatter or no `type` is a file at that same path, a
			// README.md that leaves the bundle as it entered. Neither
			// replaces the other: a typeless body where a concept is, or
			// a concept where such a file is, is a 409. Anything else is
			// a file.
			id, isMarkdown := strings.CutSuffix(path, ".md")
			if r.Method == http.MethodDelete {
				// A delete has no plan to report — what it would do is
				// what its name says — and ignoring the parameter here
				// would remove the object of a caller who believed they
				// were asking. Refusing is the only safe reading.
				if dry {
					writeError(w, service.Invalidf("dry_run asks what a write would do; a delete has no plan beside it, so it is not accepted here"))
					return
				}
				// ?purge=true hard-deletes a concept that is already
				// soft-deleted, freeing its id (a tombstone still owns
				// the primary key, so a move onto it fails). Two calls,
				// deliberately: the first is reversible, the second is
				// not. Not on MCP — destroying history is a human
				// decision (design docs 0015, 0031). A file has no
				// tombstone to purge, so the parameter is a concept's —
				// and a file removed with it is simply removed, because
				// its one delete is already the irreversible one. The
				// fall-through runs whether or not purge was asked for:
				// answering 404 for an object that is there, because the
				// caller named a parameter that does not apply to it,
				// tells them it is gone when it is not.
				purge, err := queryBool(r.URL.Query(), "purge", false)
				if err != nil {
					writeError(w, err)
					return
				}
				// A `.md` holds a concept or a markdown file, never both
				// (the path is the row's key), so which one this delete
				// removes is read off what is there before anything else
				// is decided (decision 0162). Asking first is what keeps
				// the gap design doc 0064 §20.4 wrote down closed — a
				// typeless `.md` reaching DeleteFile through the concept
				// branch with its precondition unread: a file is known to
				// be a file here, and refuses the precondition below.
				if isMarkdown {
					switch ferr := markdownFileAt(r.Context(), svc, path); {
					case ferr == nil:
						isMarkdown = false
					case !errors.Is(ferr, store.ErrNotFound):
						writeError(w, ferr)
						return
					}
				}
				// A path that is not a concept's names a file, which
				// takes no precondition (design doc 0064 §20.4).
				if !isMarkdown {
					if err := refusePreconditions(r); err != nil {
						writeError(w, err)
						return
					}
				}
				// A note is a ruling on a concept, so the two places it
				// cannot land say so rather than accepting it and doing
				// nothing with it — the silent no-op issue #409 closed for
				// `purge` on PUT, one parameter over. A purge destroys the
				// tombstone the ruling would be written against, and a file
				// has no tombstone at all.
				if note := r.URL.Query().Get("note"); note != "" {
					switch {
					case purge:
						writeError(w, service.Invalidf(
							"note records why a concept was not accepted, and a purge destroys the "+
								"tombstone that would hold it: delete with the note first, then purge"))
						return
					case !isMarkdown:
						writeError(w, service.Invalidf(
							"note records why a concept was not accepted; %s is a file, which carries "+
								"no ruling", path))
						return
					}
				}
				switch {
				case isMarkdown && purge:
					// No If-Match here: purge is already the second,
					// irreversible call in a deliberate two-step sequence
					// (soft-delete, then purge), and asking for a fresh
					// ETag on the second step would tax it with the round
					// trip 0030 §3.5 avoids for the common case (design
					// doc 0064).
					err = svc.Purge(r.Context(), id, actor)
				case isMarkdown:
					ifMatch, perr := parseIfMatch(r)
					if perr != nil {
						writeError(w, perr)
						return
					}
					err = svc.Delete(r.Context(), id, actor, ifMatch, r.URL.Query().Get("note"))
				default:
					// A file — at its own path, or a markdown file at a
					// `.md` — and DeleteFile is the whole of the answer.
					err = svc.DeleteFile(r.Context(), path, actor)
				}
				if err != nil {
					writeError(w, err)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			// At a concept's address the body is an OKF document, which
			// is what a concept is (design doc 0043 §3.5). JSON there is
			// the one wrong guess worth naming: there is no typed write
			// surface beside the format, and stored as bytes it would
			// carry no frontmatter and be kept as a markdown *file*
			// called `x.md` — the silent wrong outcome. Only at a `.md`
			// path: JSON at
			// any other path is a caller storing a JSON file, which is
			// an object of the bundle like any other.
			if mt := r.Header.Get("Content-Type"); isMarkdown && strings.HasPrefix(mt, "application/json") {
				writeErrorBody(w, http.StatusUnsupportedMediaType, domain.CodeInvalid,
					"a concept is written as an OKF document (Content-Type: text/markdown), "+
						"not as JSON: the frontmatter is the metadata and the markdown is the body")
				return
			}
			body, ok := readBody(w, r, maxDocument, fmt.Sprintf("object exceeds %d bytes", maxDocument))
			if !ok {
				return
			}
			if isMarkdown && !okf.NotAConcept(body) {
				putEntry(w, r, svc, id, body, actor, dry)
				return
			}
			// Everything from here writes a file, which takes no
			// precondition (design doc 0064 §20.4). At a `.md` the caller
			// who sent one most likely meant the concept and left out its
			// `type`, so the refusal says that rather than talk about files.
			if err := refusePreconditions(r); err != nil {
				if isMarkdown {
					err = service.Invalidf("this document has no frontmatter `type`, so it is not a concept (OKF SPEC §3.2) "+
						"and would be stored as a file at %s, which takes no precondition — add the `type` to write the concept", path)
				}
				writeError(w, err)
				return
			}
			var (
				att              *domain.File
				created, changed bool
			)
			if dry {
				att, created, changed, err = svc.PlanFile(r.Context(), path, body, actor)
			} else {
				att, created, err = svc.PutFile(r.Context(), path, body, actor)
			}
			if err != nil {
				writeError(w, err)
				return
			}
			if dry {
				// Header only, for a file: unlike a concept, a real file
				// write does not compare the bytes it was handed against
				// the bytes that were there, so the fact exists on one of
				// the two paths and a field present on half of them is
				// worse than the header (design doc 0097 §4).
				w.Header().Set(planHeader, domain.PlanOf(created, changed))
				writeJSON(w, http.StatusOK, att)
				return
			}
			// The spec has declared this header on both 200 and 201 since
			// design doc 0064 (matching the concept PUT, which already
			// sets it); the file write never did (§14.3, issue #470).
			w.Header().Set("ETag", `"`+att.SHA256+`"`)
			status := http.StatusOK
			if created {
				status = http.StatusCreated
			}
			writeJSON(w, status, att)
		})
	}

	// The context-pack address is gone (design doc 0108): an agent's
	// read is search → get, with the concept's linked_from rows carrying
	// what the pack's reverse hop used to (design doc 0106).

	// POST /api/v1/review/{id...} {"ruling": ...} — a human's ruling on
	// the concept (design doc 0055 §3.1). It replaced three endpoints:
	// POST /api/v1/verify/{id}, POST /api/v1/reject/{id} and DELETE
	// /api/v1/reject/{id}.
	//
	// The three shared every structural property. Each appends to a
	// ledger and leaves the document alone — the lifecycle status, the
	// updated_at and the ETag all stay put, because ruling on knowledge
	// and publishing it are different acts (0043 §§3.2-3.3). Each is
	// recorded against the caller's identity, each answers with the
	// concept, and each is on the human surfaces and off MCP, because a
	// ruling is what a person does. What differed between them was the
	// value written. That is one operation with a parameter, spelled as
	// three because they arrived at three different times.
	//
	// Leaving the document alone has since stopped being true of one
	// case: verifying a draft publishes it, rewriting its status line to
	// stable before the verification is recorded, so its ETag moves
	// (decision 0157).
	//
	// One value is left. A rejection is a deletion carrying a reason
	// (design doc 0135), so the other ruling a curator makes is spelled
	// `DELETE ...?note=`, and "withdrawn" went with it: taking a ruling
	// back is a person putting the concept where it was.
	//
	// The face survives the shrinking because of what "verified" is:
	// it is why a ruling face has to exist at all rather than
	// being sugar over PUT: re-affirming a concept that was already
	// verified is the same act as verifying it the first time, and PUT
	// writes nothing when the content is unchanged, which left both
	// review feeds without an exit (design doc 0025 §6).
	//
	// It lives at a top-level path for the reason /usage does — a
	// "/review" suffix after the hierarchical {id...} would be
	// indistinguishable from an ID segment.
	mux.HandleFunc("POST /api/v1/review/{id...}", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		var in struct {
			Ruling string `json:"ruling"`
			Note   string `json:"note"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		id, actor := r.PathValue("id"), httpauth.Actor(r.Context())
		var k *domain.Knowledge
		var err error
		switch in.Ruling {
		case "verified":
			if in.Note != "" {
				writeError(w, service.Invalidf(
					`a verification carries no note: "%s" says the concept is right as it stands, and `+
						`anything to say about it belongs in the concept. To turn a concept down with a `+
						`reason, DELETE its address with ?note=`,
					in.Ruling))
				return
			}
			// The same opt-in precondition PUT and DELETE take: a
			// verification lands only on the version the caller read,
			// and a stale one is a 412 with nothing recorded.
			ifMatch, perr := parseIfMatch(r)
			if perr != nil {
				writeError(w, perr)
				return
			}
			k, err = svc.Verify(r.Context(), id, actor, ifMatch)
		default:
			// The arm above is the vocabulary; domain.Rulings is what
			// every surface quotes it as, so the refusal cannot name a
			// different set than the one the switch accepts.
			hint := ""
			if in.Ruling == "rejected" || in.Ruling == "withdrawn" {
				hint = ". A rejection is a deletion now: DELETE the concept's " +
					"address with ?note=<reason>, and undo one by putting the concept back"
			}
			writeError(w, service.Invalidf(
				`ruling must be one of %s, not %q%s`, strings.Join(domain.Rulings, ", "), in.Ruling, hint))
			return
		}
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("ETag", etagOf(k))
		writeView(w, k)
	})

	// GET /api/v1/usage/{id...} — how often the concept was actually used
	// (search hits, fetches, outcomes). The measure of the write-back
	// loop: draft promotion evidence, staleness signal. Lives outside
	// /knowledge/ so a "/usage" suffix can never be confused with an ID
	// segment.
	mux.HandleFunc("GET /api/v1/usage/{id...}", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		u, err := svc.Usage(r.Context(), r.PathValue("id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, u)
	})
	// POST reports an outcome (worked/failed) against the concept — the
	// write half of the same usage resource, so no new API surface is
	// added (issue #41). Responds with the updated totals.
	mux.HandleFunc("POST /api/v1/usage/{id...}", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		var in struct {
			Outcome string `json:"outcome"`
			Note    string `json:"note"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		u, err := svc.ReportOutcome(r.Context(), r.PathValue("id"), in.Outcome, in.Note)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, u)
	})

	// GET /api/v1/stats?days=30&prefix=... — the instance's own view of
	// the loop (design doc 0051): what the base is made of, what review
	// did lately, what callers reported, what is waiting, and what they
	// searched for and did not find. Every other measurement here is per
	// concept; this is the only face that answers a question about the base
	// as a whole, which is what running an improvement loop needs.
	//
	// GET /api/v1/queues was a second face over the third of those
	// answers, and is gone (design doc 0049 §3.1): it returned the queue
	// depths this response already carried, under the same key, and the
	// one thing it could do that this could not was scope them to a
	// subtree. So the scope moved here instead, where it now narrows
	// every number keyed by a concept rather than only the three — a team
	// on a shared deployment could count its own queue and could not
	// count its own knowledge.
	mux.HandleFunc("GET /api/v1/stats", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query(), "days", "prefix"); err != nil {
			writeError(w, err)
			return
		}
		days, err := queryInt(r.URL.Query(), "days")
		if err != nil {
			writeError(w, err)
			return
		}
		st, err := svc.Stats(r.Context(), days, r.URL.Query()["prefix"])
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	// GET|PUT /api/v1/access — the policy that says which principals may
	// read and write under which directories (design doc 0109). One
	// address and one document rather than an endpoint per rule: a
	// policy is read as a set, an operator edits what they just read,
	// and three operations over rows would still have needed the whole
	// document to be reviewable.
	//
	// Not under /api/v1/bundle: the bundle is the knowledge, and the
	// policy is about who may reach it. A rule stored at a bundle path
	// would export with the knowledge, import into an instance whose
	// identities mean nothing to it, and be editable by whoever could
	// write that path.
	mux.HandleFunc("GET /api/v1/access", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		v, err := svc.Policy(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("ETag", `"`+v.Version+`"`)
		body := accessBody{Rules: nonNilRules(v.Rules), Version: v.Version}
		if v.Mine != nil {
			mine := nonNilRules(v.Mine)
			body.Mine = &mine
		}
		writeJSON(w, http.StatusOK, body)
	})
	mux.HandleFunc("PUT /api/v1/access", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		// The policy is read, edited and put back whole, so the lost
		// update two editors can cause is the one If-Match already
		// answers for a concept (design docs 0030, 0120). Absent means
		// last write wins, as it does everywhere else.
		ifMatch, err := parseIfMatch(r)
		if err != nil {
			writeError(w, err)
			return
		}
		if v := strings.TrimSpace(r.Header.Get("If-None-Match")); v != "" {
			// Named rather than obeyed backwards (design doc 0064 §2):
			// the policy is one document that always exists, so the
			// create-only precondition has nothing here to mean.
			writeError(w, service.Invalidf(
				"If-None-Match is not a precondition on the access policy: the policy is one document that always "+
					"exists, so there is no create to guard; send If-Match to replace only what you read"))
			return
		}
		var in accessBody
		if !readJSON(w, r, &in) {
			return
		}
		rules, version, err := svc.SetPolicy(r.Context(), in.Rules, httpauth.Actor(r.Context()), ifMatch)
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("ETag", `"`+version+`"`)
		writeJSON(w, http.StatusOK, accessBody{Rules: nonNilRules(rules), Version: version})
	})

	// A file has one address, and it is the path it lives at:
	// /api/v1/bundle/{path} reads, writes and deletes it (design doc 0046
	// §§3.3, 3.5). /api/v1/attachments/{id}/{name} is gone with the
	// concept it was named after — a file was something a concept *had*,
	// and the address said so by putting the concept's id in front of a
	// filename. Whether a concept shows a file is now a question its body
	// answers, so the address that asserted it had nothing left to say.

	// POST /api/v1/move {"from": ..., "to": ...} — rename a concept: the
	// id is the address (design doc 0017), so the move carries revisions,
	// usage, and files along and rewrites inbound references (link
	// targets, attrs.model) so nothing breaks (design doc 0021). Its own
	// top-level path for the same reason /usage and /review have one:
	// a suffix after the hierarchical {id...} wildcard could be confused
	// with an ID segment.
	mux.HandleFunc("POST /api/v1/move", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		var in struct {
			From       string `json:"from"`
			To         string `json:"to"`
			FromPrefix string `json:"from_prefix"`
			ToPrefix   string `json:"to_prefix"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		// The two forms are told apart by the keys rather than by a flag,
		// because they address different things: an id and a directory
		// are two kinds of address, and a concept may share a name with a
		// directory (design docs 0075 §2, 0132 §3). Asking for both at
		// once is a contradiction, not a question — the same answer a
		// repeated key gets (design doc 0125).
		id, dir := in.From != "" || in.To != "", in.FromPrefix != "" || in.ToPrefix != ""
		if id && dir {
			writeError(w, service.Invalidf(
				"a move addresses one thing: from/to move a concept, from_prefix/to_prefix move a directory"))
			return
		}
		if dir {
			n, err := svc.MovePrefix(r.Context(), in.FromPrefix, in.ToPrefix, httpauth.Actor(r.Context()))
			if err != nil {
				writeError(w, err)
				return
			}
			// No ETag: what moved is a directory, and a directory is not
			// an object with a version (design doc 0075 §2). The count is
			// what the caller could not have known — the rejected, the
			// deleted and the loose files it could not list.
			writeJSON(w, http.StatusOK, map[string]any{
				"from_prefix": in.FromPrefix, "to_prefix": in.ToPrefix, "moved": n,
			})
			return
		}
		moved, err := svc.Move(r.Context(), in.From, in.To, httpauth.Actor(r.Context()))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("ETag", etagOf(moved))
		writeView(w, moved)
	})

	// POST /api/v1/frontmatter — the structured face of a document
	// (design doc 0130). It reads a document's frontmatter as JSON and
	// writes named keys back into it, and it touches no stored concept:
	// the caller hands over text and gets text back, so there is no id,
	// no ETag, no precondition and nothing to record. What it is for is
	// a form — a curator editing `sources` without counting YAML
	// indentation — and 0130 §3.2 is the clause that named exactly this
	// as the way to have one: the face is on the server, so the browser
	// never parses YAML and the projection stays a projection.
	//
	// A read-only deployment answers it. Nothing is stored, and a page
	// that can show a concept's frontmatter in fields rather than in a
	// textarea is showing what it could already read.
	mux.HandleFunc("POST /api/v1/frontmatter", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		var in struct {
			Document string `json:"document"`
			// Raw, so the order the caller wrote an object's keys in is
			// the order the document gets: JSON objects are ordered on
			// the wire and a Go map is not, and a `sources` entry
			// alphabetized on the way through is a diff nobody asked
			// for (design doc 0130 §3.4).
			Set   map[string]json.RawMessage `json:"set,omitzero"`
			Unset []string                   `json:"unset,omitzero"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		doc := []byte(in.Document)
		if len(in.Set) > 0 || len(in.Unset) > 0 {
			out, err := okf.SetFrontmatterKeys(doc, in.Set, in.Unset)
			if err != nil {
				writeError(w, service.Invalidf("%s", err.Error()))
				return
			}
			doc = out
		}
		// Answered from the document that is going back, not from the
		// values that went in: a caller drawing a form from this and a
		// caller storing the text below it must not be able to disagree
		// about what a value became on the way through YAML.
		structure, err := okf.StructureOf(doc)
		if err != nil {
			writeError(w, service.Invalidf("%s", err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Document string         `json:"document"`
			Keys     []string       `json:"keys"`
			Values   map[string]any `json:"values"`
		}{string(doc), structure.Keys, structure.Values})
	})

	// POST /api/v1/agent — one turn of ochakai's own data agent (design
	// doc 0142). The caller sends the whole conversation and gets the next
	// reply, with the concepts the agent read to write it: the server
	// keeps no conversation, for the reason MCP's transport keeps no
	// session (design doc 0118). The agent reads as the caller, so an
	// access policy narrows it exactly as it narrows them.
	//
	// It writes nothing in this cut, so a read-only deployment answers it
	// the way it answers frontmatter. A deployment with no agent answers
	// 501, and says so in stats before anybody asks (agent.enabled).
	mux.HandleFunc("POST /api/v1/agent", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query(), "dry_run"); err != nil {
			writeError(w, err)
			return
		}
		// ?dry_run=true answers and writes nothing — no draft, no turn —
		// which is what a replay of a kept question needs (design doc 0146).
		dry, err := queryBool(r.URL.Query(), "dry_run", false)
		if err != nil {
			writeError(w, err)
			return
		}
		var in struct {
			Messages []agent.Message `json:"messages"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		// The same call, answered as it goes where the caller asks for that
		// (decision 0171). The stream opens at the first step, so a call
		// refused before it keeps its status.
		var stream *eventStream
		step := func(agent.Step) {}
		if acceptsType(r, eventStreamMediaType) {
			stream = &eventStream{w: w}
			step = func(s agent.Step) { stream.send(s.Kind, s) }
		}
		ans, err := agent.Watch(r.Context(), svc, in.Messages, dry, step)
		if r.Context().Err() != nil {
			// The person stopped it: nobody reads this response, and it is
			// not a failure an operator should find among the 500s. 499 is
			// what nginx logs for the same thing.
			if stream == nil || !stream.open {
				w.WriteHeader(499)
			}
			return
		}
		if err != nil {
			if stream != nil && stream.open {
				stream.fail(err)
				return
			}
			writeError(w, err)
			return
		}
		if stream != nil {
			stream.send("answer", ans)
			return
		}
		writeJSON(w, http.StatusOK, ans)
	})

	// POST /api/v1/agent/turns — keep a turn some other agent answered
	// (design doc 0144): the question, what it read, the query it
	// proposed. The turn is the caller's, as the deployment's own agent's
	// turns are, and it is judged the same way below. It needs no
	// OCHAKAI_AGENT: the agent that answered is not this deployment's.
	mux.HandleFunc("POST /api/v1/agent/turns", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		var in service.TurnIn
		if !readJSON(w, r, &in) {
			return
		}
		turn, err := svc.KeepAgentTurn(r.Context(), in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, struct {
			Turn *store.AgentTurn `json:"turn"`
		}{turn})
	})

	// GET /api/v1/agent/turns — the turns the caller may read, newest
	// first (design doc 0144 §4): everybody's for an administrator, their
	// own for anyone else, the scope the agent's list_turns reads under.
	mux.HandleFunc("GET /api/v1/agent/turns", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if err := rejectUnknownParams(q, "verdict", "keep", "limit", "cursor"); err != nil {
			writeError(w, err)
			return
		}
		keep, err := queryBool(q, "keep", false)
		if err != nil {
			writeError(w, err)
			return
		}
		limit, err := queryInt(q, "limit")
		if err != nil {
			writeError(w, err)
			return
		}
		page, err := svc.AgentTurnPage(r.Context(), q.Get("verdict"), keep, limit, q.Get("cursor"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
	})

	// POST /api/v1/agent/turns/{id} — the verdict of the person who asked
	// on one answer (design doc 0142 §3, §6). It becomes that person's own
	// outcome reports: good is "worked" for every concept the answer read,
	// bad is "failed" for the ones they blamed, and neither verifies
	// anything. Once per turn, and only by the person who asked; anybody
	// else is told the turn is not there.
	// POST /api/v1/agent/turns/{id}/revisions/{concept} — apply one
	// revision the deployment's own agent proposed in that turn to a draft
	// nobody has ruled on (design doc 0149). No body: what is written is
	// the document the turn kept, recorded as the agent's on behalf of the
	// person who asked, and only that person may apply it.
	mux.HandleFunc("POST /api/v1/agent/turns/{id}/revisions/{concept...}", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		k, err := svc.ApplyAgentRevision(r.Context(), r.PathValue("id"), r.PathValue("concept"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("ETag", etagOf(k))
		writeView(w, k)
	})

	mux.HandleFunc("POST /api/v1/agent/turns/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query()); err != nil {
			writeError(w, err)
			return
		}
		var in service.Judgment
		if !readJSON(w, r, &in) {
			return
		}
		res, err := svc.JudgeAgentTurn(r.Context(), r.PathValue("id"), in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	// POST /api/v1/reembed?limit=N&cursor=... — fill in vectors for
	// concepts and files that have none for the configured model.
	// The response's cursor feeds the next call: a pass whose concepts all
	// fail would otherwise hand back the same window forever. Not an MCP
	// tool: an operator task with an unbounded runtime and no place in an
	// agent's turn (design doc 0015).
	mux.HandleFunc("POST /api/v1/reembed", func(w http.ResponseWriter, r *http.Request) {
		if err := rejectUnknownParams(r.URL.Query(), "limit", "cursor"); err != nil {
			writeError(w, err)
			return
		}
		// The operation reads no body, so one arriving is refused rather
		// than dropped: `{"limit": 10}` in the body would silently run
		// the default-sized pass — the same false green §2 of design doc
		// 0064 closed for unknown query keys.
		var one [1]byte
		if n, _ := r.Body.Read(one[:]); n > 0 {
			writeError(w, service.Invalidf("reembed takes no request body; limit and cursor are query parameters"))
			return
		}
		limit, err := queryInt(r.URL.Query(), "limit")
		if err != nil {
			writeError(w, err)
			return
		}
		res, err := svc.Reembed(r.Context(), r.URL.Query().Get("cursor"), limit)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	// The log sits inside AnnounceReadOnly and outside the mux: it needs
	// the pattern the mux matched, which ServeMux.Handler answers without
	// serving anything, and it should see the status every layer below it
	// produced.
	logged := requestLog(svc.Log, func(r *http.Request) string {
		_, pattern := mux.Handler(r)
		return pattern
	}, refuseUnstorableText(stdlibDefaultsAsJSON(mux)))
	return AnnounceReadOnly(svc, logged)
}

// refuseUnstorableText answers a 400 for a path or a query parameter that
// holds a NUL (U+0000) or is not UTF-8, before any handler reads it. Every value there
// is text on its way to the database — an id, a search, a filter, a
// ruling's note — and none can carry either (domain.NULAt), so the
// handlers met it as a 500 the database raised, one route at a time.
// Asked once here, the whole address surface gives the same answer; a
// JSON body is asked in readJSON, and a document in the service.
func refuseUnstorableText(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.ContainsRune(r.URL.Path, 0) {
			writeError(w, service.Invalidf("%s", domain.NULRefusal("the path")))
			return
		}
		if !utf8.ValidString(r.URL.Path) {
			writeError(w, service.Invalidf("%s", domain.UTF8Refusal("the path")))
			return
		}
		q := r.URL.Query()
		for _, key := range slices.Sorted(maps.Keys(q)) {
			if strings.ContainsRune(key, 0) || slices.ContainsFunc(q[key], func(v string) bool {
				return strings.ContainsRune(v, 0)
			}) {
				writeError(w, service.Invalidf("%s", domain.NULRefusal("query parameter "+strconv.Quote(key))))
				return
			}
			if !utf8.ValidString(key) || slices.ContainsFunc(q[key], func(v string) bool {
				return !utf8.ValidString(v)
			}) {
				writeError(w, service.Invalidf("%s", domain.UTF8Refusal("query parameter "+strconv.Quote(key))))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// stdlibDefaultsAsJSON rewrites the two responses net/http's ServeMux
// answers by itself — an unmatched path, and a path matched by another
// method — into the same {"error": "..."} envelope every handler in this
// file writes by hand, instead of the plain-text body http.Error puts on
// the wire. Both travel through http.Error, which always sets
// Content-Type to text/plain before the status is written; every
// deliberate response here sets a JSON Content-Type first (writeJSON
// runs before WriteHeader), so a still-text/plain Content-Type at a 404
// or 405 can only be one of these two, never an application 404 like
// store.ErrNotFound.
func stdlibDefaultsAsJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&defaultEnvelopeWriter{ResponseWriter: w}, r)
	})
}

type defaultEnvelopeWriter struct {
	http.ResponseWriter
	rewriting bool
}

func (w *defaultEnvelopeWriter) WriteHeader(status int) {
	if (status != http.StatusNotFound && status != http.StatusMethodNotAllowed) ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.rewriting = true
	msg, code := "not found", domain.CodeNotFound
	if status == http.StatusMethodNotAllowed {
		msg, code = "method not allowed", domain.CodeMethodNotAllowed
	}
	w.recordCode(code)
	body, _ := json.Marshal(map[string]string{"error": msg, "code": code})
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.ResponseWriter.WriteHeader(status)
	_, _ = w.ResponseWriter.Write(body)
}

func (w *defaultEnvelopeWriter) Write(b []byte) (int, error) {
	if w.rewriting {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

// Flush and recordCode reach the writers this one wraps: without them a
// stream is held to its end, and the request log never learns a failure's
// condition.
func (w *defaultEnvelopeWriter) Flush() {
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *defaultEnvelopeWriter) recordCode(code string) {
	if rec, ok := w.ResponseWriter.(codeRecorder); ok {
		rec.recordCode(code)
	}
}

// AnnounceReadOnly marks every REST response from a read-only deployment
// with Ochakai-Read-Only: true (design doc 0040 §2.3). REST has no
// capability handshake the way MCP does — where read-only shows up as the
// write tools simply not being offered — so a client learns it from a
// header, the same way it learns an update changed nothing from
// Ochakai-Unchanged. The Web UI uses it to stop drawing buttons that
// would only ever 403.
//
// Handler already wraps itself in it; main wraps the auth middleware in
// it too, because the contract says "every /api/v1 response" and the
// 400/403 the middleware writes are /api/v1 responses (design doc 0064).
func AnnounceReadOnly(svc *service.Service, next http.Handler) http.Handler {
	if svc.Config == nil || !svc.Config.ReadOnly {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Ochakai-Read-Only", "true")
		next.ServeHTTP(w, r)
	})
}

// writeHits responds with a hit list, file metadata filled in one
// batch — the REST list surface carries it so UIs can render image
// previews; MCP search results stay lean (design doc 0015).
// The page's cursor rides along when a listing has more behind it
// (design doc 0050 §2.1); a search never has one.
func writeHits(w http.ResponseWriter, r *http.Request, svc *service.Service, page *service.Listing) {
	// A row is a projection now (design doc 0043 §3.5), so the batch fill
	// runs against stand-ins carrying only the ids and the metadata is
	// copied back onto the rows.
	ptrs := make([]*domain.Knowledge, len(page.Hits))
	for i := range page.Hits {
		ptrs[i] = &domain.Knowledge{ID: page.Hits[i].ID}
	}
	if err := svc.FillFiles(r.Context(), ptrs); err != nil {
		writeError(w, err)
		return
	}
	for i := range page.Hits {
		page.Hits[i].Files = ptrs[i].Files
	}
	body := map[string]any{"hits": page.Hits}
	if page.Cursor != "" {
		body["cursor"] = page.Cursor
	}
	// A ranking this deployment could not do properly says so in the
	// answer, where the caller holding it is (design doc 0114). Absent
	// rather than false, like the cursor above: a key that stood on every
	// response would be one nobody reads.
	if page.Degraded {
		body["degraded"] = true
	}
	writeJSON(w, http.StatusOK, body)
}

// changeLog is the JSON representation of a generated log.md: the same
// changes the document lists, in the same order, without the prose
// (design doc 0046 §3.8). A web UI's history panel reads this rather
// than parsing markdown; it is not a second surface.
type changeLog struct {
	Changes []change `json:"changes"`
}

// change is one line of that history. It names the object by its path,
// because a revision is an event about an object (design doc 0046 §3.1)
// and a file has no concept id — the same reason the ledger is keyed by
// path. Title is the object's as it stands, absent for a file and for a
// concept that has since been purged.
type change struct {
	Path      string       `json:"path"`
	Title     string       `json:"title,omitempty"`
	Change    string       `json:"change"`
	ChangedBy domain.Actor `json:"changed_by"`
	ChangedAt time.Time    `json:"changed_at"`
	// Note is why the change was made — a rejection's reason, and no
	// other change carries one (design doc 0135). The generated document
	// prints it after the actor; this is the same value, unwrapped.
	Note string `json:"note,omitempty"`
}

func asChanges(rows []store.LogRow) []change {
	out := make([]change, 0, len(rows))
	for _, r := range rows {
		out = append(out, change{
			Path: r.Path, Title: r.Title, Change: r.Change,
			ChangedBy: r.ChangedBy, ChangedAt: r.ChangedAt, Note: r.Note,
		})
	}
	return out
}

// markdownFileAt answers nil when a file — a markdown file that is not a
// concept (OKF SPEC §3.2, decision 0162) — holds the `.md` path, and
// store.ErrNotFound when none does. A `.md` holds a concept or such a
// file, never both, so asking is how a verb that cannot read the bytes
// (a delete, a history) learns which one it is about. A probe only: the
// scope is applied by whichever service call the answer leads to.
func markdownFileAt(ctx context.Context, svc *service.Service, path string) error {
	if svc.Store == nil {
		return store.ErrNotFound
	}
	_, err := svc.Store.GetFileMeta(ctx, path)
	return err
}

// writeObjectHistory answers ?history: the ledger rows of the one object
// at this path, as JSON whatever the Accept says. A concept's carry the
// document it was at each change, so a diff between two revisions is a
// text diff — which is what `ochakai revisions --json` and the web UI's
// history panel are for. A file's carry none, because a file has none.
//
// **There is no markdown here** (design doc 0102). SPEC §9 defines one
// markdown history — `log.md`, the reserved file beside the objects —
// and this address used to render a second one from the same rows, which
// left the same `?history&limit=500` answering 400 as JSON and 200 as
// markdown for a concept. The format's own spelling is the one that
// stays.
func writeObjectHistory(w http.ResponseWriter, r *http.Request, svc *service.Service, path string) {
	limit, err := queryInt(r.URL.Query(), "limit")
	if err != nil {
		writeError(w, err)
		return
	}
	// A concept's revisions carry the document it was; a file's carry
	// none, because a file has none, so its rows are the shape a
	// directory's history has. A `.md` holds either — a concept, or a
	// markdown file that is not one (decision 0162) — so a file there
	// answers as a file, and so does a `.md` no concept ever held.
	if id, isMarkdown := strings.CutSuffix(path, ".md"); isMarkdown {
		ferr := markdownFileAt(r.Context(), svc, path)
		if ferr != nil && !errors.Is(ferr, store.ErrNotFound) {
			writeError(w, ferr)
			return
		}
		if ferr != nil {
			revs, err := svc.Revisions(r.Context(), id, limit)
			if err == nil {
				writeJSON(w, http.StatusOK, map[string]any{"revisions": revs})
				return
			}
			if !errors.Is(err, store.ErrNotFound) {
				writeError(w, err)
				return
			}
		}
	}
	rows, err := svc.ObjectHistory(r.Context(), path, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, changeLog{Changes: asChanges(rows)})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

const eventStreamMediaType = "text/event-stream"

// eventStream answers in server-sent events, opening the response at the
// first one. The last is "answer" or "error"; a stream that ends without
// either was cut off.
type eventStream struct {
	w    http.ResponseWriter
	open bool
}

func (s *eventStream) send(event string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Default().Error("unencodable event", "event", event, "error", err)
		return
	}
	if !s.open {
		s.open = true
		s.w.Header().Set("Content-Type", eventStreamMediaType)
		s.w.WriteHeader(http.StatusOK)
	}
	_, _ = fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, data)
	_ = http.NewResponseController(s.w).Flush()
}

// fail is writeError for a response whose status has already gone out: the
// same envelope, as the last event.
func (s *eventStream) fail(err error) {
	_, code, msg := errorAnswer(err)
	if rec, ok := s.w.(codeRecorder); ok {
		rec.recordCode(code)
	}
	s.send("error", map[string]string{"error": msg, "code": code})
}

// readBody reads at most limit bytes of the request body. Exceeding the
// limit is a 413 with tooLarge as the message; any other read failure is
// a 400 — a client disconnect must not masquerade as a size complaint.
func readBody(w http.ResponseWriter, r *http.Request, limit int64, tooLarge string) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeErrorBody(w, http.StatusRequestEntityTooLarge, domain.CodeTooLarge, tooLarge)
		} else {
			writeErrorBody(w, http.StatusBadRequest, domain.CodeInvalid, "read body: "+err.Error())
		}
		return nil, false
	}
	return data, true
}

// documentMediaType is what an OKF concept document is served and
// accepted as. It is markdown with YAML frontmatter, which is markdown as
// far as any consumer is concerned.
const documentMediaType = "text/markdown; charset=utf-8"

// maxDocument bounds a written document. The body limit (design doc 0081)
// is 4 MiB and the frontmatter is small beside it, so this is the same
// number with room for the envelope rather than a new policy.
const maxDocument = 5 << 20

// frontmatterFilter reads the "fm." query parameters — `?fm.resource=…`,
// `?fm.runtime=sql` — into the filter that asks the frontmatter index
// (design doc 0046 §3.11). The prefix is what keeps the surface
// additive: a key OKF adds later needs no parameter of its own, and none
// of the ones ochakai already names can be shadowed by one.
//
// Which keys are answered is the service's call (checkedFilter): OKF's
// own, less the ones a named filter asks. Reading them all here and
// refusing there keeps the refusal in the one place all three surfaces
// pass through (design doc 0015 §2).
//
// The pairs are AND-ed. A repeated key never reaches here: "the same key
// twice" is a contradiction rather than a question, so there is nothing
// sensible to OR, and rejectUnknownParams answers it with a 400 naming
// the key. This used to keep the last value, which was the same silence
// the rest of the query surface stopped giving (design doc 0064 §20.2).
func frontmatterFilter(q url.Values) map[string]string {
	var out map[string]string
	for key, vals := range q {
		name, ok := strings.CutPrefix(key, "fm.")
		if !ok || name == "" || len(vals) == 0 {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[name] = vals[len(vals)-1]
	}
	return out
}

// refuseReserved answers 409 when the path names one of the two files
// OKF reserves per directory, and reports whether it did. because is what
// follows "generated from the bundle, not stored in it," for the face
// that asked — a write has no place to land, an archive has no subtree,
// a history has no events.
//
// Every face that reads the path as something other than "the object at
// it" goes through here, so the reservation is answered once. It used to
// be the write face's own three lines, which is why asking a reserved
// name for an archive returned an empty one with a 200 on it: the
// address was the same address, and only one of its faces knew.
func refuseReserved(w http.ResponseWriter, path, because string) bool {
	_, base := splitReserved(path)
	if !domain.ReservedBundleName(base) {
		return false
	}
	writeErrorBody(w, http.StatusConflict, domain.CodeInvalid,
		fmt.Sprintf("%s is generated from the bundle, not stored in it (design doc 0075 §4.2), %s",
			base, because))
	return true
}

// refuseObjectAsArchive answers 409 when path names one object — a
// concept at its own <id>.md or a file at its own path — rather than a
// directory nothing lives under, and reports whether it did. It goes
// straight to the store rather than through svc.Get: this is a check of
// whether the address is a subtree, not a read of the object living
// there, and must not count as a fetch or fault on missing files.
//
// A prefix that is not an object's own address but still matches
// nothing — a typo one level too deep, as much as a directory that is
// legitimately empty — is deliberately not refused here: the two are
// indistinguishable from the store's side, and treating "matches
// nothing" as an error would refuse every empty subtree along with
// every typo. Only an object's own address is a defect this endpoint
// can tell apart from a real, empty directory (issue #399).
func refuseObjectAsArchive(w http.ResponseWriter, r *http.Request, svc *service.Service, path string) (bool, error) {
	if path == "" {
		return false, nil // the root is the whole bundle, never an object's own address
	}
	isObject := false
	if id, ok := strings.CutSuffix(path, ".md"); ok {
		switch _, err := svc.Store.Get(r.Context(), id); {
		case err == nil:
			isObject = true
		case !errors.Is(err, store.ErrNotFound):
			return false, err
		}
	}
	if !isObject {
		switch _, err := svc.Store.GetFileMeta(r.Context(), path); {
		case err == nil:
			isObject = true
		case !errors.Is(err, store.ErrNotFound):
			return false, err
		}
	}
	if !isObject {
		return false, nil
	}
	writeErrorBody(w, http.StatusConflict, domain.CodeInvalid, fmt.Sprintf(
		"%s is an object, not a directory (design doc 0064 §4); there is no subtree here to archive, ask the directory it sits in", path))
	return true, nil
}

// splitReserved cuts a bundle path into the directory it names and its
// last segment. "index.md" is the root's listing, "a/b/log.md" is the
// history under a/b.
func splitReserved(path string) (dir, base string) {
	path = strings.Trim(path, "/")
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[:i], path[i+1:]
	}
	return "", path
}

// wantsJSON, wantsDocument and wantsArchive are the whole of content
// negotiation at the bundle address, and design doc 0064 is where their
// precedence is written down as one rule rather than left implicit in
// three independent call sites:
//
//  1. application/gzip, checked once at the top of the GET handler,
//     outranks everything — but only a directory answers it; an object's
//     own address refuses it with 409 (refuseObjectAsArchive) rather
//     than falling through to one of the forms below.
//  2. Below that, each kind of object answers a fixed pair — one
//     representation for an explicit Accept, one default for everything
//     else (including no Accept at all, and an Accept neither predicate
//     recognizes):
//     index.md / log.md   — application/json: structured; default: the
//     generated markdown document.
//     a concept (<id>.md) — application/json: the JSON View; default:
//     the document, as it would sit in an exported bundle. 0064 kept the
//     View as the default so as not to break clients at the freeze;
//     design doc 0153 turned it around, because a `.md` address that
//     answers a plain GET with something other than the document is not
//     serving OKF, and every client ochakai ships already names JSON.
//     a file               — application/json: its metadata, with no
//     bytes (design doc 0064 — the one way to read a sha256 without
//     downloading it, closing the gap 0046 §3.5's table had already
//     promised); default: the bytes.
//
// acceptsType reports whether the caller named mediaType in Accept.
//
// **Accept here is not a preference ranking.** An address has one default
// representation and at most two media types that select another — the
// archive of the subtree under it, and the object's own alternative form
// (design doc 0064 §4) — so there is nothing to rank. The header is read
// as a *set of names*: split on commas, parameters dropped, the media
// type compared exactly and case-insensitively as RFC 9110 defines it.
// Naming a type selects it; everything else, `*/*` and an unrecognized
// type and no header at all, leaves the default.
//
// **`q` is dropped with the other parameters, `q=0` included.** RFC 9110
// reads `q=0` as "not this one", which ochakai does not implement: a
// caller that wants the default asks for it by *not naming the token*, so
// an exclusion has nothing here to express that omission does not. The
// cost is one honest sentence in the contract — `application/gzip;q=0`
// still gets the archive — rather than a ranking rule a reader would have
// to run in their head to predict a response (design doc 0064 §22).
//
// Exact comparison is the other half of making that rule true. Substring
// matching answered `text/markdown-x` as markdown and was case-sensitive,
// so the written rule and the code agreed only by luck.
func acceptsType(r *http.Request, mediaType string) bool {
	for entry := range strings.SplitSeq(r.Header.Get("Accept"), ",") {
		name, _, _ := strings.Cut(entry, ";")
		if strings.EqualFold(strings.TrimSpace(name), mediaType) {
			return true
		}
	}
	return false
}

// wantsJSON reports whether the caller asked for the structured form of
// a derived file. Only an explicit JSON Accept counts: a browser or a
// curl sends */* and should get the file that lives at the path.
func wantsJSON(r *http.Request) bool {
	return acceptsType(r, "application/json")
}

func writeMarkdown(w http.ResponseWriter, doc []byte) {
	w.Header().Set("Content-Type", documentMediaType)
	_, _ = w.Write(doc)
}

// wantsDocument reports whether a write's caller asked to be answered
// with the stored document rather than the JSON View. A write's answer
// is about the write — the plan and the notes ride in the View's body
// (design docs 0097, 0113) — so the View stays its default; a read's
// default is the document (design doc 0153).
func wantsDocument(r *http.Request) bool {
	return acceptsType(r, "text/markdown")
}

// wantsArchive reports whether the caller asked for a path as an OKF
// bundle rather than as one object. Explicit only, like the other two: a
// browser sending */* is asking to look at something, not to download
// the knowledge base under it.
func wantsArchive(r *http.Request) bool {
	return acceptsType(r, "application/gzip")
}

// onlyIfAbsent reports an If-None-Match "*" precondition on a write:
// write only if the path is free. It is how a caller states that it is
// not replacing anything, which a create-or-replace PUT cannot say any
// other way (design doc 0030), and it is what `--only-if-new` and the
// MCP write path send.
//
// Any other value is a 400 naming it. RFC 9110 gives an entity-tag here
// the meaning "write only if the object is *not* this version", which is
// not something a knowledge store has a use for, and until design doc
// 0064 it was dropped in silence — the write went ahead unconditioned,
// which is the outcome a caller sending a precondition least wants
// (§20.4).
func onlyIfAbsent(r *http.Request) (bool, error) {
	switch v := strings.TrimSpace(r.Header.Get("If-None-Match")); v {
	case "":
		return false, nil
	case "*":
		return true, nil
	default:
		return false, service.Invalidf(
			`If-None-Match on a write takes only "*", for "write only if the path is free"; a version here is not a precondition ochakai implements`)
	}
}

// unmodified reports whether an If-None-Match validator still matches the
// version being served, so the read can answer 304 instead of the body.
//
// "*" is a 400. RFC 9110 reads it on a GET as "only if nothing is here",
// which for an object that exists means a 304 — the opposite of the
// cache validator this header is otherwise used as, and until design doc
// 0064 it was ignored and answered 200 with the whole body (§20.4). The
// caller that wants to know whether something exists asks for it.
// refusePreconditions 400s a write that carries either precondition to an
// address holding a file rather than a concept.
//
// The contract declares If-Match and If-None-Match on the bundle write
// because one address writes both kinds (design doc 0075 §4), but only a
// concept has the version they name: optimistic locking is a concept's
// content hash and its ledger (design doc 0030). A file write has never
// read either header — it overwrote whatever was there, precondition or
// not, which is the outcome a caller sending one least wants. Naming it
// leaves the door open: conditional file writes can be implemented later
// without breaking a caller, because nothing can depend on a request that
// always failed (design doc 0064 §20.4).
func refusePreconditions(r *http.Request) error {
	for _, name := range []string{"If-Match", "If-None-Match"} {
		if strings.TrimSpace(r.Header.Get(name)) == "" {
			continue
		}
		return service.Invalidf(
			"%s conditions a write on a concept's version (design doc 0030); a file is written at its path without one", name)
	}
	return nil
}

func unmodified(r *http.Request, version string) (bool, error) {
	v := strings.TrimSpace(r.Header.Get("If-None-Match"))
	if v == "" {
		return false, nil
	}
	if v == "*" {
		return false, service.Invalidf(
			`If-None-Match "*" is not a precondition ochakai implements on a read; send the version a prior read returned in the ETag header`)
	}
	return strings.Contains(v, version), nil
}

// putEntry writes one document as the concept at id and answers with the
// read of it. Two addresses lead here — the concept surface and the bundle
// path the concept lives at (design doc 0046 §3.5) — and a concept
// written through either is written the same way, with the same
// preconditions and the same answer. An address is not a second surface.
func putEntry(w http.ResponseWriter, r *http.Request, svc *service.Service,
	id string, body []byte, actor domain.Actor, dry bool,
) {
	// The bytes reaching here are not a `.md` OKF lets a bundle carry as a
	// plain file (no frontmatter, or no `type` — those were stored as a
	// file before this, decision 0162), so they are a concept or they are
	// refused: a frontmatter that does not parse is the one shape SPEC
	// §11.1 makes non-conformant, and a type that is not text (a NUL
	// spelled as an escape) is one ochakai cannot hold (decision 0167).
	d, notes, err := okf.Parse(body)
	switch {
	case err != nil:
		refuseDocument(w, err.Error())
		return
	case strings.TrimSpace(string(d.Type)) == "":
		// validate() would answer `invalid type ""`, which describes the
		// field rather than the choice in front of the caller.
		refuseDocument(w, "a concept's frontmatter names a `type` (OKF SPEC §3.2)")
		return
	}
	// The path is the address; the document carries the metadata — type
	// included, always (no fill-in from the stored concept, design doc 0017
	// §4.5).
	k := &d.Knowledge
	k.ID = id

	// If-Match is an optional optimistic-concurrency precondition: its
	// value is the ETag from a prior read. Absent means last-write-wins
	// (design doc 0030).
	ifMatch, err := parseIfMatch(r)
	if err != nil {
		writeError(w, err)
		return
	}
	ifAbsent, err := onlyIfAbsent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var (
		out              *domain.Knowledge
		created, changed bool
	)
	switch {
	case dry:
		// If-None-Match "*" is a precondition on a write that is not
		// happening, and the plan already says whether the id is free —
		// which is the whole of what the precondition would have told
		// the caller, without the 412 (design doc 0061).
		out, created, changed, err = svc.Plan(r.Context(), k, actor, ifMatch)
	case ifAbsent:
		out, err = svc.Create(r.Context(), k, actor)
		created, changed = true, true
		if errors.Is(err, store.ErrAlreadyExists) {
			// The If-None-Match "*" precondition failed: the path is
			// occupied, which is what the caller asked to be told rather
			// than have overwritten. RFC 9110 and the spec both say 412
			// here — 409 is writeError's answer for every other
			// ErrAlreadyExists (move onto an occupied id, a file where a
			// concept already sits), none of which came with a
			// precondition to fail (design doc 0064).
			//
			// The code says which 412 this is, and that is the point of
			// having one: a stale If-Match and an occupied path are the
			// same status and different problems — retry after re-reading
			// versus pick another id (design doc 0083).
			writeErrorBody(w, http.StatusPreconditionFailed, domain.CodeAlreadyExists, err.Error())
			return
		}
	default:
		out, created, changed, err = svc.Put(r.Context(), k, actor, ifMatch)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	// Whether a trust family was a claim or this instance's own export
	// form coming home is decided against the stored concept, so the note
	// can only be written once the write has answered: a claim that
	// survived it is one the document made and ochakai did not observe.
	notes = okf.NoteClaim(notes, d.Claimed, out)
	// The header stays — its name is inside the freeze (0082 §2), so
	// dropping it is 1.0's work — and the same strings go into the body,
	// where a reader of `curl | jq`, a generated client and the web UI
	// find them without knowing to look at headers (design doc 0113).
	for _, n := range notes {
		w.Header().Add("Ochakai-Note", n)
	}
	// What the write did, in the body as well as in the headers (design
	// doc 0097). The headers stay because header names are inside the
	// freeze (0082 §2); the body is where a reader of `curl | jq` and a
	// generated client find it without knowing to look.
	plan := domain.PlanOf(created, changed)
	// A dry run has nothing to report about a version that was not
	// written: no ETag, because there is no state to precondition on, and
	// no 201, because nothing was created. What it has is the plan.
	if dry {
		w.Header().Set(planHeader, plan)
		// The document representation has no field to put them in, so
		// there the header is still the only carrier (0113 §5).
		if wantsDocument(r) {
			writeDocument(w, http.StatusOK, out)
			return
		}
		writePlannedView(w, http.StatusOK, out, plan, notes)
		return
	}
	// A payload identical to the stored content wrote nothing (no
	// revision, no version bump); the header lets clients report
	// "unchanged" without an extra read.
	if !changed {
		w.Header().Set("Ochakai-Unchanged", "true")
	}
	w.Header().Set("ETag", etagOf(out))
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	if wantsDocument(r) {
		writeDocument(w, status, out)
		return
	}
	writePlannedView(w, status, out, plan, notes)
}

// Ochakai-Plan is what ?dry_run=true answers with: the one word the write
// would have been (design doc 0061). It replaces Ochakai-Unchanged on a
// dry run rather than joining it — "unchanged" is one of the three values,
// and two headers saying overlapping things is how a client ends up
// reading only one of them.
//
// The words themselves are domain.Plans: the body says them too now, and
// a vocabulary spelled once in the package that owns it cannot drift
// between the two places it is written (design doc 0097).
const planHeader = "Ochakai-Plan"

// writeView responds with a read of one concept: the canonical document,
// the projection, and what this instance observed (design doc 0043 §3.5).
// refuseDocument answers a write at a `.md` of bytes that open with a
// frontmatter block ochakai cannot store: one that does not parse (SPEC
// §4, §11.1), or one naming a type it cannot hold. It names the other way
// out — a `.md` with no frontmatter, or no `type`, is stored as a file at
// that same path (OKF SPEC §3.2, decision 0162).
func refuseDocument(w http.ResponseWriter, why string) {
	writeErrorBody(w, http.StatusBadRequest, domain.CodeInvalid,
		"this `.md` opens with frontmatter that is not a concept ochakai can store: "+why+
			" — fix the frontmatter to write a concept, or leave the frontmatter (or its `type`) out "+
			"to store the bytes as a markdown file at this path (OKF SPEC §3.2)")
}

func writeView(w http.ResponseWriter, k *domain.Knowledge) {
	writePlannedView(w, http.StatusOK, k, "", nil)
}

// writePlannedView is the same answer from a write, carrying the one word
// the write turned out to be (design doc 0097) and whatever the parse
// read differently than the caller wrote it (design doc 0113). Both are
// empty on a read, which did none of the three words and parsed nothing
// the caller sent.
func writePlannedView(w http.ResponseWriter, status int, k *domain.Knowledge, plan string, notes []string) {
	v, err := okf.ViewOf(k)
	if err != nil {
		writeError(w, fmt.Errorf("render document: %w", err))
		return
	}
	v.Plan = plan
	v.Notes = notes
	writeJSON(w, status, v)
}

// writeDocument renders the concept as the document an export would write
// — server-owned keys included, since that is what a reader of a bundle
// sees and what `ochakai get` hands to an editor.
//
// A render failure after the status is out cannot be reported, so it is
// decided first: the concept came from the store, so failing here means the
// renderer cannot express something the store holds, which is a 500.
func writeDocument(w http.ResponseWriter, status int, k *domain.Knowledge) {
	doc, err := okf.Document(k)
	if err != nil {
		writeError(w, fmt.Errorf("render document: %w", err))
		return
	}
	w.Header().Set("Content-Type", documentMediaType)
	w.WriteHeader(status)
	_, _ = w.Write(doc)
}

// readJSON decodes the request body strictly: an unrecognized key is a 400
// naming it, the same shape rejectUnknownParams gives an unrecognized query
// key, and content trailing the JSON value is a 400 rather than silently
// discarded. Before design doc 0064 §2 neither was checked — a body key a
// server did not yet know was a 200 that dropped it, the same false-green
// shape ?dry_run= had as a query parameter before this doc closed that one.
//
// It reads through encoding/json/v2 because 0064 §2's rule was written
// here and only half kept: v1 matches field names without regard to case,
// so `{"RULING":…}` reached a handler that had declared `ruling`, and v1
// takes the last of a repeated name, so a body naming `ruling` twice was
// answered without either value being the one the caller could predict.
// Both are the refusal this function exists to make, and design doc 0122
// is where they became one. The strictness is the decoder's default now,
// which is why the string surgery that used to recover a field name from
// an error message is gone with it.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := jsontext.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	if err := jsonv2.UnmarshalDecode(dec, v, jsonv2.RejectUnknownMembers(true)); err != nil {
		// An oversized body is not malformed JSON, and calling it that
		// sends the caller looking for a syntax error in a payload that
		// is simply too big — readBody already answers 413 here.
		if maxErr, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeErrorBody(w, http.StatusRequestEntityTooLarge, domain.CodeTooLarge,
				fmt.Sprintf("request body exceeds %d bytes", maxErr.Limit))
			return false
		}
		// errors.Is on the wrapped sentinel rather than the == the two
		// packages' own examples use: the sentinel is what identifies the
		// refusal either way, and == is what errorlint stops us writing
		// (.golangci.yml — a comparison that starts failing the day a
		// layer wraps).
		if serr, ok := errors.AsType[*jsonv2.SemanticError](err); ok && errors.Is(serr.Err, jsonv2.ErrUnknownName) {
			writeError(w, service.Invalidf("unknown field %q", serr.JSONPointer.LastToken()))
			return false
		}
		if serr, ok := errors.AsType[*jsontext.SyntacticError](err); ok && errors.Is(serr.Err, jsontext.ErrDuplicateName) {
			writeError(w, service.Invalidf(
				"field %q appears twice: an object names each field once, and answering for the last of them "+
					"would decide silently which of the two you meant", serr.JSONPointer.LastToken()))
			return false
		}
		writeErrorBody(w, http.StatusBadRequest, domain.CodeInvalid, "invalid JSON: "+err.Error())
		return false
	}
	// The decoder read one value; anything after it is content nobody
	// declared, so it is refused rather than dropped. io.EOF is the only
	// answer that means the body ended there.
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		writeError(w, service.Invalidf("request body must be a single JSON value"))
		return false
	}
	// "\u0000" is valid JSON and decodes to a NUL, which no value a body
	// carries can be stored as (refuseUnstorableText says why).
	if p, ok := domain.NULAt(v); ok {
		writeError(w, service.Invalidf("%s", domain.NULRefusal("`"+p+"`")))
		return false
	}
	return true
}

// writeError maps a sentinel to the status and the machine-readable code
// that stand for it. The mapping lives here, once, rather than at the
// sixty-odd call sites: what a caller can branch on is the condition,
// and the condition is what the sentinel already names.
func writeError(w http.ResponseWriter, err error) {
	status, code, msg := errorAnswer(err)
	writeErrorBody(w, status, code, msg)
}

func errorAnswer(err error) (status int, code, msg string) {
	status, code = http.StatusInternalServerError, domain.CodeInternal
	var inputErr *service.InvalidInputError
	var unsupportedErr *service.UnsupportedError
	switch {
	case errors.Is(err, service.ErrForbidden):
		// A caller inside the bundle asking for more than their grant
		// (design doc 0109). A read outside the grant never reaches
		// here: it is store.ErrNotFound below, because the answer to
		// "is there anything at this address" is the boundary itself.
		status, code = http.StatusForbidden, domain.CodeForbidden
	case errors.Is(err, service.ErrReadOnly):
		// 403, not 404: the route exists and the request was understood.
		// This deployment declines to write (design doc 0040).
		status, code = http.StatusForbidden, domain.CodeReadOnly
	case errors.Is(err, store.ErrNotFound):
		status, code = http.StatusNotFound, domain.CodeNotFound
	case errors.Is(err, store.ErrConflict):
		// The If-Match precondition failed: the concept changed since read.
		status, code = http.StatusPreconditionFailed, domain.CodePreconditionFailed
	// The two conditions that share 409 are the reason the code exists:
	// on the wire they were one status and two sentences, and the
	// sentences are the half the compatibility policy lets move.
	case errors.Is(err, store.ErrAlreadyExists):
		status, code = http.StatusConflict, domain.CodeAlreadyExists
	case errors.Is(err, store.ErrNotDeleted):
		status, code = http.StatusConflict, domain.CodeNotDeleted
	case errors.As(err, &inputErr):
		status, code = http.StatusBadRequest, domain.CodeInvalid
	case errors.As(err, &unsupportedErr):
		status, code = http.StatusNotImplemented, domain.CodeUnsupported
	// The same condition arriving from the store rather than the service.
	// Every other path asks the service, which checks for a blob store
	// and says so; the archive reads the store directly, because whether
	// it needs one is a property of what the snapshot contains rather
	// than of the request. Without this the one endpoint that exists to
	// be a backup answered "internal error" for a deployment that has
	// file rows and no bucket — the true reason left in the server's log,
	// in exactly the case an operator most needs it.
	case errors.Is(err, store.ErrNoBlobStore):
		status, code = http.StatusNotImplemented, domain.CodeUnsupported
	}
	if status == http.StatusInternalServerError {
		// Every status above is a message a caller is meant to read; this
		// one is whatever the store or a driver said, which can carry SQL
		// text or a connection string. Logged for an operator instead of
		// put on the wire.
		slog.Default().Error("unhandled REST error", "error", err)
		return status, domain.CodeInternal, "internal error"
	}
	return status, code, err.Error()
}

// writeErrorBody is the one place the error envelope is spelled: a
// sentence for a person, a code for a client (design doc 0082 leaves a
// response-only addition outside the freeze).
func writeErrorBody(w http.ResponseWriter, status int, code, msg string) {
	// The request log wants the condition, and the wire already carries
	// it; handing it over here keeps the log from having to read the body
	// back (requestlog.go).
	if rec, ok := w.(codeRecorder); ok {
		rec.recordCode(code)
	}
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

// etagOf renders the concept's version as an ETag: the hash of its
// canonical document, quoted. A client echoes it in If-Match to update
// conditionally (design docs 0030, 0043 §3.4). It moves when the concept's
// content moves and at no other time — verifying, rejecting, or attaching
// a file all leave a held precondition valid, which the updated_at
// version could not do because it was also the row's write timestamp.
func etagOf(k *domain.Knowledge) string {
	return `"` + k.ContentHash + `"`
}

// parseIfMatch reads an optional If-Match precondition. Absent means no
// precondition — last write wins. Any value is taken as a concept ETag,
// quoted or not: it is an opaque token now, so there is no format to
// validate — a value that never matched anything simply fails the
// precondition with a 412, which is what a stale one does too.
//
// "*" is the one value refused, with a 400 naming it. RFC 9110 §13.1.1
// gives it a meaning ochakai does not implement — "only if a
// representation exists", the update-only mirror of the create-only
// If-None-Match "*" — and until design doc 0064 it was read as no
// precondition at all, so a caller sending it to guard against creating
// silently created. That is the shape §2 spent the freeze closing: an
// unimplemented spelling has to be named, not obeyed backwards. Refusing
// it is also what keeps the choice open. A 400 can be given RFC's meaning
// in a later release without breaking a caller, because nobody can be
// relying on a request that never succeeded; freezing either behaviour
// would settle it forever (design doc 0064 §2, §20.1).
func parseIfMatch(r *http.Request) (*string, error) {
	v := strings.TrimSpace(r.Header.Get("If-Match"))
	if v == "" {
		return nil, nil
	}
	if v == "*" {
		return nil, service.Invalidf(
			`If-Match "*" is not a precondition ochakai implements; send the version a prior read returned in the ETag header, or no If-Match at all`)
	}
	v = strings.Trim(v, `"`)
	return &v, nil
}

// rejectUnknownParams 400s on the lowest unknown query key, naming it —
// sorted rather than range order, so which key gets named does not
// depend on Go's randomized map iteration. Before design doc 0064 an
// unrecognized key was a silent no-op on every endpoint but one.
//
// fm.* is exempt only for a caller that passes "fm." among allowed: an
// unrecognized fm.* key already 400s downstream, once the service checks
// it against the concept's own vocabulary (checkedFilter), which is why
// frontmatterFilter's keys are validated by content there rather than
// enumerated here — but only on the two operations that read a
// Frontmatter filter at all (search, context). Every other operation has
// no such downstream check, so fm.* left exempt there would be the same
// silent no-op this function exists to close (issue #409).
//
// The literal key "fm." — an empty frontmatter key — is never accepted,
// even where fm.* is exempt: it has "fm." as a prefix of itself, so the
// exemption above would wave it through, and it is also the sentinel a
// caller passes in allowed to grant that exemption, so a plain
// slices.Contains(allowed, key) would wave it through a second way. Both
// would hand it to frontmatterFilter, which drops it silently (name ==
// "") — the third silent no-op issue #409 found, once the first two were
// closed.
//
// This is what makes it safe to add a query parameter after the freeze —
// an old server 400s a caller that sends one early, rather than silently
// ignoring it the way ?dry_run= was ignored by a server that did not
// know it yet.
//
// A key sent more than once is refused the same way unless it is one of
// repeatableParams. The contract declares every other query key with a
// scalar schema, and there is no reading of ?limit=10&limit=50 that
// answers what was asked: the server used to take the first value for
// most keys and the last for fm.*, so the same contradiction got two
// different silent answers on the same request. Naming it is the rule §2
// applied to unknown keys, unknown body keys and out-of-mode keys; a
// repeated scalar is the fourth spelling of the same silence, and the
// last one that can still be closed (design doc 0064 §2, §20.2).
func rejectUnknownParams(q url.Values, allowed ...string) error {
	allowFM := slices.Contains(allowed, "fm.")
	keys := make([]string, 0, len(q))
	for key := range q {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		name, isFM := strings.CutPrefix(key, "fm.")
		switch {
		case allowFM && isFM && name != "":
		case key != "fm." && slices.Contains(allowed, key):
		default:
			return service.Invalidf("unknown query parameter %q", key)
		}
		if len(q[key]) > 1 && !slices.Contains(repeatableParams, key) {
			return service.Invalidf(
				"query parameter %q was sent %d times; it takes one value, and the same key twice is a contradiction rather than a question",
				key, len(q[key]))
		}
	}
	return nil
}

// repeatableParams are the query keys the contract declares with an array
// schema, so repeating one is how a caller spells a set: ?type=Metric&type=Policy
// asks for either. Every other key is scalar and repeating it is a 400.
var repeatableParams = []string{"prefix", "status", "tag", "trust", "type"}

// bundleModeParams is history, limit and files: query keys the bundle GET
// handler declares for the address as a whole, but each is read in only
// some of its modes (archive, ?history, index.md, log.md, a concept or
// file's own address). rejectOutOfModeParams is what makes that precise —
// before design doc 0064 §2 item 2, a mode that did not read one of these
// silently ignored it instead of saying so.
//
// `cursor` joined them with the level listing (design doc 0101): it is
// read by one mode of this address, which is the property this list is
// for, and a parameter declared for the address has to be refused by name
// rather than as an unknown key everywhere else.
var bundleModeParams = []string{"history", "limit", "files", "cursor"}

// rejectOutOfModeParams 400s a bundleModeParams key present outside the
// mode that reads it, naming the mode — mode reads as "<key> is not
// meaningful <mode>", so it must fit that sentence (e.g. "with
// Accept: application/gzip", "on log.md"). allowed lists which of the
// three this mode does read; any other unrecognized key falls through to
// rejectUnknownParams's generic message.
func rejectOutOfModeParams(q url.Values, mode string, allowed ...string) error {
	for _, key := range bundleModeParams {
		if !q.Has(key) || slices.Contains(allowed, key) {
			continue
		}
		return service.Invalidf("%s is not meaningful %s", key, mode)
	}
	return rejectUnknownParams(q, allowed...)
}

// queryInt parses an optional numeric query parameter, rejecting a
// malformed value instead of silently treating it as unset (matching the
// MCP surface, where the JSON schema enforces types).
func queryInt(q url.Values, name string) (int, error) {
	s := q.Get(name)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, service.Invalidf("invalid %s %q (want an integer)", name, s)
	}
	return n, nil
}

// queryBool parses an optional boolean query parameter. Like queryInt it
// refuses what it cannot read rather than falling back to def: "?purge=1"
// answering 204 for a soft delete would tell the caller an id had been
// freed when it had not, and the two calls of a purge are meant to be
// deliberate (design doc 0031).
func queryBool(q url.Values, name string, def bool) (bool, error) {
	switch q.Get(name) {
	case "":
		return def, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, service.Invalidf("invalid %s %q (want true or false)", name, q.Get(name))
	}
}

// mediaTypeHeader is a stored media type as a Content-Type header. Plain
// text without a charset invites browser guessing, and the sniffer only
// passes UTF-8/UTF-16 text through, so it says which.
func mediaTypeHeader(mediaType string) string {
	if mediaType == "text/plain" {
		return "text/plain; charset=utf-8"
	}
	return mediaType
}

// serveDefensively sets the headers that decide what a browser is
// allowed to do with bytes somebody uploaded (design doc 0046 §3.2).
//
// nosniff on everything: the media type is decided here, by sniffing the
// bytes, and a browser that overrides it would be deciding it again from
// a filename or a guess.
//
// What may render in place is an image, a PDF or plain text
// (domain.InlineServable). Anything else is handed over as a download,
// under a sandbox with no origin, so that a document which happens to
// carry script — an SVG, an HTML file — has nowhere to run even if it
// arrives here. The web UI is served from this same origin, so "nowhere
// to run" is the whole of the protection: an inline SVG would be script
// in the origin holding the reader's IAP session.
//
// This is the delivery half of "receive it, do not render it". The write
// half still refuses those media types (design doc 0013), and this does
// not depend on it: a row written before that rule, or one whose bytes
// sniff differently here than in a browser, is covered either way.
func serveDefensively(w http.ResponseWriter, mediaType, name string) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	disposition := "inline"
	if !domain.InlineServable(mediaType) {
		disposition = "attachment"
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	// The name is one path segment with no control characters
	// (domain.ValidFileName), so the only character left that could
	// end the quoted string early is the quote itself.
	w.Header().Set("Content-Disposition",
		disposition+`; filename="`+strings.ReplaceAll(name, `"`, `\"`)+`"`)
}

// accessBody is the access policy on the wire: a document with one key,
// so the rules can grow a field without the body changing shape, and so
// the response is an object rather than a bare array (design doc 0064
// keeps every /api/v1 body an object).
type accessBody struct {
	Rules []domain.AccessRule `json:"rules"`
	// Version is the policy's ETag without the quotes, in the body for
	// the same reason a concept's content hash is in its summary: the
	// document a client reads back carries what a conditional write of
	// it needs, so `ochakai access --json` stays a document `-f` takes
	// back. Read-only — the precondition is the If-Match header, and a
	// version in a request body would be a second spelling of it.
	Version string `json:"version,omitempty"`
	// Mine are the rules that name the caller, present whenever a
	// policy bounds them and absent when nothing does — the same
	// absence the statistics' scope uses for "the whole bundle"
	// (design doc 0123). A pointer so that an empty list, which says
	// the caller sees nothing, is still sent.
	Mine *[]domain.AccessRule `json:"mine,omitempty"`
}

// nonNilRules keeps an empty policy an empty array rather than null.
// `rules` is required and an array in the contract, and a deployment
// with no boundary — the one every deployment starts as — answered with
// null until a test read one over the wire: no integration test had, so
// the contract check had nothing to check. A client generated from the
// spec would have refused the most ordinary response there is.
func nonNilRules(rules []domain.AccessRule) []domain.AccessRule {
	if rules == nil {
		return []domain.AccessRule{}
	}
	return rules
}
