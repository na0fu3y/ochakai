package restapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A dry run answers with the values the write would stamp, not with the
// zero values of the fields the write happens to fill (design doc 0064).
// The empty actor was the worst of them: `observed.generated.by` with
// kind "" is a value the contract's own closed enum [human, process]
// forbids, and it was reaching the wire on every update plan.
func TestRESTIntegrationDryRunStampsWhatTheWriteWould(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	id := testdb.Unique(t, "restdrystamp") + "/revenue"
	removeEntries(t, srv, id)
	doc := docFrom(t, map[string]any{"type": testdb.Unique(t, "restdrystamp"), "id": id, "title": "plan values"})

	// The create plan resolves everything a created concept resolves.
	resp := dryRunDoc(t, srv.URL, id, doc)
	var planned domain.View
	if err := json.NewDecoder(resp.Body).Decode(&planned); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dry run = %d, want 200", resp.StatusCode)
	}
	if planned.Observed.Generated.By.Kind == "" || planned.Observed.Generated.By.Name == "" {
		t.Errorf("create plan generated.by = %+v, want the caller resolved", planned.Observed.Generated.By)
	}
	if planned.Observed.Generated.At.IsZero() {
		t.Error("create plan generated.at is the zero time")
	}
	if planned.Summary.CreatedAt.IsZero() || planned.Summary.UpdatedAt.IsZero() {
		t.Errorf("create plan times = %v / %v, want the instants the write would stamp",
			planned.Summary.CreatedAt, planned.Summary.UpdatedAt)
	}
	if planned.Summary.ContentHash == "" {
		t.Error("create plan carries no content_hash; the hash is deterministic and the write would return it")
	}

	// The hash the plan promised is the hash the write returns.
	resp = putDoc(t, srv.URL, id, doc, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("ETag"); got != `"`+planned.Summary.ContentHash+`"` {
		t.Errorf("write ETag = %q, want the plan's content_hash %q", got, planned.Summary.ContentHash)
	}

	// The update plan resolves the same set.
	edited := bytes.Replace(doc, []byte("plan values"), []byte("planned values"), 1)
	resp = dryRunDoc(t, srv.URL, id, edited)
	planned = domain.View{}
	if err := json.NewDecoder(resp.Body).Decode(&planned); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Ochakai-Plan"); got != "updated" {
		t.Fatalf("Ochakai-Plan = %q, want updated", got)
	}
	if planned.Observed.Generated.By.Kind == "" || planned.Observed.Generated.By.Name == "" {
		t.Errorf("update plan generated.by = %+v, want the caller resolved", planned.Observed.Generated.By)
	}
	if planned.Observed.Generated.At.IsZero() || planned.Summary.UpdatedAt.IsZero() {
		t.Error("update plan carries zero times")
	}
	if planned.Summary.ContentHash == "" {
		t.Error("update plan carries no content_hash")
	}
}

// The file plan resolves created_by and created_at the way the file
// write does — `File` has no omitempty on either, so a plan that left
// them zero put an empty actor and the year one on the wire (design doc
// 0064).
func TestRESTIntegrationFileDryRunStampsWhatTheWriteWould(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	dir := testdb.Unique(t, "restdryfile")
	path := dir + "/seeds.csv"
	req, _ := http.NewRequest(http.MethodPut,
		srv.URL+"/api/v1/bundle/"+path+"?dry_run=true", strings.NewReader("a,b\n1,2\n"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var planned domain.File
	if err := json.NewDecoder(resp.Body).Decode(&planned); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("file dry run = %d, want 200", resp.StatusCode)
	}
	if planned.CreatedBy.Kind == "" || planned.CreatedBy.Name == "" {
		t.Errorf("file plan created_by = %+v, want the caller resolved", planned.CreatedBy)
	}
	if planned.CreatedAt.IsZero() {
		t.Error("file plan created_at is the zero time")
	}
	// And nothing was written.
	head, err := http.Get(srv.URL + "/api/v1/bundle/" + path)
	if err != nil {
		t.Fatal(err)
	}
	head.Body.Close()
	if head.StatusCode != http.StatusNotFound {
		t.Errorf("the file dry run wrote: GET = %d, want 404", head.StatusCode)
	}
}

// Overwriting a file keeps the original creator on the row — created_at
// is not in the ON CONFLICT arm — so the response says the row's values
// rather than the current caller's, or it disagrees with the next GET
// (design doc 0064).
func TestRESTIntegrationFileOverwriteKeepsTheCreator(t *testing.T) {
	lockLiveAttachments(t)
	srv, s := newIntegrationServer(t)
	s.UseBlobStore(memBlobStore{})

	path := testdb.Unique(t, "restfileover") + "/seeds.csv"
	put := func(body string) domain.File {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPut,
			srv.URL+"/api/v1/bundle/"+path, strings.NewReader(body))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var f domain.File
		if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	first := put("a,b\n1,2\n")
	second := put("a,b\n3,4\n")
	if !second.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("overwrite created_at = %v, want the original %v", second.CreatedAt, first.CreatedAt)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/bundle/"+path, nil)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var meta domain.File
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !meta.CreatedAt.Equal(second.CreatedAt) {
		t.Errorf("GET created_at = %v, the PUT answered %v", meta.CreatedAt, second.CreatedAt)
	}
}

// trust is a closed request vocabulary: a value outside it is a 400
// naming the vocabulary, not a 200 with no hits — the silent no-op design
// doc 0064 §2 closed for unknown keys, closed for unknown values of the
// key whose misspelling used to read as an empty knowledge base. status
// is not closed (SPEC §5.4, decisions 0163, 0166): what it refuses is a
// value no concept could carry — empty, or holding a NUL — and so is
// type (SPEC §4.1, decision 0167), where only whitespace is empty too.
func TestRESTIntegrationTrustOutsideTheVocabularyAndMalformedStatusAre400(t *testing.T) {
	// Not checkedServer: these requests violate the contract's own
	// request enum on purpose, and the validator would report
	// exactly that. What is under test is the server's answer to an
	// off-contract value, so the requests go to the bare handler.
	srv := httptest.NewServer(Handler(newIntegrationService(t)))
	t.Cleanup(srv.Close)

	for q, want := range map[string]string{
		"/api/v1/search?q=revenue&trust=verified":       "must be one of",
		"/api/v1/search?q=revenue&trust=Human-Reviewed": "must be one of",
		"/api/v1/search?q=revenue&status=in%00review":   "NUL",
		"/api/v1/search?q=revenue&status=":              "non-empty",
		"/api/v1/search?q=revenue&type=Met%00ric":       "NUL",
		"/api/v1/search?q=revenue&type=%20%0A":          "whitespace",
	} {
		resp, err := http.Get(srv.URL + q)
		if err != nil {
			t.Fatal(err)
		}
		var e struct {
			Error string `json:"error"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", q, resp.StatusCode)
			continue
		}
		if !strings.Contains(e.Error, want) {
			t.Errorf("%s error = %q, want it to say %q", q, e.Error, want)
		}
	}

	// The vocabulary's own spellings still answer.
	resp, err := http.Get(srv.URL + "/api/v1/search?q=revenue&status=draft&trust=human-reviewed")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("valid status+trust = %d, want 200", resp.StatusCode)
	}
}

// A status OKF does not define is the producer's word (SPEC §5.4,
// decision 0163): stored and served as written, case included, askable
// by exactly that spelling — and never matched by status=stable, which
// is absence's reading alone.
func TestRESTIntegrationAStatusIsKeptAsWritten(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	typ := testdb.Unique(t, "rawstatus")
	retired, capital := typ+"/retired", typ+"/capital"
	removeEntries(t, srv, retired, capital)

	for id, status := range map[string]string{retired: "retired", capital: "Stable"} {
		doc := []byte("---\ntype: " + typ + "\nstatus: " + status + "\n---\n\nBody.\n")
		resp := putDoc(t, srv.URL, id, doc, true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("PUT %s with status %q = %d, want 201", id, status, resp.StatusCode)
		}
	}

	var v domain.View
	getJSON(t, srv.URL+"/api/v1/bundle/"+retired+".md", &v)
	if v.Summary.Status != "retired" {
		t.Errorf("summary status = %q, want the producer's %q", v.Summary.Status, "retired")
	}
	if doc := getText(t, srv.URL+"/api/v1/bundle/"+retired+".md"); !strings.Contains(doc, "status: retired\n") {
		t.Errorf("the document lost its status:\n%s", doc)
	}

	ids := func(q string) []string {
		var hits struct {
			Hits []domain.SearchHit `json:"hits"`
		}
		getJSON(t, srv.URL+"/api/v1/search?sort=verified_at&type="+typ+q, &hits)
		var out []string
		for _, h := range hits.Hits {
			out = append(out, h.ID)
		}
		return out
	}
	if got := ids("&status=retired"); len(got) != 1 || got[0] != retired {
		t.Errorf("status=retired = %v, want [%s]", got, retired)
	}
	if got := ids("&status=Stable"); len(got) != 1 || got[0] != capital {
		t.Errorf("status=Stable = %v, want [%s]", got, capital)
	}
	if got := ids("&status=stable"); len(got) != 0 {
		t.Errorf("status=stable matched %v: a value OKF does not define is not stable", got)
	}
	if got := ids("&status=draft"); len(got) != 0 {
		t.Errorf("status=draft matched %v: an unknown value is no longer read as draft", got)
	}
}

// OKF sets no line, length or character limit on a type either, so
// neither does ochakai (decision 0167): a block scalar keeps its lines, a
// quoted value its surrounding space, and a 300-byte one its every byte —
// through PUT, the document read back, the JSON view and the type=
// filter, which finds each by its percent-encoded spelling with case and
// surrounding space folded.
func TestRESTIntegrationAnyTypeOKFPermitsRoundTrips(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	base := testdb.Unique(t, "anytype")
	long := base + " " + strings.Repeat("x", 300)
	for _, tc := range []struct {
		name, line string // line is the frontmatter as written
		want       string
		asked      string // a spelling type= must find it by
	}{
		{"lines", "type: |\n  " + base + "\n  Contract\n", base + "\nContract\n", strings.ToUpper(base) + "\ncontract"},
		{"spaces", "type: \"  " + base + " Runbook \"\n", "  " + base + " Runbook ", base + " runbook"},
		{"long", "type: " + long + "\n", long, " " + long + "\n"},
	} {
		id := base + "/" + tc.name
		removeEntries(t, srv, id)
		doc := "---\n" + tc.line + "---\n\nBody.\n"
		resp := putDoc(t, srv.URL, id, []byte(doc), true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("PUT %s = %d, want 201", id, resp.StatusCode)
		}
		if got := getText(t, srv.URL+"/api/v1/bundle/"+id+".md"); !strings.Contains(got, tc.line) {
			t.Errorf("%s: the document lost its type line %q:\n%s", tc.name, tc.line, got)
		}
		var v domain.View
		getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &v)
		if string(v.Summary.Type) != tc.want {
			t.Errorf("%s: JSON type = %q, want %q", tc.name, v.Summary.Type, tc.want)
		}
		var hits struct {
			Hits []domain.SearchHit `json:"hits"`
		}
		getJSON(t, srv.URL+"/api/v1/search?prefix="+url.QueryEscape(base)+"&type="+url.QueryEscape(tc.asked), &hits)
		if len(hits.Hits) != 1 || hits.Hits[0].ID != id {
			t.Errorf("%s: type=%q matched %v, want [%s]", tc.name, tc.asked, hits.Hits, id)
		}
	}
	// A line break is part of the value: the type on one line is a
	// different type from the one spanning two.
	var hits struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?prefix="+url.QueryEscape(base)+"&type="+url.QueryEscape(base+" Contract"), &hits)
	if len(hits.Hits) != 0 {
		t.Errorf("type=%q matched %v: a line break is part of the type", base+" Contract", hits.Hits)
	}
}

// OKF sets no line, length or character limit on a status, so neither
// does ochakai (decision 0166): a block scalar keeps its lines, a quoted
// value its surrounding space, and a long one its every byte — through
// PUT, the document read back, the JSON view and the status= filter,
// which asks for each by its exact, percent-encoded spelling.
func TestRESTIntegrationAnyStatusOKFPermitsRoundTrips(t *testing.T) {
	srv, _ := newIntegrationServer(t)
	typ := testdb.Unique(t, "anystatus")
	long := strings.Repeat("x", 300)
	for _, tc := range []struct {
		name, line string // line is the frontmatter as written
		want       string
	}{
		{"lines", "status: |\n  in\n  review\n", "in\nreview\n"},
		{"spaces", "status: \"  retired  \"\n", "  retired  "},
		{"long", "status: " + long + "\n", long},
	} {
		id := typ + "/" + tc.name
		removeEntries(t, srv, id)
		doc := "---\ntype: " + typ + "\n" + tc.line + "---\n\nBody.\n"
		resp := putDoc(t, srv.URL, id, []byte(doc), true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("PUT %s = %d, want 201", id, resp.StatusCode)
		}
		if got := getText(t, srv.URL+"/api/v1/bundle/"+id+".md"); !strings.Contains(got, tc.line) {
			t.Errorf("%s: the document lost its status line %q:\n%s", tc.name, tc.line, got)
		}
		var v domain.View
		getJSON(t, srv.URL+"/api/v1/bundle/"+id+".md", &v)
		if string(v.Summary.Status) != tc.want {
			t.Errorf("%s: JSON status = %q, want %q", tc.name, v.Summary.Status, tc.want)
		}
		var hits struct {
			Hits []domain.SearchHit `json:"hits"`
		}
		getJSON(t, srv.URL+"/api/v1/search?type="+url.QueryEscape(typ)+"&status="+url.QueryEscape(tc.want), &hits)
		if len(hits.Hits) != 1 || hits.Hits[0].ID != id {
			t.Errorf("%s: status=%q matched %v, want [%s]", tc.name, tc.want, hits.Hits, id)
		}
	}
	// Spelled differently is a different value: the trimmed spelling of
	// a value written with spaces does not find it.
	var hits struct {
		Hits []domain.SearchHit `json:"hits"`
	}
	getJSON(t, srv.URL+"/api/v1/search?type="+url.QueryEscape(typ)+"&status=retired", &hits)
	if len(hits.Hits) != 0 {
		t.Errorf("status=retired matched %v: \"  retired  \" is a different value", hits.Hits)
	}
}

// reembed reads no body, so a body is refused rather than dropped:
// `{"limit": 10}` in the body used to run the default-sized pass — the
// body-shaped false green design doc 0064 §2 closed for query keys.
func TestRESTIntegrationReembedRefusesABody(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	resp, err := http.Post(srv.URL+"/api/v1/reembed", "application/json",
		strings.NewReader(`{"limit": 10}`))
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reembed with a body = %d, want 400", resp.StatusCode)
	}
	if !strings.Contains(e.Error, "no request body") {
		t.Errorf("error = %q, want it to say the operation takes no body", e.Error)
	}
}

// Neither fm.id nor fm.status_note is askable: SPEC v0.2 defines no
// top-level id and no status_note, and the filter vocabulary is OKF's, so
// both are refused the way any producer's extension key is (design doc
// 0064; 0136 §5.2). They are refused for the same reason but they are not
// the same kind of key any more — status_note is an envelope key ochakai
// writes into a bundle, and id is a producer's own, read into no field at
// all, since a concept's id is its path (SPEC §2).
func TestRESTIntegrationOchakaiOwnKeysAreNotAskable(t *testing.T) {
	srv, _ := newIntegrationServer(t)

	for _, q := range []string{
		"/api/v1/search?q=revenue&fm.id=metrics/revenue",
		"/api/v1/search?q=revenue&fm.status_note=stale",
	} {
		resp, err := http.Get(srv.URL + q)
		if err != nil {
			t.Fatal(err)
		}
		var e struct {
			Error string `json:"error"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", q, resp.StatusCode)
			continue
		}
		if !strings.Contains(e.Error, "OKF does not define") {
			t.Errorf("%s error = %q, want the OKF-vocabulary refusal", q, e.Error)
		}
	}
}
