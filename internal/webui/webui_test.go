package webui

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// What is left for Go now that the page is modules.
//
// The rules the modules can state themselves are stated in
// internal/webui/jstest, which runs them: `node --test` imports the pure
// ones — the renderer, the formatters, the document edits — and asserts
// on what they return rather than on how they are written. What stays
// here is what a module cannot check about itself: an invariant shared
// with Go (the type vocabulary), and the page-wide rules that are true
// only across several modules at once. Those are still read from the
// source, because there is nothing else to read them from.

// asset is one embedded file, by the path the browser asks for.
func asset(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(Files, name)
	if err != nil {
		t.Fatalf("%s is not embedded: %v", name, err)
	}
	return string(b)
}

// wholePage is every embedded file at once, for the guards that are about
// the page rather than about one module — "nowhere does this any more" is
// a claim about all of it.
func wholePage(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	if err := fs.WalkDir(Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		c, err := fs.ReadFile(Files, p)
		b.Write(c)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// The browser fetches what is embedded, so a module that exists in the
// tree and not in the binary is a blank panel at runtime and nothing at
// build time. Every import the modules name has to resolve to a file that
// shipped.
func TestEveryModuleThePageImportsIsEmbedded(t *testing.T) {
	index := asset(t, "index.html")
	if !strings.Contains(index, `<script type="module" src="js/main.js">`) {
		t.Error("index.html no longer boots js/main.js")
	}
	if !strings.Contains(index, `<link rel="stylesheet" href="app.css">`) {
		t.Error("index.html no longer links app.css")
	}
	imports := regexp.MustCompile(`from '([^']+)'`)
	seen := 0
	err := fs.WalkDir(Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".js") {
			return err
		}
		seen++
		src, err := fs.ReadFile(Files, p)
		if err != nil {
			return err
		}
		for _, m := range imports.FindAllStringSubmatch(string(src), -1) {
			target := path.Join(path.Dir(p), m[1])
			if _, err := fs.Stat(Files, target); err != nil {
				t.Errorf("%s imports %s, which is not embedded", p, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen < 10 {
		t.Errorf("only %d modules embedded; the split collapsed back into one file", seen)
	}
}

// The re-verification feed is the exit design doc 0025 §6 built for the
// review loop, and it was reachable only by opening the search filter
// bar and knowing which chip meant it. Both have their own routes now,
// and the review page links the queues; a rename that drops the routes
// would quietly hide the queues again.
func TestFeedsAreLinkableFromTheReviewLoop(t *testing.T) {
	page := wholePage(t)
	for _, want := range []string{
		"'reported-wrong'",          // the route the links point at
		"'verification-age'",        // its verification-age sibling
		"'#/search/reported-wrong'", // linked, not only routable
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not contain %s", want)
		}
	}
	// "Review" is the draft queue in the top nav; a chip labelled with the
	// same word for a different queue is the one naming collision here.
	if strings.Contains(page, ">needs review<") {
		t.Error("the failed-report chip is labelled \"needs review\" again, colliding with the Review tab")
	}
}

// A status change must not rebuild the entry from what the page holds.
// It did once, and it erased resource because the payload builder had not
// been taught about it — twice, in fact: design doc 0036 §4 records it
// vanishing from the detail view's status change, and again from the
// editor, which had no resource field at all.
//
// The page now holds strictly less than it did — the projection, not the
// entry (design doc 0043 §3.5) — so rebuilding would erase the citations,
// the contract and the body as well. The fix is that it rebuilds nothing:
// it reads the document, changes the status line, and writes it back.
func TestAStatusChangeEditsTheDocumentRatherThanRebuildingIt(t *testing.T) {
	page := wholePage(t)
	if !strings.Contains(page, "function withStatus(doc, status)") {
		t.Fatal("the status change no longer goes through a document edit")
	}
	body := section(t, page, "async function applyStatus(", "\n}")
	if !strings.Contains(body, "api(conceptURL(id))") {
		t.Error("applyStatus does not read the document first, so it cannot be editing one")
	}
	if !strings.Contains(body, "withStatus(") {
		t.Error("applyStatus does not use withStatus")
	}
	// The old failure mode, in the form it would come back.
	if strings.Contains(page, "function toDocument(") || strings.Contains(page, "const WRITABLE") {
		t.Error("the page rebuilds a document from fields again; a projection cannot be rebuilt into an entry")
	}
	// A document that names no status has to gain one. The server does
	// not write a status its writer left out (design doc 0046 §3.9), and
	// the document a read hands back is the one that was written (§2.2) —
	// so a replace-only edit would report success and change nothing.
	// The append path lives in withFrontmatterKey, which the type
	// dropdown shares; a second copy is what this guard exists to stop.
	fn := section(t, page, "function withStatus(doc, status)", "\n}")
	if !strings.Contains(fn, "withFrontmatterKey(doc, 'status', status)") {
		t.Errorf("withStatus no longer goes through the shared line edit:\n%s", fn)
	}
	shared := section(t, page, "function withFrontmatterKey(doc, key, value)", "\n}")
	if !strings.Contains(shared, "doc.match(") {
		t.Error("withFrontmatterKey only replaces a line; a document that names no such key would come back unchanged")
	}
}

// "Stale" already meant two different things on this page — the
// verification-age feed and a draft nobody searches for — before
// stale_after made a third (design doc 0037). The feed variable was
// renamed to match its own label; reintroducing the old name would put
// two unrelated queues behind one word again.
func TestFeedNamesDoNotCollideOnStale(t *testing.T) {
	page := wholePage(t)
	if strings.Contains(page, "staleFeed") {
		t.Error("staleFeed is back; the verification-age feed is ageFeed, and stale_after's is a queue of the review page")
	}
	for _, want := range []string{"ageFeed", "'stale_after'"} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not contain %s", want)
		}
	}
	// The feeds are listing modes, so each must be reachable by its
	// own route — the filter bar was once the only way in (0025 §6).
	for _, route := range []string{"'verification-age'", "'reported-wrong'", "'stale'", "'cites'"} {
		if !strings.Contains(page, route) {
			t.Errorf("route %s is gone", route)
		}
	}
}

// The stale feed is the one queue verifying does not empty: the date is
// the writer's declaration, so it clears by editing (design doc 0037
// §2.2). A reviewer who does not know that will verify entries and watch
// the queue stay full, so the page has to say it.
func TestStaleFeedSaysVerifyingDoesNotClearIt(t *testing.T) {
	page := wholePage(t)
	// The page is Japanese (G5), so the sentence is checked in the
	// language a reader meets it in. The exact words are pinned because a
	// substring is all a Go test can hold; when the copy is reworded, this
	// moves with it. The wording rules themselves live in CONTRIBUTING.md
	// ("The web UI's Japanese") and are checked by jstest/copy.test.js.
	if !strings.Contains(page, "<strong>再検証しても一覧から消えません。</strong>") {
		t.Error("the stale feed banner no longer explains that verifying does not empty it")
	}
}

// The page carries its own copy of the type vocabulary, because it is a
// static asset with no build step to interpolate domain.Types into. There
// is exactly one copy — KNOWN_TYPES, which every list in the page
// derives from. It used to be two, and they drifted: when
// Attested Computation joined the vocabulary the icons gained it and the
// new-entry form's hint did not, and neither noticed. The second copy
// went with the form itself (design doc 0044); this guards the one that
// is left, in the direction that fails silently — a retired type would
// otherwise go on being recommended by the UI forever (design doc 0038
// §4.4).
func TestTypeVocabularyMatchesDomain(t *testing.T) {
	page := asset(t, "js/vocab.js")
	icons := section(t, page, "export const KNOWN_TYPES = [", "];")
	for _, ty := range domain.Types {
		if !strings.Contains(icons, "'"+string(ty)+"'") {
			t.Errorf("KNOWN_TYPES does not list %q", ty)
		}
	}
	for _, retired := range []string{"Semantic Model", "Golden Query", "Playbook", "API Endpoint"} {
		if strings.Contains(icons, retired) {
			t.Errorf("the page still offers %q, retired by design doc 0038 or 0063", retired)
		}
	}
}

// A grant names a principal the ledger can spell (design doc 0109 §2),
// and the page checks the spelling before it sends one. A page that
// accepted a kind the server does not know turns a typo into a 400 the
// operator has to read backwards from — on the one document where a
// silently wrong row is a boundary that is not there.
func TestPrincipalSpellingMatchesDomain(t *testing.T) {
	policy := asset(t, "js/policy.js")
	kinds := section(t, policy, "export const ACTOR_KINDS = [", "]")
	for _, kind := range []string{domain.ActorHuman, domain.ActorProcess} {
		if !strings.Contains(kinds, "'"+kind+"'") {
			t.Errorf("policy.js does not accept the actor kind %q: %s", kind, kinds)
		}
	}
	if n := strings.Count(kinds, "'") / 2; n != 2 {
		t.Errorf("policy.js names %d actor kinds and domain has 2: %s", n, kinds)
	}
	if want := "ANY_PRINCIPAL = '" + domain.AnyPrincipal + "'"; !strings.Contains(policy, want) {
		t.Errorf("the wildcard the page sends is not the one the server matches on (%s)", want)
	}
}

// Reading the access policy is an administrator's operation, so the tab
// that leads to it is absent until the server has answered for this
// caller — the same rule as a write affordance on a read-only
// deployment, and for the same reason: a control that can only ever 403
// is a lie.
//
// The CSS rule is half of it. `.topnav a` sets a display, which beats
// the [hidden] attribute's own, so without the rule below the tab ships
// visible to everybody it is meant to be hidden from and nothing here
// looks wrong.
func TestTheAccessTabWaitsForTheServerToAnswer(t *testing.T) {
	if tag := section(t, asset(t, "index.html"), `id="nav-access"`, ">"); !strings.Contains(tag, "hidden") {
		t.Errorf("the access tab ships visible: %s", tag)
	}
	if !strings.Contains(asset(t, "app.css"), "[hidden] { display: none !important; }") {
		t.Error("nothing hides a hidden tab; .topnav a sets a display, which the attribute alone does not beat")
	}
	body := section(t, asset(t, "js/views/access.js"), "export async function markAccessTab", "\n}")
	shown := strings.Index(body, "hidden = false")
	asked := strings.Index(body, "await api('/api/v1/access')")
	if shown < 0 || asked < 0 || asked > shown {
		t.Errorf("the tab is not shown by the server's answer to a policy read:\n%s", body)
	}
}

// Once a policy exists the archive of the whole bundle is an
// administrator's (design doc 0134), so the home page's export link is
// another control that can only ever 403 for most callers. It is offered
// where both halves of the server's answer allow it: the policy read
// succeeded, and the statistics name no scope.
func TestTheBundleExportWaitsForTheServerToAnswer(t *testing.T) {
	dir := asset(t, "js/views/dir.js")
	link := indexOf(t, dir, `id="home-export"`)
	if item := dir[strings.LastIndex(dir[:link], "<a"):link]; !strings.Contains(item, "archive-only") {
		t.Errorf("the export link ships to every caller: %s", item)
	}
	css := asset(t, "app.css")
	for _, rule := range []string{
		"body:not(.reads-policy) .archive-only",
		"body:not(.reads-whole-bundle) .archive-only",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("app.css does not hide the export link without %q", rule)
		}
	}
	access := section(t, asset(t, "js/views/access.js"), "export async function markAccessTab", "\n}")
	if !strings.Contains(access, "classList.add('reads-policy')") {
		t.Errorf("a successful policy read does not mark the page:\n%s", access)
	}
	if !strings.Contains(asset(t, "js/api.js"), "classList.toggle('reads-whole-bundle', !s.scope)") {
		t.Error("the statistics' scope does not mark the page")
	}
}

// A deployment with no bucket stores markdown concepts only (design doc
// 0075 §1), so every way of adding a file on it can only be refused —
// the same lie as a write affordance on a read-only deployment, and
// hidden the same way (design doc 0131). Three parts have to line up or
// the button ships visible to a deployment that will refuse it: the page
// has to learn the answer, the class has to land on <body>, and the CSS
// has to act on it.
func TestTheUploadIsHiddenWhereFilesAreUnsupported(t *testing.T) {
	detail := asset(t, "js/views/detail.js")
	for _, aff := range []struct{ what, marker string }{
		{"the file picker", `id="att-file"`},
		{"the upload button", `id="att-upload"`},
	} {
		if !strings.Contains(section(t, detail, `<div class="toolbar write-only files-only"`, "</div>"), aff.marker) {
			t.Errorf("%s is not inside a toolbar that hides where files are unsupported", aff.what)
		}
	}
	// The one sentence that replaces them says which deployment this is.
	// Without it the tab reads "no files here" on a base that can never
	// have any, which is the confusion this record is about.
	if !strings.Contains(detail, `class="empty files-off"`) {
		t.Error("nothing says why the upload is gone, so the tab reads as an entry with no files")
	}
	css := asset(t, "app.css")
	for _, rule := range []string{
		"body.no-files .files-only { display: none !important; }",
		".files-off { display: none; }",
		"body.no-files .files-off { display: block; }",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("the stylesheet does not carry %q, so the class on <body> does nothing", rule)
		}
	}
	// Absent is not "off": a server that predates the field says nothing,
	// and reading that as unsupported would hide a working upload on
	// every deployment older than this.
	body := section(t, asset(t, "js/api.js"), "function markCapabilities", "\n}")
	if !strings.Contains(body, "files.enabled !== false") {
		t.Errorf("the page does not tell an absent answer from a deployment that cannot take files:\n%s", body)
	}
	if !strings.Contains(body, "classList.add('no-files')") {
		t.Errorf("nothing marks the page, so the CSS above never applies:\n%s", body)
	}
	// The variable that would turn files on is the server's to send or
	// withhold. A page that decided this for itself would be deciding
	// who is an administrator, which it cannot know (design doc 0130 §1).
	// It is drawn on the files tab — where the refusal is met — not as a
	// page-wide banner.
	if !strings.Contains(body, "FILES_VARIABLE = files.variable") {
		t.Errorf("the page no longer keeps the variable the server sent for the files tab to draw:\n%s", body)
	}
	if !strings.Contains(detail, "FILES_VARIABLE") {
		t.Error("the files tab no longer tells an administrator which variable turns files on")
	}
}

// The editor's type dropdown shipped inert from v0.16.0 to v0.19.1: the
// reseed was gated on the form's dirty flag, and a <select> fires `input`
// before its `change`, so the flag the select itself raised was always up
// by the time the handler read it. Picking a type did nothing, silently,
// on the one control that tells a writer an Attested Computation needs a
// runtime before the server's 400 does.
//
// What the gate has to ask is whether the document is still the one the
// dropdown seeded — that is the question the flag was standing in for.
// The control moved into the frontmatter form (design doc 0130) and the
// question did not.
func TestTheTypeFieldAsksTheDocumentNotTheDirtyFlag(t *testing.T) {
	page := asset(t, "js/views/editor.js")
	body := section(t, page, "if (field.key === 'type'", "\n      return;")
	if strings.Contains(body, "dirty &&") || strings.Contains(body, "&& dirty") {
		t.Errorf("the type change is gated on the form's dirty flag again, which the control's own `input` raises before this runs:\n%s", body)
	}
	if !strings.Contains(body, "docEl.value === seeded") {
		t.Errorf("the type change no longer asks whether the document is the one it seeded:\n%s", body)
	}
	// And a type the writer has already written under still carries the
	// key its type is refused without, rather than reseeding over them.
	if !strings.Contains(page, "TYPE_REQUIRED[el.value]") {
		t.Errorf("a type change no longer carries the keys the new type is refused without:\n%s", page)
	}
}

// The two panes are one document (design doc 0130): the fields are drawn
// from the server's read of the textarea, and a field edit goes back
// through the same face and lands in that text. What must never appear
// here is the page reading or writing YAML itself — that is the parser
// design doc 0130 §3.1 refused, whose failure mode is a form that drops a
// producer's key without saying so.
func TestTheEditorsFieldsGoThroughTheServersFace(t *testing.T) {
	page := asset(t, "js/views/editor.js")
	for _, want := range []string{
		"api('/api/v1/frontmatter'",  // both directions go through it
		"body.set",                   // a field edit is a set
		"body.unset",                 // and a cleared field removes the key
		"docEl.value = out.document", // what comes back is what is saved
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the editor no longer does %q", want)
		}
	}
	// The save is still the document in the textarea, unchanged by any of
	// this: the form is a way of writing it, not a second thing to store.
	if !strings.Contains(page, "method: 'PUT', doc: document_") {
		t.Errorf("the editor no longer saves the document the textarea holds:\n%s", page)
	}
	// The keys the form has no editor for are named rather than hidden.
	// That is what makes "the form is the document" true for a writer
	// holding a producer's own key (OKF SPEC §4.1).
	if !strings.Contains(page, "otherKeys(keys)") {
		t.Errorf("the editor no longer says which keys it is keeping untouched:\n%s", page)
	}
}

// A read-only deployment must not offer a control that can only ever 403:
// a button that is pressed and always fails is a lie (design doc 0040
// §2.3). The whole mechanism on this page is one CSS rule — a write
// affordance is hidden exactly when the class `write-only` reaches it, on
// the control itself or on a container.
//
// The tree's per-directory ＋ shipped visible on a read-only deployment
// because it carried the class in a *second* class attribute: HTML keeps
// the first `class` and drops the rest, so the rule never matched. Nothing
// failed, because nothing on this page was checked for read-only at all.
// This is that check: every affordance below writes through /api/v1, so
// every one of them has to be gated.
func TestWriteAffordancesAreHiddenOnAReadOnlyDeployment(t *testing.T) {
	page := wholePage(t)
	// The rule and the state that drives it. Renaming either without
	// renaming the class everywhere would unhide the lot.
	for _, want := range []string{
		"body.read-only .write-only { display: none !important; }",
		"Ochakai-Read-Only",
		"classList.toggle('read-only', on)",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the read-only mechanism is gone: %q", want)
		}
	}

	// Controls that carry the class themselves. Every link into the editor
	// counts: the sidebar ＋, the tree's per-directory ＋, the one in the
	// bar of the home page and of a directory, the search view's, and the
	// one on the page for a concept that does not exist ("ここに作成").
	if n := strings.Count(page, `href="#/new`); n != 5 {
		t.Errorf("the page has %d literal links to the editor, not the 5 this guard knows; gate the new one and update the count", n)
	}
	for _, i := range indexesOf(page, `href="#/new`) {
		if _, tag := tagAt(t, page, i); !hidesOnReadOnly(tag) {
			t.Errorf("a link to the editor is not hidden on a read-only deployment:\n%s", tag)
		}
	}
	for _, aff := range []struct{ what, marker string }{
		{"the status picker on an entry", `id="act-status"`},
		{"Remove on a file", "data-remove-file="},
		{"the editor's save button", `type="submit"`},
		// The whole access editor, container and all: a read-only
		// deployment refuses a policy write like any other (design doc
		// 0109 §5), and a boundary is the one thing whose editor must
		// not look available where it is frozen.
		{"the access policy editor", `id="access-edit"`},
	} {
		if _, tag := tagAt(t, page, indexOf(t, page, aff.marker)); !hidesOnReadOnly(tag) {
			t.Errorf("%s is not hidden on a read-only deployment:\n%s", aff.what, tag)
		}
	}

	// Controls gated by the container they sit in. Each marker must occur
	// once, so a second copy added somewhere ungated fails here rather
	// than shipping visible.
	const menu = `<div class="menu-acts write-only">`
	for _, aff := range []struct{ what, marker, open, close string }{
		{"adding a file", `id="att-upload"`, `<div class="toolbar write-only files-only"`, "</div>"},
		{"Verify…", `data-do="verify"`, menu, "</div>"},
		{"Reject…", `data-do="reject"`, menu, "</div>"},
		{"Move…", `data-do="move"`, menu, "</div>"},
		{"Delete…", `data-do="delete"`, menu, "</div>"},
	} {
		if n := strings.Count(page, aff.marker); n != 1 {
			t.Errorf("%s appears %d times; every copy needs gating, so this guard needs updating", aff.what, n)
			continue
		}
		if !strings.Contains(section(t, page, aff.open, aff.close), aff.marker) {
			t.Errorf("%s is no longer inside a container that hides it on a read-only deployment", aff.what)
		}
	}

	// The link to the editor and the rulings the standing line offers are
	// written by one helper each, and every call to a helper must sit
	// inside a container that hides on a read-only deployment.
	for _, h := range []struct {
		what, marker string
		written      int
		call         string
		calls        []string
	}{
		{"Edit", `href="#/edit/`, 1, "editLink(", []string{
			`<span class="write-only">${editLink(`, "if (act === 'edit') return editLink(",
		}},
		{"the standing line's acts", "data-do=\"${act}\"", 1, "writeActs(", []string{
			`<span class="standing-acts write-only">${writeActs(`,
		}},
	} {
		if n := strings.Count(page, h.marker); n != h.written {
			t.Errorf("%s is written %d times; every copy needs gating, so this guard needs updating", h.what, n)
		}
		for _, c := range h.calls {
			if strings.Count(page, c) != 1 {
				t.Errorf("%s is not drawn once by %q", h.what, c)
			}
		}
		if n := strings.Count(page, h.call); n != len(h.calls)+1 {
			t.Errorf("%s appears %d times, not its definition and the calls above; a call anywhere else would not be hidden", h.call, n)
		}
	}
	// The review page's acts are drawn once, in the bar under the text.
	for id, open := range map[string]string{
		"rule-verify": `<div class="review-acts write-only">`,
		"rule-reject": `<div class="review-acts write-only">`,
		"rule-edit":   `<div class="review-acts write-only">`,
		"reject-send": `<div class="review-reject write-only"`,
	} {
		marker := `id="` + id + `"`
		if n := strings.Count(page, marker); n != 1 {
			t.Errorf("%s appears %d times; every copy needs gating, so this guard needs updating", marker, n)
			continue
		}
		if !strings.Contains(section(t, page, open, "\n    </div>"), marker) {
			t.Errorf("%s is no longer inside a container that hides it on a read-only deployment", marker)
		}
	}
	// The review page's rows carry no ruling at all: a ruling is made where
	// the body is read.
	if strings.Contains(page, `data-act="verify"`) || strings.Contains(page, `data-act="reject"`) {
		t.Error("a ruling button is on the review page's rows")
	}

	// Drag-to-move is a write affordance with no button: dropping an entry
	// on a directory calls moveEntry, which can only 403 here. The rendered
	// attribute stops the gesture being offered; the handler is what makes
	// it impossible.
	if !strings.Contains(page, `draggable="${READ_ONLY ? 'false' : 'true'}"`) {
		t.Error("tree entries are draggable unconditionally, so a read-only deployment still invites a move")
	}
	if drag := section(t, page, "tree.addEventListener('dragstart'", "\n  });"); !strings.Contains(drag, "if (READ_ONLY)") {
		t.Errorf("the dragstart handler does not check READ_ONLY, so a drag-to-move can still start:\n%s", drag)
	}
}

// The ＋ above was hidden in review and still shipped visible, because the
// class it was given was the second `class` attribute on the tag and the
// browser had already taken the first. Nothing about that reads as wrong
// in a diff, and it silences any guard written in terms of the class.
func TestNoTagDeclaresClassTwice(t *testing.T) {
	page := wholePage(t)
	seen := map[int]bool{}
	for _, i := range indexesOf(page, "class=") {
		start, tag := tagAt(t, page, i)
		if seen[start] {
			continue
		}
		seen[start] = true
		if n := strings.Count(tag, "class="); n > 1 {
			t.Errorf("this tag declares class %d times; the browser keeps the first and drops the rest:\n%s", n, tag)
		}
	}
}

// hidesOnReadOnly reports whether a tag carries write-only in the class
// the browser actually applies — the first class attribute, since a
// second one is dropped rather than merged.
func hidesOnReadOnly(tag string) bool {
	_, after, ok := strings.Cut(tag, "class=")
	if !ok {
		return false
	}
	rest := after
	if rest == "" || (rest[0] != '"' && rest[0] != '\'') {
		return false
	}
	end := strings.IndexByte(rest[1:], rest[0])
	if end < 0 {
		return false
	}
	return slices.Contains(strings.Fields(rest[1:1+end]), "write-only")
}

// tagAt returns the tag enclosing offset i — from the "<" that opens it to
// the ">" that closes it — with the offset it starts at.
func tagAt(t *testing.T, page string, i int) (int, string) {
	t.Helper()
	start := strings.LastIndex(page[:i], "<")
	end := strings.Index(page[i:], ">")
	if start < 0 || end < 0 {
		t.Fatalf("no tag encloses offset %d", i)
	}
	return start, page[start : i+end+1]
}

// indexOf finds the first marker, naming it when it is gone.
func indexOf(t *testing.T, page, marker string) int {
	t.Helper()
	i := strings.Index(page, marker)
	if i < 0 {
		t.Fatalf("%q is gone from the page; the guard needs updating", marker)
	}
	return i
}

func indexesOf(page, marker string) []int {
	var out []int
	for i := 0; ; {
		j := strings.Index(page[i:], marker)
		if j < 0 {
			return out
		}
		out = append(out, i+j)
		i += j + len(marker)
	}
}

// section returns the text between the first open and the next close, so a
// guard reads one construct rather than the whole page.
func section(t *testing.T, page, open, close string) string {
	t.Helper()
	i := strings.Index(page, open)
	if i < 0 {
		t.Fatalf("%q is gone from the page; the guard needs updating", open)
	}
	rest := page[i:]
	end := strings.Index(rest, close)
	if end < 0 {
		t.Fatalf("%q never closes with %q", open, close)
	}
	return rest[:end]
}

// A description keeps its line structure through the store — OKF writes
// a multi-line one as a `description: |-` block — and the page used to
// drop that on the floor, putting the text in an element where HTML
// collapses every newline into a space. A description written as
// several lines, or opening with a heading, arrived as one run-on line.
// Every place that shows one now goes through the same renderer the
// body does, so the guard is that no call site escapes the text into an
// element by hand again.
func TestADescriptionIsRenderedAsTheMarkdownItIs(t *testing.T) {
	page := wholePage(t)
	body := section(t, page, "function descHTML(", "\n}")
	if !strings.Contains(body, "md(text)") {
		t.Errorf("descHTML no longer renders the description as markdown:\n%s", body)
	}
	// The old failure mode, in the form it would come back.
	for _, gone := range []string{"esc(h.description)", "esc(entry.description)"} {
		if strings.Contains(page, gone) {
			t.Errorf("a description is escaped into an element again (%s), so its line breaks are lost", gone)
		}
	}
	if n := len(indexesOf(page, "descHTML(")); n < 4 {
		t.Errorf("only %d descHTML references; a place that shows a description stopped using it", n)
	}
}

// The loop strip is the human side of design doc 0069 §5: the
// instance's numbers are drawn one step from the review page, where the
// person who runs the loop already is.
//
// The one thing it must not do is draw a deployment that keeps no
// questions as one that was asked none — "0 searches found nothing" is
// the opposite of the truth, and it is the reading a reader would take
// from a zero.
func TestLoopStatsDistinguishNotRecordedFromZero(t *testing.T) {
	page := asset(t, "js/views/stats.js")
	if !strings.Contains(page, "/api/v1/stats") {
		t.Fatal("the usage page no longer reads the instance stats")
	}
	body := section(t, page, "async function loadLoopStats(", "\n}")
	if !strings.Contains(body, "misses?.recording") {
		t.Errorf("the loop strip draws misses without asking whether they are recorded:\n%s", body)
	}
}

// The page must branch on the error code, never on the sentence beside
// it. The compatibility policy says the sentence may be reworded in any
// release, and this page proved the point: it decided whether to offer
// "view the existing concept" by matching /already exists/, against a
// message the server has since rewritten twice — once to name what holds
// the id and what to do about it.
//
// Two invariants, and they fail for different reasons. The first is that
// api() hands the code up at all: an error object that drops it leaves
// prose as the only thing to read, which is how the regex got there. The
// second is that every code the page names is one the product can
// actually say — a branch on a code with a typo in it is a branch that
// never runs, and nothing else would notice.
func TestThePageBranchesOnErrorCodesRatherThanProse(t *testing.T) {
	page := wholePage(t)

	body := section(t, page, "async function api(", "\n}")
	if !strings.Contains(body, "err.code = code") {
		t.Errorf("api() no longer carries the error code up to its caller:\n%s", body)
	}

	// Reading a code the product cannot say is a branch that never runs.
	codes := 0
	for _, i := range indexesOf(page, ".code === '") {
		rest := page[i+len(".code === '"):]
		end := strings.IndexByte(rest, '\'')
		if end < 0 {
			t.Fatalf("unterminated code literal at offset %d", i)
		}
		codes++
		if got := rest[:end]; !domain.ValidErrorCode(got) {
			t.Errorf("the page branches on error code %q, which is not one of %v",
				got, domain.ErrorCodes)
		}
	}
	if codes == 0 {
		t.Error("no branch reads an error code; the page went back to reading prose")
	}

	// The shapes prose-matching comes back in.
	for _, gone := range []string{
		".test(e.message)", ".test(err.message)",
		"e.message.includes(", "err.message.includes(",
		"e.message.match(", "err.message.match(",
	} {
		if strings.Contains(page, gone) {
			t.Errorf("the page decides something by matching an error sentence (%s); "+
				"the sentence may be reworded in any release, the code may not", gone)
		}
	}
}

// A save from this page is conditional on the version it was opened at.
//
// It was not, and that is the failure this guards: the form PUT the
// document with no precondition, so two curators on the same concept —
// or one who left a tab open over lunch — silently produced one winner
// and lost the other's prose. The REST API has had If-Match since design
// doc 0030 and the CLI sends it; the web UI was the one client that did
// not, on the surface this product says only a person can operate.
//
// The version is the ETag the server sent, carried up by api(). Not the
// content hash rebuilt from the body — that field is on the wire, but a
// page that reassembled the validator out of it would be a second
// opinion about quoting that nothing checks.
func TestTheEditorSavesAgainstTheVersionItOpened(t *testing.T) {
	// Two modules: the call shape carries the validator, the editor uses it.
	body := section(t, asset(t, "js/api.js"), "async function api(", "\n}")
	if !strings.Contains(body, "If-Match") {
		t.Errorf("api() cannot send a precondition:\n%s", body)
	}

	if !strings.Contains(body, "Object.defineProperty(data, 'etag'") {
		t.Errorf("api() drops the version each read saw:\n%s", body)
	}

	page := asset(t, "js/views/editor.js")
	editor := section(t, page, "async function viewEditor(", "\n}")
	if !strings.Contains(editor, "v.etag") {
		t.Error("the editor does not read the version it is editing against")
	}

	// The save call itself. Reading the hash and never sending it would
	// pass the two checks above and change nothing.
	if !strings.Contains(page, "ifMatch: version") {
		t.Error("the save does not carry the version the editor read")
	}

	// And the refusal is told apart by its code, not by the server's
	// sentence — 412 answers two conditions here, and the other one
	// (already_exists, on create) wants a different message.
	if !strings.Contains(page, "e.code === 'precondition_failed'") {
		t.Error("a save refused by the precondition is not distinguished from any other failure")
	}
}

// "Is the version shown anywhere in the UI?" had no answer: the server
// prints it in prose at `/`, which is the one page this UI never shows,
// and the topbar said only what the product is called. It travels on
// stats for the postures' reason (design doc 0087 §4) and is drawn
// beside the brand.
//
// There are two builds and the topbar says so. `ochakai serve` does not
// serve this page (design doc 0130 §0.1), so the process that handed the
// browser these files is never the process answering /api/v1, and
// `webui_image_tag` exists so an operator can put the two on different
// versions on purpose — which is the state the operating guide's first
// upgrade trap is about, and the one a version in the topbar is read to
// diagnose. Showing only the server's answer there names the half that
// `ochakai whoami`, `GET /` and the startup log already answer, and
// leaves the half nothing in the browser could reach.
//
// The shape, and the last two are the point: one number while they
// agree, both named the moment they do not, and neither side ever
// guessed at — a server too old to carry the field and a page opened as
// a plain file each go unnamed rather than assumed.
func TestTheTopbarNamesBothBuildsWhenTheyDisagree(t *testing.T) {
	index := asset(t, "index.html")
	if !strings.Contains(index, `<span class="ver" id="ver"`) {
		t.Error("the topbar has nowhere to put the version")
	}
	if !strings.Contains(section(t, index, `<span class="ver"`, ">"), "hidden") {
		t.Error("the version element ships visible, so an empty one shows before any answer arrives")
	}
	// The serving build's half reaches the page as a stamped meta, not as
	// a value baked in here: these bytes are the same in both builds, and
	// what is being asked is which binary is running.
	meta := section(t, index, `<meta name="ochakai-ui-version"`, ">")
	if !strings.Contains(meta, `content="__OCHAKAI_UI_VERSION__"`) {
		t.Errorf("the page carries no room for the build serving it, or a version baked in instead of a token:\n%s", meta)
	}
	body := section(t, asset(t, "js/api.js"), "function markVersion", "\n}")
	if !strings.Contains(body, "if (!page && !server) return;") {
		t.Errorf("a side too old to say is not told from one that answered:\n%s", body)
	}
	if !strings.Contains(body, "page !== server") {
		t.Errorf("the two builds are never compared, so a mismatch shows as one number:\n%s", body)
	}
	if !strings.Contains(body, "UI ${page} / API ${server}") {
		t.Errorf("a mismatch does not name which build is which:\n%s", body)
	}
	if !strings.Contains(body, "textContent") || strings.Contains(body, "innerHTML") {
		t.Errorf("the version is not written as text, so a server's answer reaches the page as markup:\n%s", body)
	}
	// The token is what a page served by something that is not one of the
	// two commands still carries. Read as a version it would put
	// "__OCHAKAI_UI_VERSION__" in the topbar and, worse, claim a mismatch.
	servedBy := section(t, asset(t, "js/api.js"), "function servedBy", "\n}")
	if !strings.Contains(servedBy, "UI_VERSION_TOKEN") {
		t.Errorf("an un-stamped page reads its own placeholder as a version:\n%s", servedBy)
	}
	if !strings.Contains(section(t, asset(t, "js/api.js"), "export async function markPosture", "\n}"), "markVersion(s.version)") {
		t.Error("nothing reads the version out of the stats answer the page already asks for")
	}
	css := asset(t, "app.css")
	if !strings.Contains(css, ".ver {") {
		t.Error("the stylesheet does not carry the .ver rule, so the version is drawn as body text")
	}
	if !strings.Contains(css, ".ver.differs") {
		t.Error("a mismatch is drawn as quietly as agreement, which is the one time it is not scenery")
	}
}

// The page is served under style-src 'self' (cmd/ochakai's
// contentSecurityPolicy), which refuses a style attribute and a <style>
// element wherever one appears — in index.html, and in every template a
// view writes with innerHTML. The browser smoke would see the refusal
// as a console error, but only on the routes it walks; this reads all of
// them. A rule belongs in app.css, and a value script computes goes
// through element.style, which the policy does not govern.
func TestNoInlineStyle(t *testing.T) {
	inline := regexp.MustCompile(`(?i)\sstyle\s*=\s*["'$\x60]|<style[\s>]`)
	if err := fs.WalkDir(Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".css") {
			return err
		}
		c, err := fs.ReadFile(Files, p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(c), "\n") {
			if inline.MatchString(line) {
				t.Errorf("%s:%d writes an inline style, which the page's policy refuses:\n%s", p, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
