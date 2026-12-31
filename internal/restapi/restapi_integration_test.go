package restapi

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/embed"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/service"
	"github.com/na0fu3y/ochakai/internal/store"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// testDatabaseURL is the test database, or a skip (see the store
// integration test for the docker one-liner).
func testDatabaseURL(t *testing.T) string {
	t.Helper()
	dbURL := testdb.URL(t)
	return dbURL
}

// lockLiveAttachments serializes, across the test packages sharing the
// test database, the tests that hold live attachments or scan them all
// (OKF export, ExportSnapshot.AttachmentMeta): bytes resolve against each
// own in-memory blob fake, so a foreign live attachment breaks a
// whole-KB scan. Key shared with the store and service test packages.
//
// Call it before newIntegrationServer: cleanups are LIFO, so the lock is
// released only after the test's rows are gone.
func lockLiveAttachments(t *testing.T) {
	t.Helper()
	ctx := context.Background() // outlives t.Context()'s pre-Cleanup cancel
	conn, err := pgx.Connect(ctx, testDatabaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(0x0c8a1a77)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) }) // closing the session releases the lock
}

// The lock above is a convention until something checks it, and a
// convention is what issue #546 was: one archive test out of five did not
// take it, and that one flaked twice in two days on a CI run where
// another package happened to be holding a live file. The failure was
// unreadable from here — `gzip: invalid header`, because the archive had
// answered with an error envelope whose first byte is `{`.
//
// So the rule is read back off the source: a test that asks for an
// archive scans every file the snapshot contains, and every file's bytes
// resolve against some other package's in-memory fake.
func TestEveryArchiveTestSerializesAgainstLiveFiles(t *testing.T) {
	src, err := os.ReadFile("restapi_integration_test.go")
	if err != nil {
		t.Fatal(err)
	}
	// Function bodies, split on the column-0 brace that ends each one.
	// Crude, and enough: this file's functions are all top-level.
	bodies := strings.Split(string(src), "\nfunc ")
	checked := 0
	for _, body := range bodies[1:] {
		name, _, _ := strings.Cut(body, "(")
		if name == "getArchive" || !strings.Contains(body, "getArchive(t,") {
			continue
		}
		checked++
		if !strings.Contains(body, "lockLiveAttachments(t)") {
			t.Errorf("%s asks for an archive without lockLiveAttachments(t): "+
				"a file another package holds resolves against a blob fake this "+
				"server cannot read, and the archive fails on it (#546)", name)
		}
	}
	if checked < 4 {
		t.Errorf("only %d archive tests found; the guard stopped matching them", checked)
	}
}

// newIntegrationService is a Service over a real, migrated PostgreSQL,
// skipping the test without OCHAKAI_TEST_DATABASE_URL.
//
// The pool's cleanup is registered rather than deferred, and registered
// here so that it is the last cleanup to run: the rows a test wrote are
// removed over HTTP (removeEntries), and a deferred Close would take the
// pool out from under those requests — leaving the rows behind in a
// database the next run reuses (issue #278).
func newIntegrationService(t *testing.T) *service.Service {
	t.Helper()
	ctx := context.Background() // outlives t.Context()'s pre-Cleanup cancel
	s, err := store.New(ctx, testDatabaseURL(t), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	return &service.Service{Store: s, Log: slog.New(slog.NewTextHandler(os.Stderr, nil))}
}

// newIntegrationServer serves a real PostgreSQL through the REST handler,
// checked against api/openapi.yaml on every request and response. The
// store comes back with it for the tests that swap in a blob fake.
func newIntegrationServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	svc := newIntegrationService(t)
	return checkedServer(t, Handler(svc)), svc.Store
}

// removeEntries frees the ids a test wrote once it ends, so that a
// developer reusing a test database across runs does not accumulate them:
// twenty leftover entries are enough to push a test's own entry out of a
// bounded hit list, and the failure reads as a search bug (issue #278).
//
// Two requests per id, because that is what freeing an id takes: the soft
// delete, then the purge that requires it — purging a live entry is a
// 409. A 404 from either is the state this wants, so only a request that
// never got an answer is worth reporting.
func removeEntries(t *testing.T, srv *httptest.Server, ids ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, id := range ids {
			for _, q := range []string{"", "?purge=true"} {
				req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md"+q, nil)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("cleaning up %s%s: %v", id, q, err)
					continue
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
					t.Errorf("cleaning up %s%s: status %d", id, q, resp.StatusCode)
				}
			}
		}
	})
}

// TestRESTIntegration walks one entry through the REST surface against a
// real PostgreSQL (skipped unless OCHAKAI_TEST_DATABASE_URL is set; see
// the store integration test for the docker one-liner): create, read,
// no-op update (Ochakai-Unchanged), browse, revisions, export, delete.
// A run-unique top-level id segment (doubling as a custom type) keeps
// reruns and other tests' rows out of the browse assertions.
func TestRESTIntegration(t *testing.T) {
	lockLiveAttachments(t) // the export step scans every live attachment
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restit")
	id := typ + "/sales/orders"
	entry := map[string]any{"type": typ, "id": id, "title": "REST round trip"}
	payload := docFrom(t, entry)

	// Create.
	resp := putDoc(t, srv.URL, id, payload, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Read it back. A read is a view: the document it is, the projection
	// to read it by, and what this instance observed (design doc 0043
	// §3.5).
	var got domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/sales/orders.md", &got)
	// The document named no status, so it reads as OKF's default rather
	// than as a draft — and nobody has confirmed it, which is what the
	// trust tier says (design doc 0046 §§3.9-3.10).
	if got.Summary.Title != "REST round trip" || got.Summary.Status != domain.StatusStable ||
		got.Summary.Trust != domain.TrustUnverified {
		t.Errorf("summary = %+v", got.Summary)
	}
	if !strings.Contains(got.Document, "title: REST round trip") {
		t.Errorf("document = %q", got.Document)
	}

	// A content-identical PUT writes nothing and says so in the header.
	// No If-None-Match this time: the same call replaces what it finds.
	resp = putDoc(t, srv.URL, typ+"/sales/orders", payload, false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Ochakai-Unchanged") != "true" {
		t.Errorf("no-op PUT: status = %d, Ochakai-Unchanged = %q",
			resp.StatusCode, resp.Header.Get("Ochakai-Unchanged"))
	}

	// index.md: under the run-unique top segment the "sales" directory
	// shows, and the level below shows the entry (with its type as
	// metadata in the projection).
	var root service.BrowseResult
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/index.md", &root)
	if len(root.Dirs) != 1 || root.Dirs[0].Name != "sales" || root.Dirs[0].Count != 1 {
		t.Errorf("index.md root = %+v", root)
	}
	var level service.BrowseResult
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/sales/index.md", &level)
	if len(level.Concepts) != 1 || level.Concepts[0].ID != id || string(level.Concepts[0].Type) != typ {
		t.Errorf("index.md level = %+v", level)
	}
	// And the same address without the Accept header is the file itself.
	doc := getText(t, srv.URL+"/api/v1/bundle/"+typ+"/sales/index.md")
	if !strings.Contains(doc, "# "+typ+"/sales") || !strings.Contains(doc, "(orders.md)") {
		t.Errorf("generated index.md:\n%s", doc)
	}

	// The object's own history is at the object's own address (design
	// doc 0046 §3.5): exactly the create, carrying the document it was.
	var revs struct {
		Revisions []domain.Revision `json:"revisions"`
	}
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md?history", &revs)
	if len(revs.Revisions) != 1 || revs.Revisions[0].Change != "create" ||
		!strings.Contains(revs.Revisions[0].Document, "title: REST round trip") {
		t.Errorf("revisions = %+v", revs.Revisions)
	}
	// The directory's log.md is the changes under it, in both
	// representations of the one address.
	logDoc := getText(t, srv.URL+"/api/v1/bundle/"+typ+"/log.md")
	if !strings.Contains(logDoc, "**Create**") ||
		!strings.Contains(logDoc, "("+strings.TrimPrefix(id, typ+"/")+".md)") {
		t.Errorf("generated log.md:\n%s", logDoc)
	}
	var changes struct {
		Changes []struct {
			Path   string `json:"path"`
			Change string `json:"change"`
		} `json:"changes"`
	}
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/log.md", &changes)
	if len(changes.Changes) != 1 || changes.Changes[0].Path != id+".md" ||
		changes.Changes[0].Change != "create" {
		t.Errorf("the JSON of a directory's log.md = %+v", changes.Changes)
	}

	// Neither is writable: they are generated, not stored, so a write to
	// one conflicts with what the address is (design doc 0046 §3.5).
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+typ+"/log.md", strings.NewReader("x"))
	// A `.md` PUT is a concept write and names the media type the spec
	// declares for one; the refusal below is about the address, and comes
	// before anything reads the body (design doc 0064 §15). A PUT
	// of index.md is not refused: it keeps subdirectory descriptions
	// (decision 0154).
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "text/markdown")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("PUT log.md = %d, want 409", resp.StatusCode)
	}

	// Export: the bundle carries the entry at its canonical path.
	resp, err = getArchive(t, srv.URL+"/api/v1/bundle/", "")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/gzip" {
		t.Fatalf("export: status = %d, content-type = %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Name == typ+"/sales/orders.md" {
			found = true
		}
	}
	if !found {
		t.Errorf("export bundle misses %s/sales/orders.md", typ)
	}

	// ?files=false skips the bytes: a CI backup can take the
	// entries from here and the files straight from GCS, which is both
	// cheaper and the only sane path once attachments outweigh the text.
	resp, err = getArchive(t, srv.URL+"/api/v1/bundle/", "files=false")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export without files: status = %d", resp.StatusCode)
	}
	gz, err = gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(hdr.Name, ".md") {
			t.Errorf("files=false still carried %s", hdr.Name)
		}
		if hdr.Name == typ+"/sales/orders.md" {
			found = true
		}
	}
	if !found {
		t.Errorf("files=false dropped the entries too")
	}

	// The export must survive crossing a batch boundary: entries are
	// fetched in groups so that peak memory does not scale with the
	// knowledge base, and an off-by-one there would silently drop
	// whichever entries fall past the first group.
	var planted []string
	for i := range exportBatch + 3 {
		id := fmt.Sprintf("%s/batch/%d", typ, i)
		planted = append(planted, id)
		body := docFrom(t, map[string]any{"type": typ, "id": id, "title": fmt.Sprintf("batch %d", i)})
		resp := putDoc(t, srv.URL, id, body, true)
		resp.Body.Close()
	}
	removeEntries(t, srv, planted...)
	resp, err = getArchive(t, srv.URL+"/api/v1/bundle/", "files=false")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("archive status = %d: %s", resp.StatusCode, b)
	}
	gz, err = gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	inBundle := map[string]bool{}
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("bundle truncated: %v", err)
		}
		inBundle[hdr.Name] = true
	}
	for _, id := range planted {
		if !inBundle[id+".md"] {
			t.Errorf("export dropped %s across a batch boundary", id)
		}
	}

	// Delete, then the entry is gone.
	req, _ = http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+typ+"/sales/orders.md", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("delete status = %d", resp.StatusCode)
	}
	resp, err = http.Get(srv.URL + "/api/v1/bundle/" + typ + "/sales/orders.md")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("get after delete = %d, want 404", resp.StatusCode)
	}
}

// TestRESTIntegrationAttachments covers the attachment surface the web
// UI leans on: hit lists carry attachment metadata (filled in batch),
// and attachment GETs answer conditional requests from metadata alone
// (ETag = content hash, If-None-Match → 304).
func TestRESTIntegrationAttachments(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	typ := testdb.Unique(t, "restatt")
	payload := docFrom(t, map[string]any{"type": typ, "id": typ + "/reading", "title": "attachment hits"})
	resp := putDoc(t, srv.URL, typ+"/reading", payload, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	png := append([]byte("\x89PNG\r\n\x1a\n"), []byte("hit thumbnail bytes")...)
	attURL := srv.URL + "/api/v1/bundle/" + typ + "/reading/weekly.png"
	req, _ := http.NewRequest(http.MethodPut, attURL, bytes.NewReader(png))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	// 201: this address held nothing before (design doc 0064, matching
	// what a concept PUT already answers).
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("attach status = %d, want 201", resp.StatusCode)
	}
	// The spec has declared ETag on this response since design doc 0064;
	// the code never sent it until §12.3 (issue #470).
	putETag := resp.Header.Get("ETag")
	if putETag == "" {
		t.Error("file PUT response carries no ETag")
	}

	// Replacing the same file's bytes is 200, not 201: the address
	// already held an object.
	req, _ = http.NewRequest(http.MethodPut, attURL, bytes.NewReader(png))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("re-PUT status = %d, want 200", resp.StatusCode)
	}

	// The listing carries the attachment metadata.
	var hits struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?sort=verified_at&type="+typ, &hits)
	if len(hits.Hits) != 1 || len(hits.Hits[0].Files) != 1 ||
		hits.Hits[0].Files[0].Name != "weekly.png" ||
		hits.Hits[0].Files[0].MediaType != "image/png" {
		t.Fatalf("hits should carry attachment metadata: %+v", hits.Hits)
	}
	sum := hits.Hits[0].Files[0].SHA256
	if putETag != `"`+sum+`"` {
		t.Errorf("file PUT ETag = %q, want %q", putETag, `"`+sum+`"`)
	}

	// Plain GET: bytes, content-hash ETag, revalidation policy.
	resp, err = http.Get(attURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != string(png) {
		t.Fatalf("attachment GET: status = %d, %d bytes", resp.StatusCode, len(body))
	}
	if resp.Header.Get("ETag") != `"`+sum+`"` || resp.Header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("caching headers = %q / %q", resp.Header.Get("ETag"), resp.Header.Get("Cache-Control"))
	}
	// A PNG renders in place, and says so with no sandbox on it; the
	// sniffed type is never re-decided by the browser (design doc 0046
	// §3.2).
	if d := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(d, "inline;") {
		t.Errorf("Content-Disposition = %q, want inline for an image", d)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", resp.Header.Get("X-Content-Type-Options"))
	}
	if csp := resp.Header.Get("Content-Security-Policy"); csp != "" {
		t.Errorf("Content-Security-Policy = %q on an image served inline", csp)
	}

	// Accept: application/json on the same address answers metadata, not
	// bytes — the only way to read a file's sha256 without downloading it
	// (design doc 0064).
	req, _ = http.NewRequest(http.MethodGet, attURL, nil)
	req.Header.Set("Accept", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var meta domain.File
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || meta.SHA256 != sum || meta.Name != "weekly.png" {
		t.Fatalf("Accept: application/json on a file = %d, meta %+v, want 200 with sha256 %q", resp.StatusCode, meta, sum)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	// Conditional GET with the current hash: 304, no body.
	req, _ = http.NewRequest(http.MethodGet, attURL, nil)
	req.Header.Set("If-None-Match", `"`+sum+`"`)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified || len(body) != 0 {
		t.Errorf("conditional GET = %d with %d bytes, want 304 empty", resp.StatusCode, len(body))
	}

	// A stale hash still gets the bytes.
	req, _ = http.NewRequest(http.MethodGet, attURL, nil)
	req.Header.Set("If-None-Match", `"deadbeef"`)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != string(png) {
		t.Errorf("stale conditional GET = %d with %d bytes, want 200 with the file", resp.StatusCode, len(body))
	}

	// Detach: the attachment goes away, the entry stays.
	req, _ = http.NewRequest(http.MethodDelete, attURL, nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("detach status = %d, want 204", resp.StatusCode)
	}
	resp, err = http.Get(attURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET a detached attachment = %d, want 404", resp.StatusCode)
	}

	// Soft-delete the entry so its attachment row does not stay live in
	// the shared test database: other packages' tests scan all live
	// attachments (the export snapshot) and resolve bytes from their own
	// blob stores, while this test's bytes live only in this process.
	req, _ = http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+typ+"/reading.md", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("cleanup delete status = %d", resp.StatusCode)
	}
}

// memBlobStore is a minimal in-memory blob.Store for the attachment
// round-trip without GCS.
type memBlobStore map[string][]byte

func (m memBlobStore) Put(_ context.Context, sum, _ string, data []byte) error {
	if _, ok := m[sum]; !ok {
		m[sum] = append([]byte(nil), data...)
	}
	return nil
}

func (m memBlobStore) Get(_ context.Context, sum string) ([]byte, error) {
	data, ok := m[sum]
	if !ok {
		return nil, fmt.Errorf("mem blob store: %s not found", sum)
	}
	return data, nil
}

func (m memBlobStore) Delete(_ context.Context, sum string) error {
	delete(m, sum) // already gone is success, like GCS
	return nil
}

// docFrom renders a test's entry map as the OKF document the server takes
// (design doc 0043 §3.5). The maps stay: they are how these tests say
// "an entry with these fields", and only the wire format changed.
func docFrom(t *testing.T, entry map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var k domain.Knowledge
	if err := json.Unmarshal(raw, &k); err != nil {
		t.Fatal(err)
	}
	doc, err := okf.Canonical(&k)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// putDoc writes a document to id. onlyIfAbsent asks for a create, which
// is what the tests that used to POST mean.
// postRuling records one human ruling on an entry. The body travels as a
// string so a test can send one the vocabulary refuses.
func postRuling(base, id, body string) (*http.Response, error) {
	return http.Post(base+"/api/v1/review/"+id, "application/json", strings.NewReader(body))
}

func putDoc(t *testing.T, base, id string, doc []byte, onlyIfAbsent bool) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, base+"/api/v1/bundle/"+id+".md", bytes.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "text/markdown")
	if onlyIfAbsent {
		req.Header.Set("If-None-Match", "*")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// getText fetches a path without asking for JSON — what a reader of the
// bundle gets.
func getText(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", url, resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
		t.Errorf("GET %s: content-type = %q, want markdown", url, ct)
	}
	return string(body)
}

func getJSON(t *testing.T, url string, v any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The reserved paths answer with a file unless asked otherwise
	// (design doc 0046 §§3.7-3.8); every other path ignores this.
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s = %d: %s", url, resp.StatusCode, body)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("GET %s: decode: %v", url, err)
	}
}

// getMarkdown fetches a generated file as the file it is — no Accept,
// which is what a browser or a curl sends and what the reserved paths
// answer with (design doc 0046 §§3.7-3.8).
func getMarkdown(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", url, resp.StatusCode, body)
	}
	return string(body)
}

// Guard: the vocabulary domain.Rulings names is exactly the one the
// review face accepts. Every surface quotes that list — the refusal
// text, docs/surface.md's VOCAB count, the OpenAPI enum — so a fourth
// arm added to the handler without a word added to the list would go out
// undocumented and uncounted, and a word removed would leave the list
// promising something that 400s.
func TestRESTIntegrationEveryRulingIsAccepted(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restit")
	id := typ + "/ruled-on"
	removeEntries(t, srv, id)
	putDoc(t, srv.URL, id, docFrom(t, map[string]any{"type": typ, "id": id}), true).Body.Close()

	// One value is left: a rejection is a deletion (design doc 0135), and
	// the ruling that takes one back is a person putting the concept back.
	// What a ruling outside the list does is restapi_test.go's
	// TestReviewRefusesRulingsItCannotRecord — a body the spec refuses is
	// one this suite cannot send, because every request here is validated
	// against api/openapi.yaml before it is answered.
	for _, ruling := range []string{"verified"} {
		if !slices.Contains(domain.Rulings, ruling) {
			t.Fatalf("this test rules %q, which domain.Rulings no longer names", ruling)
		}
		resp, err := postRuling(srv.URL, id, `{"ruling":"`+ruling+`"}`)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("ruling %q = %d: %s", ruling, resp.StatusCode, body)
		}
	}
	for _, ruling := range domain.Rulings {
		if !slices.Contains([]string{"verified"}, ruling) {
			t.Errorf("domain.Rulings names %q, which this test never sends", ruling)
		}
	}
}

// POST /api/v1/review/{id} {"ruling":"verified"} records a verification
// against the entry as it stands. The second call is the point:
// re-affirming an entry that is already verified is what empties the
// review feeds, and PUT cannot do it (design doc 0025 §6, respelled onto
// the one ruling face by 0055).
func TestRESTIntegrationVerify(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restit")
	id := typ + "/verify-me"
	payload := docFrom(t, map[string]any{"type": typ, "id": id, "title": "verify round trip"})
	resp := putDoc(t, srv.URL, id, payload, true)
	if resp.StatusCode != http.StatusCreated {
		resp.Body.Close()
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	var created domain.View
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	// A create returns the entry, so it returns the version with it: a
	// client that creates and then updates conditionally should not have
	// to GET the entry it just wrote to learn what to put in If-Match.
	hash := created.Summary.ContentHash
	if got, want := resp.Header.Get("ETag"), `"`+hash+`"`; got != want || hash == "" {
		t.Errorf("create ETag = %q, want %q", got, want)
	}

	verify := func() domain.View {
		t.Helper()
		resp, err := postRuling(srv.URL, id, `{"ruling":"verified"}`)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("verify = %d: %s", resp.StatusCode, body)
		}
		if resp.Header.Get("ETag") == "" {
			t.Error("verify response carries no ETag")
		}
		var v domain.View
		if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	first := verify()
	// The test server reads no identity, so the confirmation is a
	// process's: machine-confirmed, not human-reviewed (SPEC §5.3).
	if len(first.Observed.Verified) != 1 || first.Summary.Trust != domain.TrustMachine {
		t.Fatalf("verify appended nothing: %+v", first.Observed.Verified)
	}
	// The ledger is an observation, so it travels beside the document
	// rather than inside it, and confirming an entry moves no version
	// (design docs 0009, 0043 §§3.2, 3.4).
	if strings.Contains(first.Document, "verified") {
		t.Errorf("verification leaked into the document: %q", first.Document)
	}
	if first.Summary.ContentHash != hash {
		t.Errorf("verify moved the version: %q -> %q", hash, first.Summary.ContentHash)
	}
	// Re-verifying appends rather than replacing, so the ledger answers
	// "how often, and by whom" (design doc 0043 §3.2).
	second := verify()
	if len(second.Observed.Verified) != 2 {
		t.Fatalf("re-verify replaced the ledger: %+v", second.Observed.Verified)
	}
	if !second.Observed.LastVerified().At.After(first.Observed.LastVerified().At) {
		t.Errorf("re-verify did not move the newest verification: %v -> %v",
			first.Observed.LastVerified().At, second.Observed.LastVerified().At)
	}

	resp, err := postRuling(srv.URL, typ+"/no-such-entry", `{"ruling":"verified"}`)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("verify of a missing entry = %d, want 404", resp.StatusCode)
	}

	// Leave nothing live behind: the test database is shared (CONTRIBUTING).
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("cleanup delete status = %d", resp.StatusCode)
	}
}

// TestRESTIntegrationVerifyIfMatch covers the review face's If-Match,
// the same opt-in precondition PUT and DELETE take: a verification lands
// only on the version the caller read, a stale one is a 412 with nothing
// recorded, and a retry is safe — on a stable concept the ETag does not
// move, so the retry appends a row, and on a draft the first verification
// publishes it, so the retry meets a new version and fails.
func TestRESTIntegrationVerifyIfMatch(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	typ := testdb.Unique(t, "restit")

	create := func(id string, status domain.Status) string {
		t.Helper()
		resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
			"type": typ, "id": id, "title": "verify " + string(status), "status": status,
		}), true)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create %s = %d", id, resp.StatusCode)
		}
		t.Cleanup(func() {
			req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md", nil)
			if resp, err := http.DefaultClient.Do(req); err == nil {
				resp.Body.Close()
			}
		})
		return strings.Trim(resp.Header.Get("ETag"), `"`)
	}
	verify := func(id, ifMatch string) (int, domain.View, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/review/"+id, strings.NewReader(`{"ruling":"verified"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", ifMatch)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v domain.View
		if resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
				t.Fatal(err)
			}
			return resp.StatusCode, v, resp.Header.Get("ETag")
		}
		var e struct{ Code string }
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return resp.StatusCode, v, e.Code
	}
	verifications := func(id string) int {
		t.Helper()
		var v domain.View
		getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &v)
		return len(v.Observed.Verified)
	}

	stable := typ + "/stable"
	hash := create(stable, domain.StatusStable)
	const stale = "0000000000000000000000000000000000000000000000000000000000000000"
	if code, _, errCode := verify(stable, `"`+stale+`"`); code != http.StatusPreconditionFailed || errCode != domain.CodePreconditionFailed {
		t.Fatalf("stale If-Match = %d %s, want 412 precondition_failed", code, errCode)
	}
	if n := verifications(stable); n != 0 {
		t.Fatalf("a failed precondition recorded %d verifications", n)
	}
	code, first, etag := verify(stable, `"`+hash+`"`)
	if code != http.StatusOK || len(first.Observed.Verified) != 1 {
		t.Fatalf("current If-Match = %d, ledger %+v", code, first.Observed.Verified)
	}
	if etag != `"`+hash+`"` {
		t.Errorf("verifying a stable concept moved the ETag: %q -> %s", hash, etag)
	}
	// The retry a client makes after losing the response: the version
	// did not move, so it lands again — one more row by the same caller.
	if code, again, _ := verify(stable, hash); code != http.StatusOK || len(again.Observed.Verified) != 2 {
		t.Fatalf("retried verify = %d, ledger %+v", code, again.Observed.Verified)
	}

	draft := typ + "/draft"
	draftHash := create(draft, domain.StatusDraft)
	code, published, etag := verify(draft, `"`+draftHash+`"`)
	if code != http.StatusOK || published.Summary.Status != domain.StatusStable || len(published.Observed.Verified) != 1 {
		t.Fatalf("verify of a draft = %d, status %q, ledger %+v", code, published.Summary.Status, published.Observed.Verified)
	}
	if published.Summary.Trust == domain.TrustUnverified {
		t.Errorf("the verification does not stand for the published content: trust %q", published.Summary.Trust)
	}
	if etag == `"`+draftHash+`"` {
		t.Errorf("publishing the draft left the ETag at %s", etag)
	}
	// The retry meets the version the first attempt published.
	if code, _, errCode := verify(draft, draftHash); code != http.StatusPreconditionFailed || errCode != domain.CodePreconditionFailed {
		t.Fatalf("retried draft verify = %d %s, want 412 precondition_failed", code, errCode)
	}
	if n := verifications(draft); n != 1 {
		t.Errorf("the failed retry recorded a verification: %d rows", n)
	}

	// A stale version on a draft publishes nothing.
	other := typ + "/draft-stale"
	create(other, domain.StatusDraft)
	if code, _, _ := verify(other, stale); code != http.StatusPreconditionFailed {
		t.Fatalf("stale If-Match on a draft = %d, want 412", code)
	}
	var still domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+other+".md", &still)
	if still.Summary.Status != domain.StatusDraft {
		t.Errorf("a failed precondition published the draft: status %q", still.Summary.Status)
	}

	if code, _, _ := verify(typ+"/missing", stale); code != http.StatusNotFound {
		t.Errorf("If-Match on a missing concept = %d, want 404", code)
	}
}

// TestRESTIntegrationConceptConditionalGET covers a concept's own GET
// answering If-None-Match with 304, the same way both file branches on
// this address already did (design doc 0064 §14.2, issue #470): the
// ETag was always computed, but a concept's GET never compared it, so a
// client sending a matching If-None-Match always got a 200 back.
func TestRESTIntegrationConceptConditionalGET(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restit")
	id := typ + "/conditional-get"
	payload := docFrom(t, map[string]any{"type": typ, "id": id, "title": "conditional get"})
	resp := putDoc(t, srv.URL, id, payload, true)
	if resp.StatusCode != http.StatusCreated {
		resp.Body.Close()
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	resp.Body.Close()
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("create carried no ETag")
	}
	defer func() {
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md", nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()

	bundle := srv.URL + "/api/v1/bundle/" + id + ".md"

	// The current ETag: 304, no body.
	req, _ := http.NewRequest(http.MethodGet, bundle, nil)
	req.Header.Set("If-None-Match", etag)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified || len(body) != 0 {
		t.Errorf("conditional GET with the current ETag = %d with %d bytes, want 304 empty", resp.StatusCode, len(body))
	}

	// A stale ETag still gets the document.
	req, _ = http.NewRequest(http.MethodGet, bundle, nil)
	req.Header.Set("If-None-Match", `"deadbeef"`)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(body) == 0 {
		t.Errorf("conditional GET with a stale ETag = %d with %d bytes, want 200 with a body", resp.StatusCode, len(body))
	}

	// Neither form is for a cache to keep: a verification changes both and
	// moves no ETag, so a kept copy would be revalidated and served.
	for _, accept := range []string{"text/markdown", "application/json"} {
		req, _ = http.NewRequest(http.MethodGet, bundle, nil)
		req.Header.Set("Accept", accept)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", accept, got)
		}
	}
}

// TestUnimplementedPreconditionsAreNamed pins the last of the silences
// design doc 0064 §20 closed before the freeze. Each spelling below was
// accepted and then dropped, so a caller who sent a precondition got the
// unconditioned write or read it was trying to prevent — the shape §2
// spent the record closing, one header along. A 400 is also the only
// answer that can still change afterwards: nothing can come to depend on
// a request that always failed.
func TestUnimplementedPreconditionsAreNamed(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "precond")
	id := typ + "/subject"
	payload := docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "precondition subject",
		"description": "a concept to condition writes on", "body": "body",
	})
	resp := putDoc(t, srv.URL, id, payload, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	defer func() {
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md", nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()

	concept := srv.URL + "/api/v1/bundle/" + id + ".md"
	file := srv.URL + "/api/v1/bundle/" + typ + "/note.txt"
	cases := []struct {
		name, method, url, header, value string
	}{
		// RFC 9110 reads "*" here as "only if a representation exists",
		// the update-only mirror of the create-only If-None-Match "*".
		// ochakai read it as no precondition at all, so a caller sending
		// it to avoid creating anything created (§20.1).
		{"If-Match * on a write", http.MethodPut, concept, "If-Match", "*"},
		{"If-Match * on a delete", http.MethodDelete, concept, "If-Match", "*"},
		{"If-Match * on a review", http.MethodPost, srv.URL + "/api/v1/review/" + id, "If-Match", "*"},
		// An entity-tag here means "write only if it is *not* this
		// version", which a knowledge store has no use for (§20.4).
		{"If-None-Match version on a write", http.MethodPut, concept, "If-None-Match", `"deadbeef"`},
		// On a read "*" means "only if nothing is here", the opposite of
		// the cache validator the header is otherwise used as (§20.4).
		{"If-None-Match * on a read", http.MethodGet, concept, "If-None-Match", "*"},
		// The contract declares both on this operation because one
		// address writes concepts and files, but only a concept has the
		// version they name; a file write read neither (§20.4).
		{"If-Match on a file write", http.MethodPut, file, "If-Match", `"deadbeef"`},
		{"If-None-Match on a file write", http.MethodPut, file, "If-None-Match", "*"},
		{"If-Match on a file delete", http.MethodDelete, file, "If-Match", `"deadbeef"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var body io.Reader
			switch c.method {
			case http.MethodPut:
				body = strings.NewReader(string(payload))
			case http.MethodPost:
				body = strings.NewReader(`{"ruling":"verified"}`)
			}
			req, _ := http.NewRequest(c.method, c.url, body)
			switch c.method {
			case http.MethodPut:
				req.Header.Set("Content-Type", "text/markdown")
			case http.MethodPost:
				req.Header.Set("Content-Type", "application/json")
			}
			req.Header.Set(c.header, c.value)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			got, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("%s %s with %s: %s = %d, want 400 (body: %s)",
					c.method, c.url, c.header, c.value, resp.StatusCode, got)
			}
			if !strings.Contains(string(got), c.header) {
				t.Errorf("the 400 does not name %s: %s", c.header, got)
			}
		})
	}
}

// TestRESTIntegrationUsageBacklinksAndMove covers what the REST
// integration tests had never called — report_outcome, usage, the
// links_to reverse lookup, and move — which also left them outside the
// contract check (design doc 0035 §3.2). The move is the assertion worth having: design
// doc 0021 promises a rename carries everything keyed by the id and
// rewrites inbound references, so the insight that linked to the metric
// must still link to it afterwards, at its new address.
func TestRESTIntegrationUsageBacklinksAndMove(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	root := testdb.Unique(t, "restumb")
	metric, insight := root+"/revenue", root+"/revenue-reading"
	create := func(id, title, body string) {
		t.Helper()
		payload := docFrom(t, map[string]any{
			"type": root, "id": id, "title": title, "body": body,
		})
		resp := putDoc(t, srv.URL, id, payload, true)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("create %s = %d: %s", id, resp.StatusCode, b)
		}
	}
	create(metric, "Revenue", "The headline number.")
	create(insight, "Reading revenue", "Seasonality caveats for [Revenue](/"+metric+".md).")
	removeEntries(t, srv, metric, insight)

	// The same edge arrives with the metric itself: a read of a concept
	// carries the rows of what links at it, because the caveat points at
	// the metric and a reader of the metric alone would never see it
	// (design doc 0106). Rows, not documents — the insight's own read
	// below shows the other side, an entry nothing links at carrying no
	// linked_from at all.
	var read domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+metric+".md", &read)
	if len(read.LinkedFrom) != 1 || read.LinkedFrom[0].ID != insight {
		t.Fatalf("linked_from of %s = %+v, want just %s", metric, read.LinkedFrom, insight)
	}
	if got := read.LinkedFrom[0]; got.Trust != domain.TrustUnverified || got.Status != domain.StatusStable {
		t.Errorf("linked_from row = %+v, want the projection's trust and lifecycle", got)
	}
	read = domain.View{} // a decode leaves absent keys alone
	getJSON(t, srv.URL+"/api/v1/bundle/"+insight+".md", &read)
	if read.LinkedFrom != nil {
		t.Errorf("linked_from of %s = %+v, want none — nothing links at the insight", insight, read.LinkedFrom)
	}

	// The reverse edge: the insight links to the metric, not the other
	// way round. It is a filter on the search face (design doc 0046
	// §3.5), and with no query it lists rather than ranks.
	var backlinks struct {
		Hits   []domain.SearchHit `json:"hits"`
		Cursor string             `json:"cursor,omitempty"`
	}
	linksTo := func(id string) string {
		return srv.URL + "/api/v1/search?links_to=" + url.QueryEscape(id)
	}
	getJSON(t, linksTo(metric), &backlinks)
	if len(backlinks.Hits) != 1 || backlinks.Hits[0].ID != insight {
		t.Fatalf("links_to %s = %+v, want just %s", metric, backlinks.Hits, insight)
	}
	if backlinks.Cursor != "" {
		t.Errorf("a one-page listing handed out a cursor: %q", backlinks.Cursor)
	}
	// It is a filter, so it narrows with the rest of them — which is
	// what the endpoint it replaced could not do.
	var narrowed struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, linksTo(metric)+"&type="+url.QueryEscape(root), &narrowed)
	if len(narrowed.Hits) != 1 {
		t.Errorf("links_to narrowed by type = %+v, want the insight", narrowed.Hits)
	}
	getJSON(t, linksTo(metric)+"&status=deprecated", &narrowed)
	if len(narrowed.Hits) != 0 {
		t.Errorf("links_to narrowed to a status nothing has = %+v, want none", narrowed.Hits)
	}

	// Report an outcome, then read the totals back.
	report, _ := json.Marshal(map[string]string{"outcome": "worked", "note": "ran it against last quarter"})
	resp, err := http.Post(srv.URL+"/api/v1/usage/"+metric, "application/json", bytes.NewReader(report))
	if err != nil {
		t.Fatal(err)
	}
	var reported domain.Usage
	if err := json.NewDecoder(resp.Body).Decode(&reported); err != nil {
		t.Fatalf("report outcome: decode: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || reported.Worked != 1 {
		t.Fatalf("report outcome = %d, worked = %d, want 200 and 1", resp.StatusCode, reported.Worked)
	}
	var usage domain.Usage
	getJSON(t, srv.URL+"/api/v1/usage/"+metric, &usage)
	if usage.Worked != 1 {
		t.Errorf("usage after one worked report = %+v", usage)
	}
	// The note comes back on the read, on a worked report as much as on
	// a failed one — the evidence that promotes a draft is the same
	// mechanism as the evidence that demotes trust (design doc 0137).
	if len(usage.Reports) != 1 || usage.Reports[0].Note != "ran it against last quarter" {
		t.Errorf("reports after one noted worked report = %+v", usage.Reports)
	}
	if len(usage.Reports) == 1 && usage.Reports[0].Outcome != "worked" {
		t.Errorf("report outcome = %q, want worked", usage.Reports[0].Outcome)
	}
	// A listing fills usage from its own aggregate, so the feed carries
	// the counts and not the notes (0137 §2). A hit that grew a reports
	// array would be a per-row query nobody asked for. The listing is
	// scoped to this test's own subtree: the database is shared with
	// other packages' tests, and their rows are not this test's to judge.
	var feed struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?sort=usage&limit=50&prefix="+url.QueryEscape(root), &feed)
	if !slices.ContainsFunc(feed.Hits, func(h domain.SearchHit) bool { return h.ID == metric }) {
		t.Errorf("usage listing under %s = %+v, want %s in it", root, feed.Hits, metric)
	}
	for _, h := range feed.Hits {
		if h.Usage != nil && len(h.Usage.Reports) > 0 {
			t.Errorf("listing hit %s carries notes: %+v", h.ID, h.Usage.Reports)
		}
	}

	// Move, and check the insight's link came along (design doc 0021).
	// The destination is registered for removal as well: the id the move
	// frees and the id it takes are two rows to clean up, and which of
	// them exists at the end depends on how far this test got.
	moved := root + "/finance/revenue"
	removeEntries(t, srv, moved)
	move, _ := json.Marshal(map[string]string{"from": metric, "to": moved})
	resp, err = http.Post(srv.URL+"/api/v1/move", "application/json", bytes.NewReader(move))
	if err != nil {
		t.Fatal(err)
	}
	var after domain.View
	if err := json.NewDecoder(resp.Body).Decode(&after); err != nil {
		t.Fatalf("move: decode: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || after.ID != moved {
		t.Fatalf("move = %d, id = %q, want 200 and %q", resp.StatusCode, after.ID, moved)
	}
	backlinks.Hits = nil
	getJSON(t, linksTo(moved), &backlinks)
	if len(backlinks.Hits) != 1 || backlinks.Hits[0].ID != insight {
		t.Errorf("links_to after the move = %+v, want the insight to have followed", backlinks.Hits)
	}

	// Usage is keyed by the id, so it moved too.
	usage = domain.Usage{}
	getJSON(t, srv.URL+"/api/v1/usage/"+moved, &usage)
	if usage.Worked != 1 {
		t.Errorf("usage after the move = %+v, want the worked report to have followed", usage)
	}
}

// The path scope reaching the wire (design doc 0041): a search narrowed
// to one subtree, the same search widened to two, and the sibling
// directory whose name merely starts with the scope staying out of both.
// Running through checkedServer also validates the new `prefix` parameter
// against api/openapi.yaml, so the spec cannot describe a filter the
// server does not have (design doc 0035 §3.2).
//
// The link expansion is the part worth pinning: get_context follows links
// out of the scope on purpose, because a team's metric citing the shared
// glossary is exactly the case the one-call read exists for
// (design doc 0041 §2.6).
func TestRESTIntegrationPrefixScopesSearchNotLinks(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	// A run-unique root keeps other tests' rows (and reruns) out of the
	// assertions, the way the other REST integration tests do it.
	root := testdb.Unique(t, "scope")
	term := root + "/company/glossary/activation"
	entries := []struct{ id, body string }{
		// The team metric cites the shared term, so context must reach it.
		{root + "/teams/growth/metrics/activation", "see [activation](/" + term + ".md)"},
		{term, "the company-wide definition"},
		{root + "/teams/growth-archive/metrics/activation", "retired"},
	}
	var ids []string
	for _, e := range entries {
		payload := docFrom(t, map[string]any{
			"type": "Metric", "id": e.id, "title": "activation " + root,
			"description": "an entry about " + root, "body": e.body,
		})
		resp := putDoc(t, srv.URL, e.id, payload, true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: status %d", e.id, resp.StatusCode)
		}
		ids = append(ids, e.id)
	}
	removeEntries(t, srv, ids...)

	search := func(query string) []string {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/v1/search?" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET ?%s: status %d", query, resp.StatusCode)
		}
		var got struct {
			Hits []domain.SearchHit `json:"hits"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, h := range got.Hits {
			if strings.HasPrefix(h.ID, root+"/") {
				out = append(out, h.ID)
			}
		}
		slices.Sort(out)
		return out
	}

	// Unscoped, the query reaches all three — otherwise the scoped
	// assertions below would pass for the wrong reason.
	if all := search("q=" + root + "&limit=50"); len(all) != 3 {
		t.Fatalf("unscoped search found %v, want all 3 entries", all)
	}

	scoped := search("q=" + root + "&limit=50&prefix=" + root + "/teams/growth")
	want := []string{root + "/teams/growth/metrics/activation"}
	if !slices.Equal(scoped, want) {
		t.Errorf("scoped search = %v, want %v (growth-archive is a different directory)", scoped, want)
	}

	widened := search(fmt.Sprintf("q=%s&limit=50&prefix=%s/teams/growth&prefix=%s/company", root, root, root))
	want = []string{term, root + "/teams/growth/metrics/activation"}
	if !slices.Equal(widened, want) {
		t.Errorf("two scopes = %v, want %v", widened, want)
	}

	// A scope that cannot lead an id is a 400, not a silent everything.
	resp, err := http.Get(srv.URL + "/api/v1/search?q=" + root + "&prefix=" + url.QueryEscape("a//b"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("malformed prefix status = %d, want 400", resp.StatusCode)
	}

	// The shared term's own read names both metrics that cite it — the
	// edge search scoping never touches (design doc 0106): a reader of
	// the term sees what depends on it whatever subtree they searched.
	var termRead domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+term+".md", &termRead)
	linked := map[string]bool{}
	for _, row := range termRead.LinkedFrom {
		linked[row.ID] = true
	}
	if !linked[root+"/teams/growth/metrics/activation"] {
		t.Errorf("linked_from = %v; the citing metric must be named on the term's read", termRead.LinkedFrom)
	}
}

// The write path is a document, and PUT is the whole of it (design doc
// 0043 §3.5): create-or-replace, with the preconditions carrying what
// used to be the difference between POST and PUT.
func TestRESTIntegrationDocumentWrites(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restdoc") + "/revenue"
	removeEntries(t, srv, id)
	const doc = "---\ntype: Metric\ntitle: 売上\nowner: finance\n---\n\n本文。\n"

	// A create-only write on a free id is a 201.
	resp := putDoc(t, srv.URL, id, []byte(doc), true)
	var created domain.View
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	// The producer key rode along in the document and is written back
	// where its writer put it — inline, beside the keys the spec defines.
	if !strings.Contains(created.Document, "owner: finance") {
		t.Errorf("producer key lost:\n%s", created.Document)
	}

	// The same write again is a 412: the If-None-Match "*" precondition
	// failed, since the id is no longer free (design doc 0064 — RFC 9110
	// and the spec both say 412 for a failed precondition; 409 is for an
	// ErrAlreadyExists with no precondition behind it, like move onto an
	// occupied id).
	resp = putDoc(t, srv.URL, id, []byte(doc), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Errorf("create-only over a live entry = %d, want 412", resp.StatusCode)
	}

	// Without the precondition it replaces — and an identical document
	// writes nothing.
	resp = putDoc(t, srv.URL, id, []byte(doc), false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Ochakai-Unchanged") != "true" {
		t.Errorf("identical replace = %d, Ochakai-Unchanged = %q",
			resp.StatusCode, resp.Header.Get("Ochakai-Unchanged"))
	}

	// A document ochakai wrote can be edited and sent back as it came:
	// the keys the server owns are ignored rather than refused, which is
	// what makes get → edit → put a loop a human can run.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/bundle/"+id+".md", nil)
	req.Header.Set("Accept", "text/markdown")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(served), "generated:") || !strings.Contains(string(served), "x-ochakai-created-by:") {
		t.Fatalf("the served document carries no server-owned provenance:\n%s", served)
	}
	edited := strings.Replace(string(served), "title: 売上", "title: 売上(改)", 1)
	resp = putDoc(t, srv.URL, id, []byte(edited), false)
	var back domain.View
	if err := json.NewDecoder(resp.Body).Decode(&back); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || back.Summary.Title != "売上(改)" {
		t.Errorf("round-tripped edit = %d, title %q", resp.StatusCode, back.Summary.Title)
	}
	if back.Observed.CreatedBy.Name != created.Observed.CreatedBy.Name {
		t.Errorf("a document's created_by was read back as provenance: %+v", back.Observed.CreatedBy)
	}
	// The view's document is the stored one: the server-owned keys the
	// text/markdown read carries are not in it, so it needs no stripping
	// before the next edit (design docs 0043 §3.5, 0046 §2.2).
	if strings.Contains(back.Document, "generated:") || strings.Contains(back.Document, "x-ochakai-created-by:") {
		t.Errorf("the view's document carries server-owned keys:\n%s", back.Document)
	}

	// A stale version is refused and writes nothing.
	req, _ = http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+id+".md", strings.NewReader(doc))
	req.Header.Set("Content-Type", "text/markdown")
	req.Header.Set("If-Match", `"`+created.Summary.ContentHash+`"`)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Errorf("stale If-Match = %d, want 412", resp.StatusCode)
	}
}

// TestRESTIntegrationDocumentSurvivesTheRoundTrip pins design doc 0046
// §2.2 at the surface: what a read hands back is what was written.
//
// Storing the bytes is only half of it. The web UI's editor and
// `ochakai get` read the JSON view's document and write it back, so a
// canonical rendering there would reformat every entry those surfaces
// touch — comments gone, key order settled, a status the writer never
// wrote appearing — and the promise would hold only for the callers that
// asked for text/markdown. The property is stated as a round trip
// because that is how it is broken: read, send back, nothing happened.
func TestRESTIntegrationDocumentSurvivesTheRoundTrip(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restbytes") + "/revenue"
	removeEntries(t, srv, id)

	// Everything a rendering would quietly normalize: a comment, the
	// title after a producer key, a lowercase recommended type, and no
	// status at all.
	const written = "---\ntype: metric\n# 定義は財務の合意による\nowner: finance\ntitle: 売上\n---\n\n受注合計。\n"

	resp := putDoc(t, srv.URL, id, []byte(written), true)
	var created domain.View
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	if created.Document != written {
		t.Errorf("the write rewrote the document:\n got %q\nwant %q", created.Document, written)
	}

	var read domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &read)
	if read.Document != written {
		t.Errorf("the read rewrote the document:\n got %q\nwant %q", read.Document, written)
	}
	// The projection applies OKF's default to a silent document (SPEC
	// §5.4) without the document gaining a key (design doc 0046 §3.9),
	// and the writer's casing is the stored casing.
	if read.Summary.Status != domain.StatusStable {
		t.Errorf("summary status = %q, want stable", read.Summary.Status)
	}
	if strings.Contains(read.Document, "status:") {
		t.Errorf("a status was written into a document that named none:\n%s", read.Document)
	}
	if read.Summary.Type != "metric" {
		t.Errorf("type = %q, want the writer's casing", read.Summary.Type)
	}

	// The markdown representation is the same bytes with this instance's
	// observations appended — the export form, not a second document.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/bundle/"+id+".md", nil)
	req.Header.Set("Accept", "text/markdown")
	mdResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(mdResp.Body)
	mdResp.Body.Close()
	for _, want := range []string{"# 定義は財務の合意による", "type: metric", "generated:", "x-ochakai-created-by:"} {
		if !strings.Contains(string(served), want) {
			t.Errorf("the served document is missing %q:\n%s", want, served)
		}
	}

	// And the loop closes: what the read handed over, sent back, is not
	// a change.
	resp = putDoc(t, srv.URL, id, []byte(read.Document), false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Ochakai-Unchanged") != "true" {
		t.Errorf("sending back what was read = %d, Ochakai-Unchanged = %q",
			resp.StatusCode, resp.Header.Get("Ochakai-Unchanged"))
	}
}

// A document written somewhere else says who generated and confirmed it.
// That is a claim, not this instance's observation — so it reaches no
// ledger and no trust tier, and it is not destroyed either: it is kept
// under `received` and reported (design doc 0046 §2.2, issue #292).
func TestRESTIntegrationForeignTrustFamilyIsKeptAsAClaim(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restclaim") + "/revenue"
	removeEntries(t, srv, id)

	// The export form of another instance: a human wrote it there, and a
	// different human confirmed it there.
	const written = "---\ntype: Metric\ntitle: 売上\n" +
		"generated:\n  by: human:sato@example.co.jp\n  at: 2026-07-01T00:00:00Z\n" +
		"verified:\n  - by: human:ceo@example.co.jp\n    at: 2026-07-02T00:00:00Z\n" +
		"x-ochakai-created-by: human:sato@example.co.jp\n---\n\n受注合計。\n"

	resp := putDoc(t, srv.URL, id, []byte(written), true)
	var created domain.View
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	// Nothing was applied in silence: SPEC §11 wants the reinterpretation
	// said out loud, and this is the one that used to be mute.
	if notes := resp.Header.Values("Ochakai-Note"); len(notes) != 1 ||
		!strings.Contains(notes[0], "received") {
		t.Errorf("Ochakai-Note = %q, want one note naming the claim", notes)
	}
	// The claim is in the stored bytes, where a later release can still
	// find it, and out of the keys this instance owns.
	if !strings.Contains(created.Document, "x-ochakai-received:") ||
		!strings.Contains(created.Document, "human:ceo@example.co.jp") {
		t.Errorf("the claim was not kept:\n%s", created.Document)
	}
	if strings.Contains(created.Document, "\nx-ochakai-created-by:") ||
		strings.Contains(created.Document, "\nverified:") {
		t.Errorf("a claim was left where this instance's own keys go:\n%s", created.Document)
	}
	// And nowhere else. The entry is unverified here, by the importer.
	if created.Summary.Trust != domain.TrustUnverified {
		t.Errorf("trust = %q, want unverified: a claim is not a confirmation", created.Summary.Trust)
	}
	if len(created.Observed.Verified) != 0 {
		t.Errorf("a claim reached the ledger: %+v", created.Observed.Verified)
	}
	if created.Observed.CreatedBy.Name == "sato@example.co.jp" {
		t.Errorf("a claim became this instance's created_by: %+v", created.Observed.CreatedBy)
	}

	// Importing the same foreign document again writes nothing: the claim
	// it carries is the claim already recorded, so a recurring sync does
	// not churn revisions.
	resp = putDoc(t, srv.URL, id, []byte(written), false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Ochakai-Unchanged") != "true" {
		t.Errorf("re-importing = %d, Ochakai-Unchanged = %q",
			resp.StatusCode, resp.Header.Get("Ochakai-Unchanged"))
	}

	// The export form carries both — the claim and this instance's own
	// observation — and sending it back is still not a change.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/bundle/"+id+".md", nil)
	req.Header.Set("Accept", "text/markdown")
	mdResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(mdResp.Body)
	mdResp.Body.Close()
	for _, want := range []string{"x-ochakai-received:", "generated:", "x-ochakai-created-by:"} {
		if !strings.Contains(string(served), want) {
			t.Errorf("the export form is missing %q:\n%s", want, served)
		}
	}
	resp = putDoc(t, srv.URL, id, served, false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Ochakai-Unchanged") != "true" {
		t.Errorf("sending back the export form = %d, Ochakai-Unchanged = %q",
			resp.StatusCode, resp.Header.Get("Ochakai-Unchanged"))
	}
	if notes := resp.Header.Values("Ochakai-Note"); len(notes) != 0 {
		t.Errorf("our own export form was reported as a claim: %q", notes)
	}
}

// A past revision carries the trust family this instance recorded then,
// so putting one back is not a foreign document arriving: it stores the
// bytes that revision was made from, keeps no claim and reports none.
// Whoever confirmed that content confirmed it before this write, so the
// tier does not come back with it.
func TestRESTIntegrationAPastRevisionComesBackAsItWas(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restrestore") + "/revenue"
	removeEntries(t, srv, id)

	const first = "---\ntype: Metric\ntitle: 売上\n---\n\n受注合計。\n"
	const second = "---\ntype: Metric\ntitle: 売上\n---\n\n取り違えた定義。\n"
	put := func(doc string, status int) domain.View {
		t.Helper()
		resp := putDoc(t, srv.URL, id, []byte(doc), false)
		defer resp.Body.Close()
		var v domain.View
		if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != status {
			t.Fatalf("PUT = %d, want %d", resp.StatusCode, status)
		}
		if notes := resp.Header.Values("Ochakai-Note"); len(notes) != 0 {
			t.Errorf("this instance's own record was reported as a claim: %q", notes)
		}
		return v
	}
	history := func() []domain.Revision {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/v1/bundle/" + id + ".md?history")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			Revisions []domain.Revision `json:"revisions"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out.Revisions
	}

	put(first, http.StatusCreated)
	resp, err := http.Post(srv.URL+"/api/v1/review/"+id, "application/json", strings.NewReader(`{"ruling":"verified"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	verified := history()[0].Document
	if !strings.Contains(verified, "\nverified:") {
		t.Fatalf("the verify's revision carries no verification:\n%s", verified)
	}
	put(second, http.StatusOK)

	// The dry run says what the write will store, which is where the web
	// UI's editor takes a revision's document from.
	plan := func(want string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+id+".md?dry_run=true", strings.NewReader(verified))
		req.Header.Set("Content-Type", "text/markdown")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v domain.View
		if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
			t.Fatal(err)
		}
		if v.Plan != want || v.Document != first {
			t.Errorf("dry run = %q %q, want %q %q", v.Plan, v.Document, want, first)
		}
	}
	plan("updated")

	back := put(verified, http.StatusOK)
	if back.Document != first {
		t.Errorf("restored document = %q, want the bytes first written %q", back.Document, first)
	}
	if back.Summary.Trust != domain.TrustUnverified {
		t.Errorf("trust = %q, want unverified: putting a revision back rules on nothing", back.Summary.Trust)
	}

	// The same after a delete, where the write is a create over the
	// tombstone rather than an update.
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if revs := history(); revs[0].Change != "delete" {
		t.Errorf("newest change = %q, want the delete still in the history", revs[0].Change)
	}
	plan("created")
	if back := put(verified, http.StatusCreated); back.Document != first {
		t.Errorf("revived document = %q, want %q", back.Document, first)
	}

	// Somebody else's confirmation of the same words is still a claim.
	resp = putDoc(t, srv.URL, id, []byte(strings.Replace(verified, "\nverified:", "\nverified:\n    - by: human:ceo@example.co.jp\n      at: \"2026-07-02T00:00:00Z\"", 1)), false)
	resp.Body.Close()
	if notes := resp.Header.Values("Ochakai-Note"); len(notes) != 1 || !strings.Contains(notes[0], "received") {
		t.Errorf("Ochakai-Note = %q, want the altered trust family reported as a claim", notes)
	}
}

// A bundle carries what it carries (design doc 0046 §3.2): the write
// path refuses no media type, and the delivery rule is what keeps the
// dangerous ones from running. This is the pair #280 could only test one
// half of, because nothing that takes the defended branch could be
// stored yet.
func TestRESTIntegrationAnyFileIsAcceptedAndServedInert(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	typ := testdb.Unique(t, "restany")
	id := typ + "/diagram"
	// Purge at the end, like every other test that holds live files: the
	// shared test database is scanned whole by the export and by the
	// re-embed backlog, and those resolve bytes against their own blob
	// fake. Purge rather than a soft delete, because a file is an object
	// with a life of its own (design doc 0046 §3.3) — deleting the entry
	// leaves the files in its namespace exactly where they are, and the
	// archive carries them. A defer rather than t.Cleanup — cleanups run
	// after this function's defers, by which time the server is closed.
	defer func() {
		for _, q := range []string{"", "?purge=true"} {
			req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md"+q, nil)
			if resp, err := http.DefaultClient.Do(req); err == nil {
				resp.Body.Close()
			}
		}
	}()
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "anything the bundle carried"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	for _, tc := range []struct {
		name, mediaType string
		data            []byte
		inline          bool
	}{
		// The two that carry script, and the two that were simply not on
		// the old list. None of them is refused; the first two are handed
		// over rather than rendered.
		{"er.svg", "text/xml", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`), false},
		{"report.html", "text/html", []byte(`<!DOCTYPE html><script>alert(1)</script>`), false},
		{"seeds.zip", "application/zip", append([]byte("PK\x03\x04"), make([]byte, 16)...), false},
		{"shot.gif", "image/gif", append([]byte("GIF89a"), make([]byte, 16)...), true},
	} {
		attURL := srv.URL + "/api/v1/bundle/" + id + "/" + tc.name
		req, _ := http.NewRequest(http.MethodPut, attURL, bytes.NewReader(tc.data))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("attaching %s = %d, want 201: %s", tc.name, resp.StatusCode, body)
			continue
		}

		resp, err = http.Get(attURL)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(got) != string(tc.data) {
			t.Errorf("%s came back as %d bytes, want %d", tc.name, len(got), len(tc.data))
		}
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, tc.mediaType) {
			t.Errorf("%s is served as %q, want %q", tc.name, ct, tc.mediaType)
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: no nosniff", tc.name)
		}
		want, csp := "attachment;", "sandbox"
		if tc.inline {
			want, csp = "inline;", ""
		}
		if d := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(d, want) {
			t.Errorf("%s: Content-Disposition = %q, want %s…", tc.name, d, want)
		}
		if got := resp.Header.Get("Content-Security-Policy"); got != csp {
			t.Errorf("%s: Content-Security-Policy = %q, want %q", tc.name, got, csp)
		}
	}

	// And the entry carries all four: no cap on how many objects a
	// directory of the bundle may hold.
	var view domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &view)
	if len(view.Files) != 4 {
		t.Errorf("the entry carries %d files, want 4 — nothing caps how many", len(view.Files))
	}
}

// The bundle address serves and takes every object in it (design doc
// 0046 §3.5): a concept at its own path, a file at its own path, and a
// markdown file that is not a concept — which keeps its bytes and its own
// `.md` path, because OKF SPEC §3.2 says such a file is not a concept and
// does not affect conformance (decision 0162).
func TestRESTIntegrationBundleAddressWritesEveryObject(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	typ := testdb.Unique(t, "restbundle")
	id := typ + "/revenue"
	bundle := srv.URL + "/api/v1/bundle/"
	defer func() {
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md", nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()

	put := func(t *testing.T, path string, body []byte) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, bundle+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		// A concept is written as text/markdown: the spec declares the PUT
		// body under that media type and application/octet-stream, and a
		// request that names neither is off-contract even though the
		// handler is lenient and would accept it (design doc 0064 §15).
		// A markdown file that is not a concept is markdown too.
		if strings.HasSuffix(path, ".md") {
			req.Header.Set("Content-Type", "text/markdown")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// A concept, written at the path it lives at — which is now the only
	// place it can be written (design doc 0046 §3.5).
	doc := fmt.Sprintf("---\ntype: %s\ntitle: 売上\n---\n\n![chart](revenue/chart.png)\n", typ)
	resp := put(t, id+".md", []byte(doc))
	var view domain.View
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	etag := resp.Header.Get("ETag")
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || view.Document != doc {
		t.Fatalf("writing a concept at its path = %d, document %q", resp.StatusCode, view.Document)
	}
	if etag == "" {
		t.Error("no ETag on a concept written through the bundle address")
	}
	// The same bytes again write nothing.
	resp = put(t, id+".md", []byte(doc))
	resp.Body.Close()
	if resp.Header.Get("Ochakai-Unchanged") != "true" {
		t.Errorf("an identical write through the bundle address changed something")
	}
	// And it reads back at the same address.
	var read domain.View
	getJSON(t, bundle+id+".md", &read)
	if read.Document != doc {
		t.Errorf("reading the concept back gave %q", read.Document)
	}

	// A file, at a path of its own.
	png := append([]byte("\x89PNG\r\n\x1a\n"), []byte("bundle chart")...)
	resp = put(t, id+"/chart.png", png)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("writing a file = %d, want 201", resp.StatusCode)
	}
	resp, err := http.Get(bundle + id + "/chart.png")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(got) != string(png) {
		t.Errorf("the file came back as %d bytes, want %d", len(got), len(png))
	}
	// It is attributed to the entry that shows it, without anybody
	// having said so (design doc 0046 §3.3).
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &read)
	if len(read.Files) != 1 || read.Files[0].Name != "chart.png" {
		t.Errorf("the entry does not carry the file its body shows: %+v", read.Files)
	}

	// A markdown document with no type is a file, not a bad concept, and
	// it keeps its own `.md` path (OKF SPEC §3.2, decision 0162): stored
	// there, served from there byte for byte, carried in the export there.
	notes := []byte("# 会議メモ\n\ntype なし。\n")
	resp = put(t, typ+"/notes.md", notes)
	var file domain.File
	if err := json.NewDecoder(resp.Body).Decode(&file); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || file.Path != typ+"/notes.md" {
		t.Fatalf("a typeless document at a `.md` = %d %+v, want 201 and a file at that path", resp.StatusCode, file)
	}
	resp, err = http.Get(bundle + typ + "/notes.md")
	if err != nil {
		t.Fatal(err)
	}
	got, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(got) != string(notes) {
		t.Errorf("the typeless markdown file came back as %q", got)
	}
	// It is not a concept: the listing has it under files, and not among
	// the concepts.
	var listing service.BrowseResult
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/index.md", &listing)
	for _, e := range listing.Concepts {
		if e.ID == typ+"/notes" {
			t.Errorf("a typeless markdown file is listed as a concept: %+v", e)
		}
	}
	listed := false
	for _, f := range listing.Files {
		listed = listed || f.Path == typ+"/notes.md"
	}
	if !listed {
		t.Errorf("the markdown file is not listed under files: %+v", listing.Files)
	}
	// And the export carries it at the path it was written at.
	resp, err = getArchive(t, bundle, "")
	if err != nil {
		t.Fatal(err)
	}
	archived := readTarGz(t, resp.Body)
	resp.Body.Close()
	if string(archived[typ+"/notes.md"]) != string(notes) {
		t.Errorf("the export carries %q at %s/notes.md", archived[typ+"/notes.md"], typ)
	}

	// Delete reaches both kinds.
	for _, path := range []string{typ + "/notes.md", id + "/chart.png"} {
		req, _ := http.NewRequest(http.MethodDelete, bundle+path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("deleting %s = %d", path, resp.StatusCode)
		}
	}
}

// The instance stats on the wire (design doc 0051), which also brings
// them under the contract check (design doc 0035 §3.2): the tally counts
// the entry this test just wrote, the search that found nothing is
// counted as a question, and a window past the retention is refused
// rather than quietly shortened.
func TestRESTIntegrationStats(t *testing.T) {
	srv, s := newIntegrationServer(t)

	root := testdb.Unique(t, "stats")
	id := root + "/revenue"
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": root, "id": id, "title": "Revenue", "status": "draft",
	}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	removeEntries(t, srv, id)

	var before domain.Stats
	getJSON(t, srv.URL+"/api/v1/stats?days=1", &before)
	if before.WindowDays != 1 || before.Concepts.Total == 0 {
		t.Fatalf("stats = %+v", before)
	}
	if _, ok := before.Concepts.Status[string(domain.StatusDraft)]; !ok {
		t.Errorf("status tally has no draft: %+v", before.Concepts.Status)
	}

	// A search nothing answers. Recording is off the read path, so the
	// count only moves after a flush (design docs 0029, 0051 §3.2).
	nonsense := "qqzzxx" + root
	var hits struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?q="+nonsense, &hits)
	if len(hits.Hits) != 0 {
		t.Fatalf("the nonsense query matched %d entries", len(hits.Hits))
	}
	if err := s.FlushUsage(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { deleteMisses(t, nonsense) })

	var after domain.Stats
	getJSON(t, srv.URL+"/api/v1/stats?days=1", &after)
	if !after.Misses.Recording {
		t.Error("misses.recording is false on a deployment that records them")
	}
	// `misses` is the one number here that no prefix can narrow — a
	// search that found nothing found it nowhere, so there is no id to
	// scope it by (design doc 0051 §3.7). That makes it instance-wide,
	// and the test database is one instance shared by every package's
	// tests, which run as concurrent processes and delete their own miss
	// rows as they finish (CONTRIBUTING). A before/after delta on a
	// global count is therefore not this test's to assert: it went
	// negative in CI when a sibling package's cleanup landed between the
	// two reads.
	//
	// What is this test's is its own miss, so that is what it checks —
	// that the read path recorded it, and that the count the face
	// reports includes it.
	if n := missCount(t, nonsense); n != 1 {
		t.Errorf("the read path recorded %d misses for its own query, want 1", n)
	}
	if after.Misses.Count < 1 {
		t.Errorf("misses.count = %d after a miss was flushed, want at least 1", after.Misses.Count)
	}

	// The window is bounded by what the raw events can answer for.
	resp, err := http.Get(srv.URL + "/api/v1/stats?days=365")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("stats?days=365 = %d, want 400", resp.StatusCode)
	}
}

// missCount is how many misses this exact query left behind. Scoping to
// the query is what makes it this test's own number: the table is shared
// with every other package's tests against the same database, so a
// count over all of it answers about them too.
func missCount(t *testing.T, query string) int64 {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, testDatabaseURL(t))
	if err != nil {
		t.Fatalf("counting misses: %v", err)
	}
	defer conn.Close(ctx)
	var n int64
	if err := conn.QueryRow(ctx,
		`SELECT count(*) FROM search_miss WHERE query = $1`, query).Scan(&n); err != nil {
		t.Fatalf("counting misses: %v", err)
	}
	return n
}

// deleteMisses removes the rows a test's own query left behind: misses
// are pruned on the raw events' 180-day schedule, not by any test, and
// the test database is shared and long-lived (issue #278).
func deleteMisses(t *testing.T, query string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, testDatabaseURL(t))
	if err != nil {
		t.Errorf("cleaning up misses: %v", err)
		return
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `DELETE FROM search_miss WHERE query = $1`, query); err != nil {
		t.Errorf("cleaning up misses: %v", err)
	}
}

// A listing on the wire pages: the response carries a cursor while there
// is more behind it, passing that cursor back continues the same order,
// and the last page carries none — which is the only signal a caller gets
// that the listing ended (design doc 0050 §§2.1, 2.3). A search refuses
// the parameter with a 400, because a ranking has no page two (§2.2).
func TestRESTIntegrationListingsPage(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	// A run-unique root, as the other REST integration tests do it: the
	// feed below is filtered to this test's own entries, so a shared test
	// database cannot change what the walk should see.
	root := testdb.Unique(t, "page")
	var ids []string
	for i := range 5 {
		id := fmt.Sprintf("%s/e%d", root, i)
		doc := docFrom(t, map[string]any{
			"type": "Insight", "id": id, "title": "draft " + id,
			"status": "draft", "tags": []string{root},
			"stale_after": fmt.Sprintf("2020-01-%02d", i+1),
		})
		resp := putDoc(t, srv.URL, id, doc, true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: status %d", id, resp.StatusCode)
		}
		ids = append(ids, id)
	}
	removeEntries(t, srv, ids...)

	page := func(query string) (hits []string, cursor string) {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/v1/search?" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET ?%s: status %d", query, resp.StatusCode)
		}
		var got struct {
			Hits   []domain.SearchHit `json:"hits"`
			Cursor string             `json:"cursor"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		for _, h := range got.Hits {
			hits = append(hits, h.ID)
		}
		return hits, got.Cursor
	}

	feed := "sort=stale_after&tag=" + root
	whole, cursor := page(feed + "&limit=50")
	if len(whole) != len(ids) {
		t.Fatalf("the feed read whole = %v, want the %d entries this test wrote", whole, len(ids))
	}
	if cursor != "" {
		t.Errorf("a listing that ended carried a cursor: %q", cursor)
	}

	var walked []string
	cursor = ""
	for range len(ids) + 2 {
		q := feed + "&limit=2"
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		var got []string
		got, cursor = page(q)
		walked = append(walked, got...)
		if cursor == "" {
			break
		}
	}
	if !slices.Equal(walked, whole) {
		t.Errorf("walking the feed in pages of 2 saw %v, reading it whole saw %v", walked, whole)
	}

	// A ranking has no next page, and saying so is a client error rather
	// than a cursor quietly ignored.
	resp, err := http.Get(srv.URL + "/api/v1/search?q=" + root + "&cursor=" + url.QueryEscape(cursorOf(t, page, feed)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a cursor on a search: status %d, want 400", resp.StatusCode)
	}
}

// cursorOf reads the first page of a listing for a cursor to reuse.
func cursorOf(t *testing.T, page func(string) ([]string, string), feed string) string {
	t.Helper()
	_, cursor := page(feed + "&limit=1")
	if cursor == "" {
		t.Fatal("the feed ended after one entry; the test set never reached the store")
	}
	return cursor
}

// The `queues` key of GET /api/v1/stats answers "is there anything to
// do" with the sizes of the three feeds a curator empties (design doc
// 0049), and the answer moves as the work is done: a failure report puts
// an entry in, the verification that answers it takes the entry out. The
// prefix scope is what keeps this test's numbers its own — and since the
// counts lost their own endpoint (0049 §3.1) it is `stats` that takes it.
func TestRESTQueuesCountsTheReviewQueues(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	root := testdb.Unique(t, "queuesit")
	draft := root + "/proposals/margin"
	broken := root + "/queries/revenue"
	expired := root + "/insights/seasonality"
	removeEntries(t, srv, draft, broken, expired)

	create := func(id string, entry map[string]any) {
		resp := putDoc(t, srv.URL, id, docFrom(t, entry), true)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("create %s = %d: %s", id, resp.StatusCode, b)
		}
	}
	create(draft, map[string]any{"type": "Insight", "id": draft, "title": "Gross margin", "status": "draft"})
	create(broken, map[string]any{"type": "Metric", "id": broken, "title": "Monthly revenue"})
	create(expired, map[string]any{"type": "Insight", "id": expired, "title": "Seasonality",
		"stale_after": time.Now().UTC().AddDate(0, 0, -1).Format(domain.DateLayout)})

	counts := func() domain.QueueCounts {
		t.Helper()
		var out struct {
			Queues domain.QueueCounts `json:"queues"`
		}
		getJSON(t, srv.URL+"/api/v1/stats?prefix="+root, &out)
		return out.Queues
	}
	if got, want := counts(), (domain.QueueCounts{Drafts: 1, StaleAfter: 1, Concepts: 2}); got != want {
		t.Fatalf("queues = %+v, want %+v", got, want)
	}

	// A failure report against the untouched entry: now something is
	// reported wrong.
	report, _ := json.Marshal(map[string]string{"outcome": "failed", "note": "double counts split shipments"})
	resp, err := http.Post(srv.URL+"/api/v1/usage/"+broken, "application/json", bytes.NewReader(report))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got, want := counts(), (domain.QueueCounts{Drafts: 1, Failed: 1, StaleAfter: 1, Concepts: 3}); got != want {
		t.Fatalf("queues after a failure report = %+v, want %+v", got, want)
	}

	// Verifying is the answer to that report, and the queue must shorten
	// — a queue nobody can empty stops being read (design doc 0025 §6.1).
	resp, err = postRuling(srv.URL, broken, `{"ruling":"verified"}`)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got, want := counts(), (domain.QueueCounts{Drafts: 1, StaleAfter: 1, Concepts: 2}); got != want {
		t.Errorf("queues after the re-verification = %+v, want %+v", got, want)
	}

	// Out of scope is out of the count: another prefix sees none of this.
	var elsewhere struct {
		Queues domain.QueueCounts `json:"queues"`
	}
	getJSON(t, srv.URL+"/api/v1/stats?prefix="+root+"x", &elsewhere)
	if elsewhere.Queues != (domain.QueueCounts{}) {
		t.Errorf("a neighbouring prefix counted %+v, want all zero", elsewhere.Queues)
	}
}

// getArchive asks a bundle path for its OKF archive: the representation
// an Accept header selects (design doc 0046 §3.5), which is why this is
// not a plain http.Get.
func getArchive(t *testing.T, url, query string) (*http.Response, error) {
	t.Helper()
	if query != "" {
		url += "?" + query
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "application/gzip")
	return http.DefaultClient.Do(req)
}

// readTarGz reads a gzipped tar into a path → bytes map.
func readTarGz(t *testing.T, r io.Reader) map[string][]byte {
	t.Helper()
	gz, err := gzip.NewReader(r)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		out[hdr.Name] = data
	}
}

// What enters the bundle leaves it (design doc 0046 §3.2), including a
// file that belongs to no entry: a producer's seed data in a shared
// directory, or a file whose concept has since been deleted. The archive
// is the copy this endpoint exists to hand back, and it used to be built
// from the files *attributed* to a live entry — so those came back
// missing, silently, from the one place a knowledge base is a backup.
func TestRESTIntegrationTheArchiveCarriesAFileNothingOwns(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	root := testdb.Unique(t, "restloose")
	loose := root + "/seed-data.csv"
	// A defer rather than t.Cleanup: cleanups run after this function's
	// defers, by which time the server is closed.
	defer func() {
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+loose, nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()

	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+loose,
		bytes.NewReader([]byte("region,orders\napac,12\n")))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("writing a file nothing owns = %d, want 201", resp.StatusCode)
	}

	resp, err = getArchive(t, srv.URL+"/api/v1/bundle/", "")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive status = %d", resp.StatusCode)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Name == loose {
			found = true
		}
	}
	if !found {
		t.Errorf("the archive does not carry %s: a file that entered the bundle did not leave it", loose)
	}
}

// ?purge=true names something only a concept has — a tombstone still
// holding an id. A file has none, and its one delete is already the
// irreversible one, so the parameter is nothing to refuse over. What it
// must not do is answer 404 for a file that is right there: a caller
// scripting "remove this permanently" would read that as done.
func TestRESTIntegrationPurgeOnAFileRemovesIt(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	path := testdb.Unique(t, "restpurge") + "/seed.csv"
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+path,
		bytes.NewReader([]byte("a,b\n1,2\n")))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("writing the file = %d, want 201", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+path+"?purge=true", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE ?purge=true on a file = %d, want 204", resp.StatusCode)
	}
	got, err := http.Get(srv.URL + "/api/v1/bundle/" + path)
	if err != nil {
		t.Fatal(err)
	}
	got.Body.Close()
	if got.StatusCode != http.StatusNotFound {
		t.Errorf("the file is still there after the purge: %d", got.StatusCode)
	}
}

// A directory's index.md lists the files in it, in both of its
// representations and in the archive (design doc 0046 §3.7). A file is
// an object in the bundle, not a property of an entry (§3.3), so a
// listing that showed only concepts described a directory that was not
// there — and the archive's index.md and the generated one have to say
// the same thing, or a bundle's navigation depends on which asked.
func TestRESTIntegrationIndexListsTheFilesInADirectory(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	typ := testdb.Unique(t, "restfiles")
	id := typ + "/revenue"
	loose := typ + "/seed-data.csv"
	removeEntries(t, srv, id)
	defer func() {
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+loose, nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()

	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Revenue"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+loose,
		bytes.NewReader([]byte("region,orders\napac,12\n")))
	if err != nil {
		t.Fatal(err)
	}
	if resp, err = http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("writing the file = %d, want 201", resp.StatusCode)
	}

	// JSON: the third kind, beside dirs and entries.
	var listing service.BrowseResult
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/index.md", &listing)
	if len(listing.Files) != 1 || listing.Files[0].Name != "seed-data.csv" ||
		listing.Files[0].Path != loose || listing.Files[0].MediaType == "" {
		t.Errorf("files in the listing = %+v", listing.Files)
	}
	if len(listing.Concepts) != 1 {
		t.Errorf("concepts in the listing = %+v", listing.Concepts)
	}

	// Markdown: the same listing, in the shape the format has a place for.
	generated := getMarkdown(t, srv.URL+"/api/v1/bundle/"+typ+"/index.md")
	if !strings.Contains(generated, "## Files") || !strings.Contains(generated, "[seed-data.csv](seed-data.csv)") {
		t.Errorf("the generated index.md does not list the file:\n%s", generated)
	}

	// And the archive's copy of that same file says the same thing.
	resp, err = getArchive(t, srv.URL+"/api/v1/bundle/", "")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("archive status = %d: %s", resp.StatusCode, b)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var archived string
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Name == typ+"/index.md" {
			b, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			archived = string(b)
		}
	}
	if archived != generated {
		t.Errorf("the archive's index.md and the generated one differ:\n--- archive ---\n%s\n--- generated ---\n%s",
			archived, generated)
	}
}

// The archive carries the other file OKF reserves (design doc 0046
// §3.8). An export that held the bundle but not what happened to it left
// the ledger readable only from the instance that holds it, and a purge
// is the only thing that ever removes a row from it (0031) — so the
// history was portable in the record and not in the artifact.
//
// The copy in the archive is the copy at the address: one renderer, one
// bound, so a reader extracting the bundle and a reader calling the
// endpoint are not reading two different histories.
func TestRESTIntegrationTheArchiveCarriesTheHistory(t *testing.T) {
	lockLiveAttachments(t) // it archives the root, so it scans every live file
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restlog")
	id := typ + "/revenue"
	removeEntries(t, srv, id)
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Revenue"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	archived := map[string]string{}
	resp, err := getArchive(t, srv.URL+"/api/v1/bundle/", "")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	// An error answer is JSON, not an archive: naming the status and the
	// body beats failing on "gzip: invalid header" (#546).
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("archive status = %d: %s", resp.StatusCode, b)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		archived[hdr.Name] = string(b)
	}

	// One beside every index.md, the root's included.
	for path := range archived {
		if !strings.HasSuffix(path, "index.md") {
			continue
		}
		if _, ok := archived[strings.TrimSuffix(path, "index.md")+"log.md"]; !ok {
			t.Errorf("%s has no log.md beside it", path)
		}
	}
	// The link is relative to the directory the file sits in, as
	// index.md's are: an extracted bundle is a directory tree, and a
	// root-absolute path in it resolves to the filesystem root.
	if got := archived[typ+"/log.md"]; !strings.Contains(got, "**Create**") ||
		!strings.Contains(got, "[Revenue](revenue.md)") {
		t.Errorf("the directory's history does not record the write:\n%s", got)
	}
	// Only the title: the root's history is a bounded window over a
	// database every other test writes into, so asserting that this
	// entry's own line is in it is asserting that nobody else was busy
	// (internal/testdb). Where the links point is pinned at every depth
	// by TestLogDocumentLinksAreRelativeToTheDirectoryItSitsIn.
	if root := archived["log.md"]; !strings.Contains(root, "# Update Log") {
		t.Errorf("the root history is not titled as one:\n%s", root)
	}

	// And it is the same document the address serves.
	if served := getMarkdown(t, srv.URL+"/api/v1/bundle/"+typ+"/log.md"); served != archived[typ+"/log.md"] {
		t.Errorf("the archived history and the served one differ:\n--- archive ---\n%s\n--- served ---\n%s",
			archived[typ+"/log.md"], served)
	}
}

// The two representations of a log.md say the same thing, at every path
// (design doc 0046 §3.8), and the history of one object is at that
// object's own address (§3.5).
//
// They used to be two different things. The JSON was the ledger of the
// concept named by the directory, so `Accept: application/json` on the
// root or on any directory that is not also a concept answered 404
// while the markdown beside it listed the subtree — and a concept's own
// history lived at <id>/log.md, inside a directory named after it that
// need not exist.
func TestRESTIntegrationHistoryIsAtTheObjectAndTheDirectory(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	typ := testdb.Unique(t, "resthist")
	id := typ + "/revenue"
	file := id + "/chart.png"
	removeEntries(t, srv, id)
	defer func() {
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+file, nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Revenue"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+file,
		bytes.NewReader(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)))
	if err != nil {
		t.Fatal(err)
	}
	if resp, err = http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	type changeRow struct {
		Path   string `json:"path"`
		Change string `json:"change"`
	}
	var log struct {
		Changes []changeRow `json:"changes"`
	}

	// A directory that is not a concept: JSON, where it used to 404.
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/log.md", &log)
	seen := map[string]string{}
	for _, c := range log.Changes {
		seen[c.Path] = c.Change
	}
	if seen[id+".md"] != "create" || seen[file] != "create" {
		t.Errorf("the directory's history = %+v, want the concept and its file", log.Changes)
	}

	// And the markdown beside it lists the same set. The agreement is
	// checked here and not at the root: nothing else writes under this
	// prefix, so the two reads see one feed. The root's window is shared
	// with every parallel test, and an entry another test pushed past its
	// edge between the JSON read and the markdown read failed the
	// comparison there (#546).
	dirDoc := getMarkdown(t, srv.URL+"/api/v1/bundle/"+typ+"/log.md")
	for _, c := range log.Changes {
		if rel := strings.TrimPrefix(c.Path, typ+"/"); !strings.Contains(dirDoc, "("+rel+")") {
			t.Errorf("the JSON names %s and the document does not:\n%s", c.Path, dirDoc)
			break
		}
	}

	// The root, likewise, in both representations — existence only, for
	// the same reason the archive test reads only the root history's
	// title.
	log.Changes = nil
	getJSON(t, srv.URL+"/api/v1/bundle/log.md", &log)
	if len(log.Changes) == 0 {
		t.Error("the root history has no JSON representation")
	}
	if rootDoc := getMarkdown(t, srv.URL+"/api/v1/bundle/log.md"); !strings.Contains(rootDoc, "# Update Log") {
		t.Errorf("the root history is not titled as one:\n%s", rootDoc)
	}

	// ?history on the concept: its own revisions, carrying the document.
	var revs struct {
		Revisions []domain.Revision `json:"revisions"`
	}
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md?history", &revs)
	if len(revs.Revisions) != 1 || revs.Revisions[0].Change != "create" ||
		!strings.Contains(revs.Revisions[0].Document, "title: Revenue") {
		t.Errorf("the concept's own history = %+v", revs.Revisions)
	}

	// ?history on the file: it has one too, and no document to carry.
	log.Changes = nil
	getJSON(t, srv.URL+"/api/v1/bundle/"+file+"?history", &log)
	if len(log.Changes) != 1 || log.Changes[0].Path != file || log.Changes[0].Change != "create" {
		t.Errorf("the file's own history = %+v", log.Changes)
	}

	// One representation, whatever the Accept says: SPEC §9's markdown
	// history is log.md, and ?history used to render a second one from
	// the same rows (design doc 0102). Asked with no Accept at all, and
	// asked for markdown by name — 0064 §22's rule is that naming a
	// representation this address does not carry lands on the default.
	for _, accept := range []string{"", "text/markdown"} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/bundle/"+id+".md?history", nil)
		if err != nil {
			t.Fatal(err)
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("?history with Accept %q = %q, want JSON: %s", accept, ct, body)
		}
	}

	// Nothing ever happened here.
	resp, err = http.Get(srv.URL + "/api/v1/bundle/" + typ + "/nothing.md?history")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("history of an object that never existed = %d, want 404", resp.StatusCode)
	}
}

// A bundle holding files cannot be archived by a deployment with no blob
// store, and the archive says which of the two it is.
//
// The store decided this deliberately — an archive that silently omitted
// the files would be a backup missing half of what it claims to hold
// (ExportSnapshot.FileMeta) — but the sentinel it raised reached the wire
// as `{"code":"internal","error":"internal error"}`. Design doc 0013's
// answer for a missing bucket is 501, and every path that goes through
// the service gives it; this one reads the store directly, because
// whether it needs a bucket is a property of what the snapshot contains
// rather than of the request.
//
// An operator meets this by removing OCHAKAI_GCS_BUCKET from a database
// that has file rows, and meets it at the endpoint that exists to be
// their backup. Issue #546 found it as a CI flake: a test archiving the
// root while another package held a live file, failing on `gzip: invalid
// header` — an error envelope where the gzip magic should be.
func TestRESTIntegrationArchivingFilesWithoutABucketIs501(t *testing.T) {
	lockLiveAttachments(t)
	// The file is written through a server that has somewhere to put the
	// bytes, which is how the row comes to exist at all.
	writer, ws := newIntegrationServer(t)
	ws.UseBlobStore(memBlobStore{})
	typ := testdb.Unique(t, "restnobucket")
	id := typ + "/owner"
	removeEntries(t, writer, id)
	resp := putDoc(t, writer.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Owner"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	file := id + "/chart.png"
	req, err := http.NewRequest(http.MethodPut, writer.URL+"/api/v1/bundle/"+file,
		bytes.NewReader(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)))
	if err != nil {
		t.Fatal(err)
	}
	if resp, err = http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	t.Cleanup(func() {
		rq, _ := http.NewRequest(http.MethodDelete, writer.URL+"/api/v1/bundle/"+file, nil)
		if rr, err := http.DefaultClient.Do(rq); err == nil {
			rr.Body.Close()
		}
	})

	// And read back by one that has nowhere to get them from.
	blobless, _ := newIntegrationServer(t)
	arch, err := getArchive(t, blobless.URL+"/api/v1/bundle/", "")
	if err != nil {
		t.Fatal(err)
	}
	defer arch.Body.Close()
	if arch.StatusCode != http.StatusNotImplemented {
		body, _ := io.ReadAll(arch.Body)
		t.Fatalf("archive over a file with no bucket = %d, want 501: %s", arch.StatusCode, body)
	}
	var refused struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(arch.Body).Decode(&refused); err != nil {
		t.Fatal(err)
	}
	if refused.Code != domain.CodeUnsupported {
		t.Errorf("code = %q, want %q", refused.Code, domain.CodeUnsupported)
	}
	// And it names the bucket, rather than the "internal error" the
	// generic 500 branch hands back on purpose.
	if !strings.Contains(refused.Error, "OCHAKAI_GCS_BUCKET") {
		t.Errorf("the refusal does not name the setting that fixes it: %q", refused.Error)
	}

	// ?files=false asks for the concepts alone, which needs no bucket.
	plain, err := getArchive(t, blobless.URL+"/api/v1/bundle/", "files=false")
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Body.Close()
	if plain.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(plain.Body)
		t.Errorf("archive without files = %d, want 200: %s", plain.StatusCode, body)
	}
}

// A `.md` holds a concept, or a markdown file that is not one — no
// frontmatter, or no `type` in it (OKF SPEC §3.2, decision 0162). Every
// verb is read here, because the rule is one sentence and it reaches all
// of them: a typeless document is stored as a file at that address,
// served from it byte for byte, listed in its history, deleted through
// it — and neither kind of object ever replaces the other in silence:
// a typeless body where a concept is, and a concept where such a file
// is, are both a 409.
//
// What stays refused is a frontmatter that does not parse, the one shape
// SPEC §11.1 makes non-conformant, and a 404 on a server with no file
// store stays a 404 rather than the 501 about files.
func TestRESTIntegrationMarkdownAddressesHoldConceptsOrFiles(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	typ := testdb.Unique(t, "restmdaddr")
	at := srv.URL + "/api/v1/bundle/" + typ + "/notes.md"
	// answer is what the checks read of a response, whose body is already
	// read and closed.
	type answer struct {
		StatusCode int
		Header     http.Header
	}
	do := func(t *testing.T, method, url string, body []byte, hdr map[string]string) (answer, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, url, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "text/markdown")
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return answer{resp.StatusCode, resp.Header}, got
	}

	// A document with no type, at a `.md`: a file, at that address.
	readme := []byte("# just a note\n\nno frontmatter, so no type, so not a concept\n")
	if resp, body := do(t, http.MethodPut, at, readme, nil); resp.StatusCode != http.StatusCreated {
		t.Fatalf("PUT a typeless document at a `.md` = %d %s, want 201", resp.StatusCode, body)
	}
	// The dry run of the same bytes plans the same file write.
	if resp, _ := do(t, http.MethodPut, at+"?dry_run=true", readme, nil); resp.StatusCode != http.StatusOK ||
		resp.Header.Get("Ochakai-Plan") != domain.PlanUnchanged {
		t.Errorf("dry run of the same bytes = %d %q, want 200 unchanged", resp.StatusCode, resp.Header.Get("Ochakai-Plan"))
	}
	// A precondition is a concept's, and these bytes are not one.
	if resp, body := do(t, http.MethodPut, at, readme, map[string]string{"If-Match": `"x"`}); resp.StatusCode != http.StatusBadRequest ||
		!bytes.Contains(body, []byte("type")) {
		t.Errorf("PUT a typeless document with If-Match = %d %s, want a 400 naming the missing type", resp.StatusCode, body)
	}
	// Served back byte for byte; its JSON read is a file's metadata.
	if resp, body := do(t, http.MethodGet, at, nil, nil); resp.StatusCode != http.StatusOK || string(body) != string(readme) {
		t.Errorf("GET the markdown file = %d %q", resp.StatusCode, body)
	}
	var meta domain.File
	getJSON(t, at, &meta)
	if meta.Path != typ+"/notes.md" || meta.Size != int64(len(readme)) {
		t.Errorf("the JSON read of a markdown file = %+v", meta)
	}
	// Its history is a file's.
	var hist struct {
		Changes []struct {
			Path   string `json:"path"`
			Change string `json:"change"`
		} `json:"changes"`
	}
	getJSON(t, at+"?history", &hist)
	if len(hist.Changes) != 1 || hist.Changes[0].Change != "create" {
		t.Errorf("the history of a markdown file = %+v", hist.Changes)
	}

	// A concept does not replace it — not by a write, and not by a plan.
	concept := []byte("---\ntype: Metric\n---\n\nbody\n")
	if resp, _ := do(t, http.MethodPut, at, concept, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("PUT a concept where a markdown file is = %d, want 409", resp.StatusCode)
	}
	if resp, _ := do(t, http.MethodPut, at+"?dry_run=true", concept, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("dry run of a concept where a markdown file is = %d, want 409", resp.StatusCode)
	}

	// Deleted through its address, with no precondition and no ruling.
	if resp, _ := do(t, http.MethodDelete, at, nil, map[string]string{"If-Match": `"x"`}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("DELETE a markdown file with If-Match = %d, want 400", resp.StatusCode)
	}
	if resp, body := do(t, http.MethodDelete, at, nil, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE the markdown file = %d %s, want 204", resp.StatusCode, body)
	}
	if resp, _ := do(t, http.MethodGet, at, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET after the delete = %d, want 404", resp.StatusCode)
	}

	// The other way round: a concept at the address, and a typeless body
	// does not turn it into a file.
	id := typ + "/revenue"
	removeEntries(t, srv, id)
	conceptAt := srv.URL + "/api/v1/bundle/" + id + ".md"
	if resp, body := do(t, http.MethodPut, conceptAt, concept, nil); resp.StatusCode != http.StatusCreated {
		t.Fatalf("PUT a concept = %d %s", resp.StatusCode, body)
	}
	for _, url := range []string{conceptAt, conceptAt + "?dry_run=true"} {
		if resp, body := do(t, http.MethodPut, url, readme, nil); resp.StatusCode != http.StatusConflict {
			t.Errorf("PUT %s a typeless document where a concept is = %d %s, want 409", url, resp.StatusCode, body)
		}
	}
	// Not even once the concept is deleted: its tombstone still holds the
	// address until a purge.
	if resp, _ := do(t, http.MethodDelete, conceptAt, nil, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE the concept = %d", resp.StatusCode)
	}
	if resp, _ := do(t, http.MethodPut, conceptAt, readme, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("PUT a typeless document over a tombstone = %d, want 409", resp.StatusCode)
	}

	// Frontmatter that does not parse is neither: refused.
	broken := srv.URL + "/api/v1/bundle/" + typ + "/broken.md"
	if resp, body := do(t, http.MethodPut, broken, []byte("---\ntype: [unclosed\n---\n"), nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT unparseable frontmatter = %d %s, want 400", resp.StatusCode, body)
	}

	// Nothing at a `.md`, by every read, is a 404 — and on an instance
	// with nowhere to put file bytes still a 404, never the 501 that says
	// this deployment holds no files.
	missing := srv.URL + "/api/v1/bundle/" + typ + "/missing.md"
	for _, url := range []string{missing, missing + "?history"} {
		if resp, _ := do(t, http.MethodGet, url, nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", url, resp.StatusCode)
		}
	}
	if resp, _ := do(t, http.MethodDelete, missing, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE a `.md` with nothing at it = %d, want 404", resp.StatusCode)
	}
	blobless, _ := newIntegrationServer(t)
	if resp, _ := do(t, http.MethodGet, blobless.URL+"/api/v1/bundle/"+typ+"/missing.md", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET a missing concept on an instance without a bucket = %d, want 404", resp.StatusCode)
	}
}

// A level is a listing, so the JSON form takes a cursor (design doc
// 0101). The refusals are what this reads: the walk itself is the store's
// test, because issuing a cursor takes a directory wider than the page
// and 1001 writes through the API would buy the same assertion at a
// hundred times the cost.
func TestRESTIntegrationLevelListingTakesACursor(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restcursor")
	id := typ + "/revenue"
	removeEntries(t, srv, id)
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Revenue"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	// A level that fits in a page hands out no cursor: the absence is
	// how a caller learns it is done (design doc 0068 §2.1).
	var listing service.BrowseResult
	getJSON(t, srv.URL+"/api/v1/bundle/"+typ+"/index.md", &listing)
	if listing.Cursor != "" || listing.Truncated {
		t.Errorf("a level of one concept came back with cursor %q truncated=%v",
			listing.Cursor, listing.Truncated)
	}

	at := srv.URL + "/api/v1/bundle/" + typ + "/index.md"
	for _, tc := range []struct{ name, url, accept string }{
		// Malformed, and from another listing entirely.
		{"a cursor that decodes to nothing", at + "?cursor=not-a-cursor", "application/json"},
		// The document form does not page, so a cursor it accepted would
		// be a page silently answered with the first one.
		{"a cursor on the document form", at + "?cursor=x", ""},
		// Every other mode of this address refuses it by name, the way
		// design doc 0064 §2 closed the rest of the matrix.
		{"a cursor on a concept", srv.URL + "/api/v1/bundle/" + id + ".md?cursor=x", "application/json"},
		{"a cursor on log.md", srv.URL + "/api/v1/bundle/" + typ + "/log.md?cursor=x", "application/json"},
		{"a cursor with ?history", srv.URL + "/api/v1/bundle/" + id + ".md?history&cursor=x", "application/json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, tc.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("%s = %d, want 400: %s", tc.url, resp.StatusCode, body)
			}
			if !bytes.Contains(body, []byte("cursor")) {
				t.Errorf("the refusal does not name the parameter: %s", body)
			}
		})
	}
}

// The two names OKF reserves are generated from the bundle rather than
// stored in it (design doc 0046 §§3.7-3.8), and every face that reads a
// path as something other than "the object at it" says so the same way.
//
// The archive face did not: it normalized "metrics/index.md" as a
// directory nobody lives under and handed back an empty bundle with a 200
// on it, which reads as "there is nothing under metrics" rather than as
// "that is not a directory".
func TestRESTIntegrationReservedNamesAreNotObjects(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restreserved")
	id := typ + "/revenue"
	removeEntries(t, srv, id)
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Revenue"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	for _, name := range []string{"index.md", "log.md"} {
		at := srv.URL + "/api/v1/bundle/" + typ + "/" + name
		// Read as an archive: not a subtree.
		req, err := http.NewRequest(http.MethodGet, at, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", "application/gzip")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Errorf("archive at %s = %d, want 409 (it is generated, not a directory)", name, resp.StatusCode)
		}
		// Read as an object's history: it has none of its own.
		resp, err = http.Get(at + "?history")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Errorf("?history at %s = %d, want 409 (it is generated, not stored)", name, resp.StatusCode)
		}
		// And the file itself still reads, which is the whole point of
		// generating it.
		resp, err = http.Get(at)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", name, resp.StatusCode)
		}
	}
}

// A concept and a file are objects at their own address, not a
// directory — dots are legal inside a segment, so their address
// normalizes as a legal prefix nothing lives under. The archive face
// used to hand back an empty, valid tar.gz with a 200 on it (issue
// #364), which reads as "nothing lives under this path" rather than as
// "this is not a directory" — the same defect
// TestRESTIntegrationReservedNamesAreNotObjects covers for the two
// generated names, still open for every other object.
func TestRESTIntegrationAnObjectIsNotAnArchivableDirectory(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	typ := testdb.Unique(t, "restobjarchive")
	id := typ + "/revenue"
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Revenue"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	loose := typ + "/seed.csv"
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+loose,
		bytes.NewReader([]byte("a,b\n1,2\n")))
	if err != nil {
		t.Fatal(err)
	}
	putResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusCreated {
		t.Fatalf("writing the file = %d, want 201", putResp.StatusCode)
	}

	for _, path := range []string{id + ".md", loose} {
		resp, err := getArchive(t, srv.URL+"/api/v1/bundle/"+path, "")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Errorf("archive at %s = %d, want 409 (it is an object, not a directory)", path, resp.StatusCode)
		}
	}

	// The directory both objects sit in is a real subtree, and archiving
	// it still works, carrying both.
	resp, err = getArchive(t, srv.URL+"/api/v1/bundle/"+typ, "")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive status = %d", resp.StatusCode)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		found[hdr.Name] = true
	}
	if !found[id+".md"] || !found[loose] {
		t.Errorf("archive of the real directory = %v, want both %s and %s", found, id+".md", loose)
	}
}

// storedDocument reads a concept's stored bytes back, so a test can say
// what a dry run did not write.
func storedDocument(t *testing.T, base, id string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+"/api/v1/bundle/"+id+".md", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var v domain.View
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v.Document
}

// dryRunDoc is putDoc asking what the write would do (design doc 0061).
func dryRunDoc(t *testing.T, base, id string, doc []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut,
		base+"/api/v1/bundle/"+id+".md?dry_run=true", bytes.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "text/markdown")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// A dry run answers what the write would answer, and stores nothing
// (design doc 0061). The note is the case that made this necessary:
// whether a document's trust family stays a claim is decided against the
// stored concept, so a caller reading the bundle alone cannot know — and
// `import --dry-run --strict` reported a clean bundle that the import
// then noted, which is the false green this closes.
func TestRESTIntegrationDryRunAnswersWithoutWriting(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restdry") + "/revenue"
	removeEntries(t, srv, id)

	// A foreign export form: it says who generated and confirmed it
	// somewhere else, which is a claim here.
	const written = "---\ntype: Metric\ntitle: 売上\n" +
		"generated:\n  by: human:sato@example.co.jp\n  at: 2026-07-01T00:00:00Z\n" +
		"verified:\n  - by: human:ceo@example.co.jp\n    at: 2026-07-02T00:00:00Z\n" +
		"x-ochakai-created-by: human:sato@example.co.jp\n---\n\n受注合計。\n"

	// The plan for a free id is "created", the note is already there, and
	// the concept is not.
	resp := dryRunDoc(t, srv.URL, id, []byte(written))
	var planned domain.View
	if err := json.NewDecoder(resp.Body).Decode(&planned); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dry run = %d, want 200: nothing was created", resp.StatusCode)
	}
	if got := resp.Header.Get("Ochakai-Plan"); got != "created" {
		t.Errorf("Ochakai-Plan = %q, want created", got)
	}
	if got := resp.Header.Get("ETag"); got != "" {
		t.Errorf("ETag = %q on a dry run: nothing was written, so there is no version", got)
	}
	if notes := resp.Header.Values("Ochakai-Note"); len(notes) != 1 ||
		!strings.Contains(notes[0], "received") {
		t.Errorf("Ochakai-Note = %q, want the claim note the write would report", notes)
	}
	if !strings.Contains(planned.Document, "x-ochakai-received:") {
		t.Errorf("the planned document does not carry the claim:\n%s", planned.Document)
	}
	getResp, err := http.Get(srv.URL + "/api/v1/bundle/" + id + ".md")
	if err != nil {
		t.Fatal(err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusNotFound {
		t.Fatalf("the dry run wrote the concept: GET = %d, want 404", getResp.StatusCode)
	}

	// Now write it for real, and the write says exactly what the plan did.
	resp = putDoc(t, srv.URL, id, []byte(written), false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	if notes := resp.Header.Values("Ochakai-Note"); len(notes) != 1 {
		t.Errorf("the write reported %q; the dry run promised one note", notes)
	}

	// The same bundle again: the plan is "unchanged", and the note is
	// still there, because the claim is still not this instance's
	// observation.
	resp = dryRunDoc(t, srv.URL, id, []byte(written))
	resp.Body.Close()
	if got := resp.Header.Get("Ochakai-Plan"); got != "unchanged" {
		t.Errorf("Ochakai-Plan = %q, want unchanged: the payload says what is stored", got)
	}
	if got := resp.Header.Get("Ochakai-Unchanged"); got != "" {
		t.Errorf("Ochakai-Unchanged = %q on a dry run: Ochakai-Plan is the one answer", got)
	}
	if notes := resp.Header.Values("Ochakai-Note"); len(notes) != 1 {
		t.Errorf("Ochakai-Note = %q, want the claim note again", notes)
	}

	// An edit plans as an update, and still writes nothing.
	edited := strings.Replace(written, "受注合計。", "受注の合計。", 1)
	resp = dryRunDoc(t, srv.URL, id, []byte(edited))
	resp.Body.Close()
	if got := resp.Header.Get("Ochakai-Plan"); got != "updated" {
		t.Errorf("Ochakai-Plan = %q, want updated", got)
	}
	stored := storedDocument(t, srv.URL, id)
	if strings.Contains(stored, "受注の合計。") {
		t.Errorf("the dry run wrote the edit:\n%s", stored)
	}

	// This instance's own export form, handed back, is not a claim — and
	// the dry run says so without writing, which is what makes
	// `--dry-run --strict` usable on an export → review → import loop.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/bundle/"+id+".md", nil)
	req.Header.Set("Accept", "text/markdown")
	mdResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(mdResp.Body)
	mdResp.Body.Close()
	resp = dryRunDoc(t, srv.URL, id, served)
	resp.Body.Close()
	if got := resp.Header.Get("Ochakai-Plan"); got != "unchanged" {
		t.Errorf("the export form plans as %q, want unchanged", got)
	}

	// A delete is not something with a plan beside it, and the parameter
	// must not be ignored there: a caller who believed they were asking
	// would lose the object.
	req, _ = http.NewRequest(http.MethodDelete,
		srv.URL+"/api/v1/bundle/"+id+".md?dry_run=true", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("DELETE ?dry_run=true = %d, want 400", resp.StatusCode)
	}
	if storedDocument(t, srv.URL, id) == "" {
		t.Error("the refused dry-run delete removed the concept anyway")
	}
}

// A concept the write path refuses is refused by the plan too, which is
// the other half of what `--strict` fails on and the other half the dry
// run could not see.
func TestRESTIntegrationDryRunRefusesWhatTheWriteRefuses(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restdrybad") + "/broken"
	removeEntries(t, srv, id)

	// A type holding a NUL is the one type the write path cannot hold.
	// (An Attested Computation without a runtime stood here until it
	// became a note, decision 0162, and a type spanning lines until
	// decision 0167.)
	const bad = "---\ntype: \"Attested\\0Computation\"\ntitle: Broken\n---\n\nbody\n"
	dry := dryRunDoc(t, srv.URL, id, []byte(bad))
	dry.Body.Close()
	real := putDoc(t, srv.URL, id, []byte(bad), false)
	real.Body.Close()
	if dry.StatusCode != real.StatusCode {
		t.Errorf("dry run = %d, write = %d: the plan must meet the same refusal",
			dry.StatusCode, real.StatusCode)
	}
	if dry.StatusCode != http.StatusBadRequest {
		t.Errorf("dry run = %d, want 400", dry.StatusCode)
	}
}

// An Attested Computation without a runtime is kept, with a note saying it
// is not attestable: SPEC §10.2 asks a consumer to show nothing about it
// as attested, and §11 refuses no document for its shape (decision 0162).
// The plan and the write agree, and the document reads back as written.
func TestRESTIntegrationComputationWithoutRuntimeIsKept(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restnoruntime") + "/quarterly"
	removeEntries(t, srv, id)
	const doc = "---\ntype: Attested Computation\ntitle: Quarterly\n---\n\n# Computation\n\n```sql\nSELECT 1\n```\n"

	dry := dryRunDoc(t, srv.URL, id, []byte(doc))
	dry.Body.Close()
	if dry.StatusCode != http.StatusOK || dry.Header.Get("Ochakai-Plan") != domain.PlanCreated {
		t.Errorf("dry run = %d %q, want 200 created", dry.StatusCode, dry.Header.Get("Ochakai-Plan"))
	}
	resp := putDoc(t, srv.URL, id, []byte(doc), false)
	var view domain.View
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("PUT an Attested Computation without a runtime = %d, want 201", resp.StatusCode)
	}
	if notes := strings.Join(resp.Header.Values("Ochakai-Note"), "\n"); !strings.Contains(notes, "not attestable") {
		t.Errorf("the write says nothing about the missing runtime: Ochakai-Note = %q", notes)
	}
	if view.Document != doc {
		t.Errorf("the document came back as %q", view.Document)
	}
}

// TestRESTIntegrationDeleteIfMatch pins design doc 0064: DELETE now takes
// the same If-Match precondition PUT already did (design doc 0030), so a
// delete racing an edit it never saw fails with a conflict instead of
// silently deleting a version the caller did not read.
func TestRESTIntegrationDeleteIfMatch(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restdelifm")
	id := typ + "/entry"
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "Original"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	at := srv.URL + "/api/v1/bundle/" + id + ".md"

	// A stale If-Match is a 412, and the concept survives it.
	req, _ := http.NewRequest(http.MethodDelete, at, nil)
	req.Header.Set("If-Match", `"deadbeef"`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("delete with stale If-Match = %d, want 412", resp.StatusCode)
	}
	getResp, err := http.Get(at)
	if err != nil {
		t.Fatal(err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Errorf("concept after a refused delete = %d, want still there (200)", getResp.StatusCode)
	}
	etag := getResp.Header.Get("ETag")

	// The current ETag lands the delete.
	req, _ = http.NewRequest(http.MethodDelete, at, nil)
	req.Header.Set("If-Match", etag)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete with the current If-Match = %d, want 204", resp.StatusCode)
	}
	getResp, err = http.Get(at)
	if err != nil {
		t.Fatal(err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusNotFound {
		t.Errorf("concept after the delete = %d, want gone (404)", getResp.StatusCode)
	}
}

// A concept whose document declared no title comes back with the key
// absent — on a search hit, in a View, and in a context pack.
//
// `title` is RECOMMENDED with no default (OKF SPEC §4.1: "If omitted,
// consumers MAY derive a title from the filename"), so a wire that
// resolved it to the id's last segment asserted a value the document
// never declared, and a client could not tell a title from a filename
// (design docs 0064, 0136 §1). `status` stays resolved, because SPEC
// §5.4 does give it a normative default — a resolved status reports what
// the spec says the document means.
//
// Nothing else fails if this is only half done: the schema-vs-Go check
// compares property names and cannot see `omitempty`, and the contract
// validator cannot flag a key that is merely present. So this reads the
// JSON as a map and asks whether the key is there at all.
func TestRESTIntegrationTitlelessConceptCarriesNoTitleKey(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restnotitle")
	id := typ + "/revenue"
	removeEntries(t, srv, id)
	// No title: key, and a body distinctive enough for one search to find
	// exactly this concept.
	doc := fmt.Sprintf("---\ntype: %s\ndescription: %s\n---\n\n%s\n", typ, typ, typ)
	resp := putDoc(t, srv.URL, id, []byte(doc), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}

	hasTitle := func(m map[string]any) bool { _, ok := m["title"]; return ok }

	// The View at the concept's own address.
	var view map[string]any
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &view)
	summary, _ := view["summary"].(map[string]any)
	if summary == nil {
		t.Fatalf("view carries no summary: %v", view)
	}
	if hasTitle(summary) {
		t.Errorf("View summary declares a title the document did not: %v", summary["title"])
	}
	// The display name is still available to whoever needs one — derived
	// from the id, which is what SPEC §4.1 points a reader at.
	if got := domain.DisplayTitle("", id); got != "revenue" {
		t.Errorf("DisplayTitle fallback = %q, want revenue", got)
	}

	// A search hit, which inherits Summary through allOf.
	var search struct {
		Hits []map[string]any `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?q="+typ+"&type="+typ, &search)
	if len(search.Hits) != 1 {
		t.Fatalf("search hits = %d, want 1", len(search.Hits))
	}
	if hasTitle(search.Hits[0]) {
		t.Errorf("search hit declares a title the document did not: %v", search.Hits[0]["title"])
	}

	// A linked_from row, the remaining projection with a title spelling
	// of its own (design doc 0106): a titleless linker is named with the
	// key absent, not resolved.
	linker := typ + "/linker"
	removeEntries(t, srv, linker)
	resp = putDoc(t, srv.URL, linker,
		[]byte(fmt.Sprintf("---\ntype: %s\n---\n\nsee [it](/%s.md)\n", typ, id)), true)
	resp.Body.Close()
	var linkedView struct {
		LinkedFrom []map[string]any `json:"linked_from"`
	}
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &linkedView)
	if len(linkedView.LinkedFrom) != 1 {
		t.Fatalf("linked_from rows = %d, want 1", len(linkedView.LinkedFrom))
	}
	if hasTitle(linkedView.LinkedFrom[0]) {
		t.Errorf("linked_from row declares a title the document did not: %v", linkedView.LinkedFrom[0]["title"])
	}

	// A concept that does declare one still carries it.
	titled := typ + "/orders"
	removeEntries(t, srv, titled)
	resp = putDoc(t, srv.URL, titled,
		[]byte(fmt.Sprintf("---\ntype: %s\ntitle: 受注\n---\n\n%s\n", typ, typ)), true)
	resp.Body.Close()
	var titledView map[string]any
	getJSON(t, srv.URL+"/api/v1/bundle/"+titled+".md", &titledView)
	s, _ := titledView["summary"].(map[string]any)
	if s["title"] != "受注" {
		t.Errorf("a declared title did not survive: %v", s["title"])
	}
}

// observed.generated.at is OKF SPEC §5.2's "last meaningful change", so a
// write that only reformats the document must not move it — and the JSON
// must report the same instant the exported document's own generated.at
// carries. The two used to disagree: the document rendered
// ContentChangedAt and the JSON rendered UpdatedAt, which the store bumps
// on every write (design doc 0064).
func TestRESTIntegrationGeneratedAtIsTheContentsInstant(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	typ := testdb.Unique(t, "restgen")
	id := typ + "/revenue"
	removeEntries(t, srv, id)

	resp := putDoc(t, srv.URL, id,
		[]byte(fmt.Sprintf("---\ntype: %s\ntitle: 売上\n---\n\n本文。\n", typ)), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	var first domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &first)

	// Different bytes saying the same thing: a comment and a reordered
	// frontmatter. The row's version moves; what the concept says does not.
	resp = putDoc(t, srv.URL, id,
		[]byte(fmt.Sprintf("---\n# 財務の合意による\ntitle: 売上\ntype: %s\n---\n\n本文。\n", typ)), false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Ochakai-Unchanged") == "true" {
		t.Fatalf("reformat = %d, Ochakai-Unchanged = %q",
			resp.StatusCode, resp.Header.Get("Ochakai-Unchanged"))
	}

	var after domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &after)
	if !after.Observed.Generated.At.Equal(first.Observed.Generated.At) {
		t.Errorf("a reformat moved observed.generated.at: %s → %s",
			first.Observed.Generated.At, after.Observed.Generated.At)
	}
	if !after.Summary.UpdatedAt.After(first.Summary.UpdatedAt) {
		t.Errorf("a reformat left updated_at where it was: %s", after.Summary.UpdatedAt)
	}

	// And the two renderings of the one address agree: the exported
	// document's generated.at is the instant the JSON reports.
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/bundle/"+id+".md", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/markdown")
	docResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(docResp.Body)
	docResp.Body.Close()
	want := `at: "` + after.Observed.Generated.At.UTC().Format(time.RFC3339) + `"`
	if !strings.Contains(string(served), want) {
		t.Errorf("the document's generated.at is not the JSON's %s:\n%s", want, served)
	}
}

// Three conditions answer 409 and one answers 412, and until design doc
// 0083 the only thing separating them on the wire was an English
// sentence the compatibility policy lets move in any release. The code
// is what a client branches on, so it is pinned here per condition
// rather than trusted to a mapping nobody reads.
func TestRESTIntegrationErrorCodes(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	typ := testdb.Unique(t, "restcode")
	id := typ + "/reading"
	t.Cleanup(func() { removeEntries(t, srv, id) })

	codeOf := func(t *testing.T, resp *http.Response) string {
		t.Helper()
		defer resp.Body.Close()
		var body struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode error envelope: %v", err)
		}
		if body.Error == "" {
			t.Error("the envelope carries a code but no sentence; both are the contract")
		}
		if !domain.ValidErrorCode(body.Code) {
			t.Errorf("code %q is outside the vocabulary the contract declares", body.Code)
		}
		return body.Code
	}

	doc := docFrom(t, map[string]any{"type": typ, "id": id, "title": "codes"})
	resp := putDoc(t, srv.URL, id, doc, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	// 404: nothing at this address.
	resp, err := http.Get(srv.URL + "/api/v1/bundle/" + typ + "/nothing.md")
	if err != nil {
		t.Fatal(err)
	}
	if got := codeOf(t, resp); got != domain.CodeNotFound {
		t.Errorf("missing concept code = %q, want %q", got, domain.CodeNotFound)
	}

	// 412 with a different meaning than the 412 below: the path is
	// occupied. Same status, different problem — pick another id, rather
	// than re-read and retry — which is exactly what the code is for.
	resp = putDoc(t, srv.URL, id, doc, true)
	if resp.StatusCode != http.StatusPreconditionFailed {
		resp.Body.Close()
		t.Fatalf("create over a live id = %d, want 412", resp.StatusCode)
	}
	if got := codeOf(t, resp); got != domain.CodeAlreadyExists {
		t.Errorf("taken id code = %q, want %q", got, domain.CodeAlreadyExists)
	}

	// 409: purge of a live concept. Destruction takes two steps.
	req, err := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/bundle/"+id+".md?purge=true", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusConflict {
		resp.Body.Close()
		t.Fatalf("purge of a live concept = %d, want 409", resp.StatusCode)
	}
	if got := codeOf(t, resp); got != domain.CodeNotDeleted {
		t.Errorf("live purge code = %q, want %q", got, domain.CodeNotDeleted)
	}

	// 412: the If-Match precondition did not hold.
	req, err = http.NewRequest(http.MethodPut, srv.URL+"/api/v1/bundle/"+id+".md", bytes.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "text/markdown")
	req.Header.Set("If-Match", `"not-the-stored-hash"`)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusPreconditionFailed {
		resp.Body.Close()
		t.Fatalf("stale If-Match = %d, want 412", resp.StatusCode)
	}
	if got := codeOf(t, resp); got != domain.CodePreconditionFailed {
		t.Errorf("stale precondition code = %q, want %q", got, domain.CodePreconditionFailed)
	}

}

// The passage that explains a hit travels on the wire, and a listing —
// which has no query — carries none (design doc 0084).
func TestRESTIntegrationSearchCarriesTheMatchingPassage(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	typ := testdb.Unique(t, "restsnip")
	id := typ + "/reading"
	t.Cleanup(func() { removeEntries(t, srv, id) })

	body := "毎年のことなので調査には値しない。" + strings.Repeat("前置きが長い。", 30) +
		"棚卸資産の回転が落ちるのは在庫の積み増しによる。"
	doc := docFrom(t, map[string]any{
		"type": typ, "id": id, "title": "八月の読み方", "body": body,
	})
	resp := putDoc(t, srv.URL, id, doc, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}

	var searched struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?q="+url.QueryEscape("棚卸資産")+"&type="+typ, &searched)
	if len(searched.Hits) != 1 {
		t.Fatalf("hits = %d, want the one concept", len(searched.Hits))
	}
	if snip := searched.Hits[0].Snippet; !strings.Contains(snip, "棚卸資産") {
		t.Errorf("snippet = %q, want the passage where the query landed", snip)
	}

	var listed struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?sort=verified_at&type="+typ, &listed)
	if len(listed.Hits) != 1 {
		t.Fatalf("listed = %d, want the one concept", len(listed.Hits))
	}
	if snip := listed.Hits[0].Snippet; snip != "" {
		t.Errorf("a listing carries snippet %q; there is no query to have matched", snip)
	}
}

// TestIntegrationAWriteSaysWhatItDidInTheBody walks the three answers a
// write can give through the response body (design doc 0097): created,
// updated, unchanged — plus the dry run, which says what a write would
// have been, and the read, which says nothing because it did none of
// them.
//
// The headers are asserted beside the body deliberately. They stay
// (header names are inside the freeze, 0082 §2), so the two have to
// agree; a body that said "updated" while Ochakai-Unchanged said "true"
// would be worse than the header alone.
func TestIntegrationAWriteSaysWhatItDidInTheBody(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	typ := testdb.Unique(t, "planit")
	id := typ + "/metrics/revenue"
	first := docFrom(t, map[string]any{"type": typ, "id": id, "title": "Revenue"})
	second := docFrom(t, map[string]any{"type": typ, "id": id, "title": "Revenue, net"})

	viewOf := func(t *testing.T, resp *http.Response) domain.View {
		t.Helper()
		var v domain.View
		if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return v
	}

	resp := putDoc(t, srv.URL, id, first, true)
	v := viewOf(t, resp)
	resp.Body.Close()
	if v.Plan != domain.PlanCreated {
		t.Errorf("first write: plan = %q, want %q", v.Plan, domain.PlanCreated)
	}
	resp = putDoc(t, srv.URL, id, second, false)
	v = viewOf(t, resp)
	resp.Body.Close()
	if v.Plan != domain.PlanUpdated {
		t.Errorf("changed write: plan = %q, want %q", v.Plan, domain.PlanUpdated)
	}
	resp = putDoc(t, srv.URL, id, second, false)
	unchangedHeader := resp.Header.Get("Ochakai-Unchanged")
	v = viewOf(t, resp)
	resp.Body.Close()
	if v.Plan != domain.PlanUnchanged || unchangedHeader != "true" {
		t.Errorf("identical write: plan = %q, Ochakai-Unchanged = %q",
			v.Plan, unchangedHeader)
	}

	// A dry run is the write withheld, so it answers with the word the
	// write would have been — in both places.
	req, err := http.NewRequest(http.MethodPut,
		srv.URL+"/api/v1/bundle/"+id+".md?dry_run=true", bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "text/markdown")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	planHeader := resp.Header.Get("Ochakai-Plan")
	v = viewOf(t, resp)
	resp.Body.Close()
	if v.Plan != domain.PlanUpdated || planHeader != domain.PlanUpdated {
		t.Errorf("dry run: plan = %q, Ochakai-Plan = %q, want %q both",
			v.Plan, planHeader, domain.PlanUpdated)
	}

	// And a read did none of the three, so it says none of them: a field
	// that appeared on every response would be one nobody could act on.
	var read domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &read)
	if read.Plan != "" {
		t.Errorf("a read carries a plan: %q", read.Plan)
	}
}

// TestIntegrationAWriteSaysWhatItReadDifferently is 0113's half of the
// same shape: the strings Ochakai-Note has always carried are in the body
// too, so a caller reading `curl | jq` — and the web UI, which is the
// surface that never read the header — learns that the document it sent
// was not read the way it was written.
//
// The header is asserted beside the body for 0097's reason: both are
// answers to the same question, and the failure worth catching is the two
// disagreeing. Two reinterpretations, not one, because the field is a
// list: one note that arrived as a bare string would pass a test written
// against a single value.
func TestIntegrationAWriteSaysWhatItReadDifferently(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	typ := testdb.Unique(t, "noteit")
	id := typ + "/metrics/revenue"

	// A status outside the OKF lifecycle and a date that is not one: both
	// are accepted, neither is stored as written, and until 0113 the only
	// place either was said was a header.
	doc := []byte("---\ntype: " + typ + "\ntitle: Revenue\n" +
		"status: retired\nstale_after: いつか\n---\n\n受注合計。\n")

	resp := putDoc(t, srv.URL, id, doc, true)
	var created domain.View
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	header := resp.Header.Values("Ochakai-Note")
	if len(created.Notes) != 2 {
		t.Fatalf("notes = %q, want the status and the date", created.Notes)
	}
	if !slices.Equal(created.Notes, header) {
		t.Errorf("body notes %q and Ochakai-Note %q are two answers to one question",
			created.Notes, header)
	}
	if !strings.Contains(created.Notes[0], "retired") ||
		!strings.Contains(created.Notes[1], "stale_after") {
		t.Errorf("notes = %q, want each to name the value it read differently", created.Notes)
	}

	// A dry run parses the same document, so it reports the same notes —
	// which is the point of the dry run being the write withheld rather
	// than a second implementation of it (design doc 0061).
	resp = dryRunDoc(t, srv.URL, id, doc)
	var planned domain.View
	if err := json.NewDecoder(resp.Body).Decode(&planned); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()
	if !slices.Equal(planned.Notes, created.Notes) {
		t.Errorf("dry run notes = %q, want the write's %q", planned.Notes, created.Notes)
	}

	// A clean document has nothing to report, and a read parsed no
	// document at all: `notes` is absent from both, so a client that sees
	// the key sees a reinterpretation.
	clean := docFrom(t, map[string]any{"type": typ, "id": id, "title": "Revenue"})
	resp = putDoc(t, srv.URL, id, clean, false)
	var rewritten domain.View
	if err := json.NewDecoder(resp.Body).Decode(&rewritten); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()
	if len(rewritten.Notes) != 0 {
		t.Errorf("a document read as written carries notes: %q", rewritten.Notes)
	}
	var read domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &read)
	if len(read.Notes) != 0 {
		t.Errorf("a read carries notes: %q", read.Notes)
	}
}

// failingEmbedder is configured and cannot answer — an embedding provider
// outage, which is the one thing that degrades a ranking (design doc
// 0114). Not having an embedder at all is a different state and is not
// degraded, which the service test pins.
type failingEmbedder struct{}

func (failingEmbedder) Embed(context.Context, embed.Task, []string) ([][]float32, error) {
	return nil, errors.New("provider unavailable")
}

func (failingEmbedder) Model() string { return "failing" }

// TestIntegrationASearchSaysWhenItDegraded walks the flag over the wire
// and through the contract check: the answer to a search that lost its
// embeddings carries degraded, and everything that did not lose them —
// an ordinary search, and a listing, which has no query to embed —
// carries nothing at all.
//
// Absent rather than false is the half worth a test. A key that stood on
// every response would be one no caller reads, which is the whole reason
// it is spelled this way (design doc 0114 §3).
func TestIntegrationASearchSaysWhenItDegraded(t *testing.T) {
	svc := newIntegrationService(t)
	typ := testdb.Unique(t, "degraded")
	id := typ + "/revenue"
	ordinary := checkedServer(t, Handler(svc))
	removeEntries(t, ordinary, id)

	resp := putDoc(t, ordinary.URL, id,
		docFrom(t, map[string]any{"type": typ, "id": id, "title": "revenue"}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}

	answer := func(t *testing.T, srv *httptest.Server, query string) map[string]any {
		t.Helper()
		var body map[string]any
		getJSON(t, srv.URL+"/api/v1/search?"+query, &body)
		return body
	}

	// The store answers, the embedder is absent, and nothing is claimed
	// about the ranking.
	if body := answer(t, ordinary, "q=revenue&type="+url.QueryEscape(typ)); body["degraded"] != nil {
		t.Errorf("an ordinary search reported degraded=%v; the key belongs to an outage", body["degraded"])
	}

	// The same store behind a service whose embedder cannot answer.
	broken := checkedServer(t, Handler(&service.Service{
		Store: svc.Store, Embedder: failingEmbedder{}, Log: slog.New(slog.DiscardHandler),
	}))
	body := answer(t, broken, "q=revenue&type="+url.QueryEscape(typ))
	if body["degraded"] != true {
		t.Errorf("degraded = %v, want true: the query could not be embedded", body["degraded"])
	}
	if hits, _ := body["hits"].([]any); len(hits) == 0 {
		t.Error("degrading dropped the lexical hits; falling back to them is the point")
	}

	// A listing embeds nothing, so the same outage says nothing about it.
	if body := answer(t, broken, "sort=verified_at&type="+url.QueryEscape(typ)); body["degraded"] != nil {
		t.Errorf("a listing reported degraded=%v; it ranks nothing", body["degraded"])
	}
}

// The access policy over the wire, with its precondition (design doc
// 0120). The database is this test's own: a policy is the whole
// deployment's, and a rule written into the shared one would scope every
// other test running beside it.
func TestAccessPolicyCarriesItsVersionAndHonoursIfMatch(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.Private(t, "restacl"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	// Nothing authenticates in front of this handler, so every request
	// arrives as httpauth.Actor's default — and that principal is the one
	// OCHAKAI_ADMINS has to name, because writing a policy is an
	// administrator's own operation rather than one the empty policy lets
	// anybody through (design doc 0122). Naming it rather than `*` is the
	// difference the outsider below tests.
	const caller = "process:unknown"
	svc := &service.Service{
		Store:  s,
		Log:    slog.New(slog.NewTextHandler(os.Stderr, nil)),
		Config: &config.Config{Admins: []string{caller}},
	}
	srv := checkedServer(t, Handler(svc))

	readPolicy := func() (etag, version string) {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/v1/access")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /api/v1/access: %s", resp.Status)
		}
		var body struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return resp.Header.Get("ETag"), body.Version
	}
	put := func(doc, ifMatch string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/access", strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if ifMatch != "" {
			req.Header.Set("If-Match", ifMatch)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	t.Cleanup(func() {
		resp := put(`{"rules":[]}`, "")
		resp.Body.Close()
	})

	etag, version := readPolicy()
	// The header and the body say the same thing, which is what lets a
	// client that only read the document write it back conditionally.
	if etag != `"`+version+`"` {
		t.Errorf("ETag %q and body version %q disagree", etag, version)
	}

	// The same store behind a deployment that names somebody else. An
	// empty policy lets every caller through the whole-bundle check
	// (0109 §2), so this write used to land and then answer 403 on the
	// read back — a status that says nothing was written, over rows that
	// were. Now it is refused before the write (0122).
	outside := checkedServer(t, Handler(&service.Service{
		Store:  s,
		Log:    slog.New(slog.NewTextHandler(os.Stderr, nil)),
		Config: &config.Config{Admins: []string{"human:ops@example.co.jp"}},
	}))
	locking := `{"rules":[{"prefix":"restacl","principal":"human:sato@example.co.jp","may_write":false}]}`
	req, err := http.NewRequest(http.MethodPut, outside.URL+"/api/v1/access", strings.NewReader(locking))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a caller outside OCHAKAI_ADMINS writing the first rule: %s, want 403", resp.Status)
	}
	if _, after := readPolicy(); after != version {
		t.Errorf("the policy moved to version %q behind a 403; the refusal has to be a refusal", after)
	}

	first := `{"rules":[{"prefix":"restacl/growth","principal":"human:tanaka@example.co.jp","may_write":true}]}`
	resp = put(first, etag)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a conditional write on the version just read: %s", resp.Status)
	}
	if got := resp.Header.Get("ETag"); got == "" || got == etag {
		t.Errorf("the write answered with ETag %q; want a new version", got)
	}

	// A second editor still holding the first version writes a policy
	// that would drop the rule above. It is refused, not merged.
	second := `{"rules":[{"prefix":"restacl/sales","principal":"human:sato@example.co.jp","may_write":true}]}`
	resp = put(second, etag)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("a stale If-Match: %s, want 412", resp.Status)
	}

	// The create-only precondition has nothing to mean on a document
	// that always exists, and is named rather than ignored.
	req, err = http.NewRequest(http.MethodPut, srv.URL+"/api/v1/access", strings.NewReader(second))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-None-Match", "*")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("If-None-Match on the policy: %s, want 400", resp.Status)
	}

	// The document a read returns is one a write takes back: the version
	// field travels in and is ignored, so `access --json | access -f`
	// keeps working.
	_, current := readPolicy()
	resp = put(`{"rules":[],"version":"`+current+`"}`, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a document carrying the version it was read at: %s", resp.Status)
	}
}

// A caller a policy bounds reads the policy too, and reads only the
// rows that name it — nothing it could replace, and nobody else's row
// (decision 0170). An administrator reads the whole document and no
// `mine`: the absence is the same one the statistics' scope uses for
// "nothing bounds you".
func TestABoundedCallerReadsItsOwnRulesIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.Private(t, "restaclmine"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	const admin = "process:unknown"
	adminSrv := checkedServer(t, Handler(&service.Service{
		Store:  s,
		Log:    slog.New(slog.NewTextHandler(os.Stderr, nil)),
		Config: &config.Config{Admins: []string{admin}},
	}))
	// The same store behind a deployment whose administrator is somebody
	// else, so the test's caller arrives as a principal the policy names.
	boundSrv := checkedServer(t, Handler(&service.Service{
		Store:  s,
		Log:    slog.New(slog.NewTextHandler(os.Stderr, nil)),
		Config: &config.Config{Admins: []string{"human:ops@example.co.jp"}},
	}))
	put := func(doc string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, adminSrv.URL+"/api/v1/access", strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT /api/v1/access: %s", resp.Status)
		}
	}
	put(`{"rules":[{"prefix":"restaclmine","principal":"*","may_write":false},
		{"prefix":"restaclmine/growth","principal":"process:unknown","may_write":true},
		{"prefix":"restaclmine/personnel","principal":"human:hr@example.co.jp","may_write":true}]}`)
	t.Cleanup(func() { put(`{"rules":[]}`) })

	type body struct {
		Rules   []domain.AccessRule  `json:"rules"`
		Version string               `json:"version"`
		Mine    *[]domain.AccessRule `json:"mine"`
	}
	read := func(srv *httptest.Server) body {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/v1/access")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /api/v1/access: %s", resp.Status)
		}
		var b body
		if err := json.NewDecoder(resp.Body).Decode(&b); err != nil {
			t.Fatal(err)
		}
		return b
	}

	bound := read(boundSrv)
	if len(bound.Rules) != 0 {
		t.Errorf("a bounded caller was handed %d editable rule(s)", len(bound.Rules))
	}
	if bound.Version == "" {
		t.Error("a bounded caller's read carried no version")
	}
	if bound.Mine == nil {
		t.Fatal("a bounded caller's read carried no `mine`")
	}
	if len(*bound.Mine) != 2 {
		t.Fatalf("mine = %v, want the two rows naming * and this caller", *bound.Mine)
	}
	for _, r := range *bound.Mine {
		if r.Principal == "human:hr@example.co.jp" {
			t.Errorf("a bounded caller was shown somebody else's row: %v", r)
		}
		// The document above does not say may_verify, which reads as what
		// may_write says (decision 0177).
		if r.MayVerify != r.MayWrite {
			t.Errorf("a rule written without may_verify came back as %+v", r)
		}
	}

	whole := read(adminSrv)
	if len(whole.Rules) != 3 {
		t.Errorf("the administrator read %d rule(s), want 3", len(whole.Rules))
	}
	if whole.Mine != nil {
		t.Errorf("the administrator's read carried mine = %v; nothing bounds an administrator", *whole.Mine)
	}
}

// Whether something is at an address outside the caller's scope is itself
// the boundary (design doc 0109 §4), so every request has to be answered
// there as it is at an address that holds nothing. Three handlers looked at
// what the address held before asking whether this caller may know, and
// chose their refusal by it.
func TestRESTIntegrationARefusalDoesNotSayWhatIsOutOfScope(t *testing.T) {
	ctx := context.Background()
	s, err := store.New(ctx, testdb.Private(t, "restoracle"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	s.UseBlobStore(s.PostgresBlobs())
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	adminSrv := checkedServer(t, Handler(&service.Service{
		Store: s, Log: log, Config: &config.Config{Admins: []string{"process:unknown"}},
	}))
	boundSrv := checkedServer(t, Handler(&service.Service{
		Store: s, Log: log, Config: &config.Config{Admins: []string{"human:ops@example.co.jp"}},
	}))
	do := func(t *testing.T, base, method, target, body string, header map[string]string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, base+"/api/v1"+target, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(b)
	}

	const concept = "---\ntype: Metric\ntitle: x\nstatus: draft\n---\n\nbody\n"
	for _, dir := range []string{"hidden", "open"} {
		for _, o := range []struct{ name, mediaType, body string }{
			{"concept.md", "text/markdown", concept},
			{"README.md", "text/markdown", "# not a concept\n"},
			{"data.csv", "application/octet-stream", "a,b\n1,2\n"},
		} {
			if code, b := do(t, adminSrv.URL, http.MethodPut, "/bundle/"+dir+"/"+o.name, o.body,
				map[string]string{"Content-Type": o.mediaType}); code >= 300 {
				t.Fatalf("seeding %s/%s: %d %s", dir, o.name, code, b)
			}
		}
	}
	if code, b := do(t, adminSrv.URL, http.MethodPut, "/access",
		`{"rules":[{"prefix":"open","principal":"*","may_write":true}]}`,
		map[string]string{"Content-Type": "application/json"}); code != http.StatusOK {
		t.Fatalf("PUT /access: %d %s", code, b)
	}

	archive := map[string]string{"Accept": "application/gzip"}
	stale := map[string]string{"If-Match": `"` + strings.Repeat("0", 64) + `"`}
	for _, tc := range []struct {
		name, method, query string
		header              map[string]string
		// visible is what the README.md answers inside the scope, so the
		// request is known to be one whose answer depends on what is there.
		visible int
	}{
		{"an archive", http.MethodGet, "", archive, http.StatusConflict},
		{"a history longer than a concept's may be", http.MethodGet, "?history&limit=500", nil, http.StatusOK},
		{"a delete with a precondition", http.MethodDelete, "", stale, http.StatusBadRequest},
		{"a delete with a note", http.MethodDelete, "?note=why", nil, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code, b := do(t, boundSrv.URL, tc.method, "/bundle/open/README.md"+tc.query, "", tc.header); code != tc.visible {
				t.Errorf("inside the scope: %d %s, want %d", code, b, tc.visible)
			}
			for ext, names := range map[string][]string{
				".md": {"concept", "README"}, ".csv": {"data"},
			} {
				wantCode, wantBody := do(t, boundSrv.URL, tc.method, "/bundle/hidden/nothing"+ext+tc.query, "", tc.header)
				for _, name := range names {
					code, b := do(t, boundSrv.URL, tc.method, "/bundle/hidden/"+name+ext+tc.query, "", tc.header)
					if b = strings.ReplaceAll(b, "hidden/"+name, "hidden/nothing"); code != wantCode || b != wantBody {
						t.Errorf("hidden/%s%s answers %d %s\nan address that holds nothing answers %d %s",
							name, ext, code, b, wantCode, wantBody)
					}
				}
			}
		})
	}
}

// Design doc 0127: an archive of a subtree says it is one, in the two
// places its reader meets it — the name it arrives under, and the root
// index.md inside it. Before this, a subtree and a whole base were the
// same shape, so a part of a base could be kept as a backup and found
// wanting on the day it was restored.
func TestRESTIntegrationASubtreeArchiveSaysItIsOne(t *testing.T) {
	lockLiveAttachments(t)
	srv, _ := newIntegrationServer(t)
	root := testdb.Unique(t, "restscope")
	ids := []string{root + "/teams/growth/revenue", root + "/glossary/arr"}
	for _, id := range ids {
		putDoc(t, srv.URL, id, []byte("---\ntype: Metric\ntitle: "+id+"\n---\n\nbody\n"), false).Body.Close()
	}
	removeEntries(t, srv, ids...)

	read := func(t *testing.T, at string) (disposition string, rootIndex string, paths []string) {
		t.Helper()
		resp, err := getArchive(t, srv.URL+"/api/v1/bundle"+at, "")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			paths = append(paths, h.Name)
			if h.Name == "index.md" {
				b, err := io.ReadAll(tr)
				if err != nil {
					t.Fatal(err)
				}
				rootIndex = string(b)
			}
		}
		return resp.Header.Get("Content-Disposition"), rootIndex, paths
	}

	// The whole base is exactly what it was.
	disp, index, _ := read(t, "/")
	if !strings.Contains(disp, `filename="ochakai-okf.tar.gz"`) {
		t.Errorf("the whole base arrived as %q", disp)
	}
	if strings.Contains(index, "bundle_scope") {
		t.Errorf("a whole-base archive declared a scope:\n%s", index)
	}

	// A subtree names itself twice — in the heading and in the body of
	// the root index.md, and in the filename. Not in frontmatter: the
	// keys SPEC §8.1 gives a bundle-root index.md describe the bundle,
	// and a scope key would say a third time what the heading and the
	// filename already say (design doc 0134).
	sub := root + "/teams/growth"
	disp, index, paths := read(t, "/"+sub)
	if !strings.Contains(disp, "ochakai-okf-"+strings.ReplaceAll(sub, "/", "-")+".tar.gz") {
		t.Errorf("a subtree archive arrived as %q, want its own name", disp)
	}
	if !strings.Contains(index, "# ochakai knowledge bundle: "+sub) {
		t.Errorf("the root index does not name the subtree in its heading:\n%s", index)
	}
	if strings.Contains(index, "bundle_scope") {
		t.Errorf("the root index carries a key SPEC §8 has no room for:\n%s", index)
	}
	if !strings.Contains(index, "not a whole-base backup") {
		t.Errorf("the root index does not say what it is to a person:\n%s", index)
	}
	// And it is still a bundle: full paths, its own indexes, and nothing
	// from outside the subtree.
	var carried bool
	for _, p := range paths {
		if p == sub+"/revenue.md" {
			carried = true
		}
		if strings.Contains(p, "glossary") {
			t.Errorf("the subtree archive carried %q from outside it", p)
		}
	}
	if !carried {
		t.Errorf("the subtree archive is missing its own concept: %v", paths)
	}

	// A subtree spelled the way this product's first audience spells one.
	// An id is any valid UTF-8, and folding those characters out of the
	// filename took 0127's own half of the promise back out with them:
	// the name said nothing, or worse, said the name of the directory
	// above.
	jp := root + "/営業/売上"
	putDoc(t, srv.URL, jp+"/実績", []byte("---\ntype: Metric\ntitle: 実績\n---\n\nbody\n"), false).Body.Close()
	removeEntries(t, srv, jp+"/実績")
	disp, index, paths = read(t, "/"+jp)
	if strings.Contains(disp, `filename="ochakai-okf-.tar.gz"`) || !strings.Contains(disp, "%E5%96%B6%E6%A5%AD") {
		t.Errorf("a Japanese subtree arrived as %q, want a name that is its own", disp)
	}
	if !strings.Contains(disp, `filename*=UTF-8''`) {
		t.Errorf("a Japanese subtree carries no exact name: %q", disp)
	}
	if got := archiveFilename(root + "/営業"); strings.Contains(disp, `filename="`+got+`"`) {
		t.Errorf("the archive of %q arrived under the name of %q: %q", jp, root+"/営業", disp)
	}
	if !strings.Contains(index, "# ochakai knowledge bundle: "+jp) {
		t.Errorf("the root index does not name the subtree in its heading:\n%s", index)
	}
	if !slices.Contains(paths, jp+"/実績.md") {
		t.Errorf("the subtree archive is missing its own concept: %v", paths)
	}
}

// The directory form of the same operation (design doc 0132). On the
// wire it is the same endpoint under a different pair of keys, and the
// two are told apart by the keys rather than by a flag — a concept and a
// directory may share a name, so nothing here can be inferred. This is
// also what puts the form under the OpenAPI contract check.
func TestRESTIntegrationMoveDirectory(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	root := testdb.Unique(t, "restmovedir")
	old, dst := root+"/old", root+"/new"
	create := func(id, body string) {
		t.Helper()
		payload := docFrom(t, map[string]any{"type": root, "id": id, "title": "t", "body": body})
		resp := putDoc(t, srv.URL, id, payload, true)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("create %s = %d: %s", id, resp.StatusCode, b)
		}
	}
	create(old+"/a", "見出し [b](/"+old+"/b.md) を参照。")
	create(old+"/b", "本文。")
	// The concept that shares the directory's name: it must not move.
	create(old, "同名の concept。")
	removeEntries(t, srv, old, old+"/a", old+"/b", dst+"/a", dst+"/b")

	// The status and the bytes, so no response escapes this helper for a
	// caller to forget to close.
	post := func(body map[string]string) (int, []byte) {
		t.Helper()
		b, _ := json.Marshal(body)
		resp, err := http.Post(srv.URL+"/api/v1/move", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, out
	}

	// Naming both an id and a directory at once is refused, and the
	// refusal is pinned in TestMoveRefusesBothAddresses rather than here:
	// this server validates every request against api/openapi.yaml, and
	// the spec's oneOf already says the two pairs are exclusive, so a
	// request carrying both cannot be sent through the contract check.
	code, body := post(map[string]string{"from_prefix": old, "to_prefix": dst})
	if code != http.StatusOK {
		t.Fatalf("move --directory = %d, want 200: %s", code, body)
	}
	var out struct {
		FromPrefix string `json:"from_prefix"`
		ToPrefix   string `json:"to_prefix"`
		Moved      int    `json:"moved"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode: %v: %s", err, body)
	}
	if out.Moved != 2 || out.FromPrefix != old || out.ToPrefix != dst {
		t.Errorf("answer = %+v, want the two concepts under %s and not the one named like it", out, old)
	}
	// The link that closed inside the directory followed both ends.
	var backlinks struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?links_to="+url.QueryEscape(dst+"/b"), &backlinks)
	if len(backlinks.Hits) != 1 || backlinks.Hits[0].ID != dst+"/a" {
		t.Errorf("links_to after the directory move = %+v, want %s", backlinks.Hits, dst+"/a")
	}
	// The concept sharing the directory's name is where it was.
	var kept domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+old+".md", &kept)
	if kept.ID != old {
		t.Errorf("the concept named like the directory = %q, want it left at %s", kept.ID, old)
	}
}

// TestRESTIntegrationAgentTurns walks a turn some other agent answered
// through the wire (design doc 0144): kept, listed, judged, and refused
// where it cannot be kept whole — every request and response checked
// against api/openapi.yaml on the way.
func TestRESTIntegrationAgentTurns(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	root := testdb.Unique(t, "turns")
	id := root + "/revenue"
	resp := putDoc(t, srv.URL, id, docFrom(t, map[string]any{
		"type": "Metric", "id": id, "title": "Revenue", "status": "draft",
	}), true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	removeEntries(t, srv, id)

	// The status and the body, read and closed here: nothing later needs
	// the response itself.
	post := func(path, body string, producer string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if producer != "" {
			req.Header.Set("Ochakai-Producer", producer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	// Who the turn is by and which producer it names come from
	// authentication, which this server does not configure; the service
	// test holds those (TestTurnsFromAnyAgentIntegration).
	status, body := post("/api/v1/agent/turns", `{"asked":"先月の売上は?","read":["`+id+`"],"sql":"SELECT 1"}`, "insightflow/1.4.0")
	if status != http.StatusCreated {
		t.Fatalf("keep = %d: %s", status, body)
	}
	var kept struct {
		Turn struct {
			ID   string   `json:"id"`
			By   string   `json:"by"`
			Read []string `json:"read"`
		} `json:"turn"`
	}
	if err := json.Unmarshal(body, &kept); err != nil {
		t.Fatal(err)
	}
	if kept.Turn.ID == "" || kept.Turn.By == "" || len(kept.Turn.Read) != 1 {
		t.Errorf("kept turn = %+v", kept.Turn)
	}

	var page struct {
		Turns []struct {
			ID string `json:"id"`
		} `json:"turns"`
	}
	getJSON(t, srv.URL+"/api/v1/agent/turns?limit=100", &page)
	var listed bool
	for _, tr := range page.Turns {
		listed = listed || tr.ID == kept.Turn.ID
	}
	if !listed {
		t.Error("the kept turn is not in the caller's own listing")
	}

	status, body = post("/api/v1/agent/turns/"+kept.Turn.ID, `{"verdict":"good"}`, "")
	if status != http.StatusOK {
		t.Fatalf("judge = %d: %s", status, body)
	}
	getJSON(t, srv.URL+"/api/v1/agent/turns?verdict=good&limit=100", &page)
	listed = false
	for _, tr := range page.Turns {
		listed = listed || tr.ID == kept.Turn.ID
	}
	if !listed {
		t.Error("the judged turn is not listed as good")
	}

	// Only bodies the contract admits: one it does not is refused by the
	// spec check before the handler's answer could be read.
	for name, body := range map[string]string{
		"an unknown key":    `{"asked":"q","read":[],"answer":"42"}`,
		"a missing concept": `{"asked":"q","read":["` + root + `/missing"]}`,
	} {
		if status, b := post("/api/v1/agent/turns", body, ""); status != http.StatusBadRequest {
			t.Errorf("%s: keep = %d, want 400: %s", name, status, b)
		}
	}
}

// Decision 0177 over the wire: a rule that says may_verify false makes an
// editor, whose ruling is a 403 that says which right is missing.
func TestAccessEditorMayNotRuleIntegration(t *testing.T) {
	s, err := store.New(context.Background(), testdb.Private(t, "restacledit"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	server := func(admin string) *httptest.Server {
		return checkedServer(t, Handler(&service.Service{
			Store:  s,
			Log:    slog.New(slog.NewTextHandler(os.Stderr, nil)),
			Config: &config.Config{Admins: []string{admin}},
		}))
	}
	// This server names nobody, so the caller is process:unknown.
	adminSrv, editorSrv := server("process:unknown"), server("human:ops@example.co.jp")
	send := func(srv *httptest.Server, method, path, contentType, doc string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", contentType)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(b)
	}
	if code, b := send(adminSrv, http.MethodPut, "/api/v1/access", "application/json",
		`{"rules":[{"prefix":"growth","principal":"process:unknown","may_write":true,"may_verify":false}]}`); code != http.StatusOK {
		t.Fatalf("PUT /api/v1/access: %d %s", code, b)
	}
	if _, b := send(editorSrv, http.MethodGet, "/api/v1/access", "", ""); !strings.Contains(b, `"may_verify":false`) {
		t.Errorf("an editor's own row does not say may_verify: %s", b)
	}
	if code, b := send(editorSrv, http.MethodPut, "/api/v1/bundle/growth/arr.md", "text/markdown",
		"---\ntype: Metric\ntitle: ARR\n---\n\nbody\n"); code/100 != 2 {
		t.Fatalf("an editor writing: %d %s", code, b)
	}
	if code, b := send(editorSrv, http.MethodPost, "/api/v1/review/growth/arr", "application/json",
		`{"ruling":"verified"}`); code != http.StatusForbidden || !strings.Contains(b, "may not verify") {
		t.Errorf("an editor's ruling answered %d %s, want 403 naming the right", code, b)
	}
}
