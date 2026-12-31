// Plumbing shared by the two web-UI commands, `ochakai ui` and
// `ochakai serve-ui` (design doc 0006). They stay separate commands so
// neither can drift into the other's threat model; what they share is
// the page layout and the rule that no inbound credential ever reaches
// the upstream.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"

	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/webui"
)

// webUIMux serves the embedded page and its modules at /, and routes
// /api/v1 and /mcp through proxy. Callers add their own extras
// (serve-ui's /health, ui's query routes) and wrapping (ui's
// loopbackHostGuard). facts is what the page is told in its own markup.
//
// The two API patterns are more specific than "/", so they win the
// ServeMux match however the page's own asset paths are spelled.
func webUIMux(proxy http.Handler, facts pageFacts) *http.ServeMux {
	mux := http.NewServeMux()
	// No method on the catch-all: "GET /" and "/api/v1/" are ambiguous to
	// ServeMux — one is more specific in its method and the other in its
	// path — and it says so by panicking at registration. The method
	// check moves inside the handler instead.
	mux.Handle("/", assets(webui.Files, facts))
	mux.Handle("/api/v1/", proxy)
	mux.Handle("/mcp", proxy)
	return mux
}

// crossOriginGuard refuses a write a browser says came from another
// site, and is the one rule both web-UI commands share for the same
// reason: a browser reaches ochakai only through one of them, and only
// there does an ambient credential exist for a foreign page to spend
// (design doc 0126).
//
// The check is the standard library's. It reads Sec-Fetch-Site, which
// every browser has sent since 2023, and falls back to comparing the
// Origin header's host with the Host header. What it does *not* do is
// what makes it free here: a request carrying neither header is allowed,
// so the CLI, an agent over MCP and curl are untouched — nothing to
// send, nothing to configure, and no token to keep. GET, HEAD and
// OPTIONS are always allowed, which is what leaves serve-ui's /health
// where design doc 0006 put it.
//
// It is not enough on its own for `ochakai ui`, and loopbackHostGuard is
// why: a page at attacker.example pointed at 127.0.0.1 sends a Host and
// an Origin that agree with each other, so this check passes it. The
// rebinding guard is what does not.
func crossOriginGuard(next http.Handler) http.Handler {
	return http.NewCrossOriginProtection().Handler(next)
}

// assets serves the embedded UI, read-only and revalidatable.
//
// The ETag is there because the page is a page plus a stylesheet plus
// eighteen modules now: an embedded file carries no modification time, so
// without a validator the browser has nothing to revalidate against and
// every load re-downloads all twenty in full.
//
// no-cache, not no-store and not a max-age: the browser keeps its copy
// and asks whether it is still good, so the steady state costs twenty
// 304s and an upgrade is picked up on the first load after it. A max-age
// would serve a module out of cache against an API that has moved on,
// which is the one failure this page cannot show anybody.
func assets(files fs.FS, facts pageFacts) http.Handler {
	srv := http.FileServerFS(files)
	page := sync.OnceValue(func() []byte { return indexPageFor(resolveVersion(), facts) })
	pageTag := sync.OnceValue(func() string {
		sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%+v", assetTag(), facts))
		return `"` + hex.EncodeToString(sum[:16]) + `"`
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("ETag", assetTag())
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// The page is the one asset not served exactly as it is embedded:
		// it carries the version of the build serving it. Only "/" —
		// FileServerFS redirects /index.html here, so there is one URL
		// for the page and the un-stamped bytes are never reachable.
		//
		// ServeContent rather than a Write: it does the If-None-Match
		// check against the ETag already set above, which is what keeps
		// this page as revalidatable as the twenty files beside it. Its
		// tag carries the facts as well, which can differ between two
		// starts of the same build.
		if r.URL.Path == "/" && page() != nil {
			w.Header().Set("ETag", pageTag())
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(page()))
			return
		}
		srv.ServeHTTP(w, r)
	})
}

// uiVersionToken is where index.html keeps room for the version of the
// build serving it. A token replaced at serve time rather than a value
// baked in at build time, because the two answers differ in exactly the
// case somebody looks this up: `ochakai serve` does not serve the page
// (design doc 0130 §0.1), so the build behind /api/v1 is always a
// different process, and `webui_image_tag` exists so an operator can
// deliberately put the two on different versions for one apply. Baking
// it in would be right for the tag and wrong for the deployment.
const uiVersionToken = "__OCHAKAI_UI_VERSION__"

// runsQueriesToken is where index.html says whether the proxy in front
// runs a query the agent proposed (uiquery.go). "proxy" where it does;
// empty where the page signs the person in itself. A token replaced at
// serve time for the reason the version is: the same embedded page is
// served by both commands.
const runsQueriesToken = "__OCHAKAI_RUNS_QUERIES__"

// billingProjectToken is where index.html holds the project gcloud is set
// to, which the page offers to bill a query to where the operator named
// none.
const billingProjectToken = "__OCHAKAI_BILLING_PROJECT__"

// pageFacts is what the command serving the page knows and the page cannot
// find out: whether the proxy runs queries, and the project to offer.
type pageFacts struct {
	runsQueries    bool
	billingProject string
}

// indexPageFor is the page with those tokens replaced. Escaped on the way
// in: they land in attributes, and while a version is a tag name in every
// build that reaches a user, -ldflags will stamp whatever it is given.
//
// nil if the page cannot be read, which leaves the caller serving the
// embedded bytes — an embedded file that fails to open is not a reason
// for the UI to stop having a page.
func indexPageFor(version string, facts pageFacts) []byte {
	b, err := fs.ReadFile(webui.Files, "index.html")
	if err != nil {
		return nil
	}
	runs := ""
	if facts.runsQueries {
		runs = "proxy"
	}
	b = bytes.ReplaceAll(b, []byte(runsQueriesToken), []byte(runs))
	b = bytes.ReplaceAll(b, []byte(billingProjectToken), []byte(html.EscapeString(facts.billingProject)))
	return bytes.ReplaceAll(b, []byte(uiVersionToken), []byte(html.EscapeString(version)))
}

// contentSecurityPolicy is what the page is allowed to do. It became
// writable when the page stopped carrying an inline script, and design
// doc 0094 is what decided to write it: `script-src 'self'` with nothing
// inline is the whole point — an injection that reaches the DOM cannot
// become code.
//
// The page renders a concept's body, which is somebody else's text, and
// every value it interpolates goes through one escape function. This is
// the second wall behind that one.
//
//   - default-src 'none' — nothing is allowed that is not named below.
//   - script-src 'self' — the modules under js/, and nothing inline.
//   - style-src 'self' — app.css, and no style attribute or element.
//     The page carried about forty literal style attributes until they
//     became rules in app.css; no attacker-controlled value reached one,
//     so what this closes is the class of mistake rather than a known
//     hole. Script setting a property through element.style (the
//     sidebar's width) is not governed by it and keeps working.
//   - img-src 'self' — a picture is a file of the bundle. One on another
//     host is drawn as a link (js/markdown.js), so that opening a page
//     sends nothing anywhere: an image's address can carry what the page
//     shows, and the text that names it may not be the reader's own.
//   - connect-src 'self' — the API is same-origin through the proxy in
//     front (design doc 0006) — and BigQuery, the one other host: a query
//     the agent proposed runs from the page, as the person, with a token
//     that never reaches the server (design doc 0142 §4). Named rather
//     than configured (0094 §5): it is what this page does, and on a
//     deployment without the agent nothing ever calls it.
//     Signing in needs no script from Google: the page opens Google's
//     consent screen in a popup and oauth.html, on this origin, hands the
//     token back — a navigation, which no directive here governs.
//   - frame-ancestors 'none' keeps the curation surface out of somebody
//     else's frame, and form-action 'none' means the editor's form
//     cannot navigate even if its submit handler ever stops running.
//
// No Referrer-Policy. It would be a fourteenth counted header
// (docs/surface.md) to improve on a browser default that already sends
// only the origin cross-site — and the page's own path is "/", since a
// route lives in the fragment and a fragment is never sent. A header
// that buys that little does not get counted for.
const contentSecurityPolicy = "default-src 'none'; " +
	"script-src 'self'; style-src 'self'; " +
	"img-src 'self'; connect-src 'self' https://bigquery.googleapis.com; font-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// assetTag is one tag for the whole UI: the hash of every embedded file,
// so any edit to any of them invalidates all of them. One tag rather
// than one per file because they ship as a set and a page that reloaded
// half of them is not a state worth being able to reach.
//
// The version is mixed in, not used as the tag. As the tag it would fail
// in development, where every in-tree build is "dev" and a browser would
// stay pinned to whichever page it saw first; left out entirely it fails
// on a patch release that changes no file here, where the page is stamped
// with a new version while the tag stays put and a browser keeps
// answering the version question out of cache.
var assetTag = sync.OnceValue(func() string { return assetTagFor(resolveVersion()) })

func assetTagFor(version string) string {
	sum := sha256.New()
	fmt.Fprintf(sum, "version\x00%s\x00", version)
	_ = fs.WalkDir(webui.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(webui.Files, p)
		if err != nil {
			return err
		}
		fmt.Fprintf(sum, "%s\x00%x\x00", p, sha256.Sum256(b))
		return nil
	})
	return `"` + hex.EncodeToString(sum.Sum(nil)[:16]) + `"`
}

// newCredentialProxy reverse-proxies to target, substituting the proxy's
// own identity for whatever the browser sent. Both credential headers
// httpauth reads — Authorization and X-Serverless-Authorization — are
// dropped before setAuth attaches the outbound identity, whether or not
// it attaches one: the moment the proxy has no identity of its own is
// exactly when a forwarded browser header would get to name the actor
// instead. The delegation header is the caller's business
// (stripDelegation / withIAPIdentity), because serve-ui's IAP path
// legitimately sets one after stripping the inbound claim.
//
// Rewrite rather than Director: it drops the browser's X-Forwarded-*
// headers instead of appending to them, which is what we want from a
// proxy that trusts nothing the page sends.
func newCredentialProxy(target *url.URL, setAuth func(http.Header)) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target) // also points the outbound Host at the target
		r.Out.Header.Del("Authorization")
		r.Out.Header.Del("X-Serverless-Authorization")
		setAuth(r.Out.Header)
	}}
}

// stripDelegation removes an inbound delegation header: whatever the
// browser sent is a claim about identity from the one party with no
// standing to make it. It wraps any handler that may legitimately set
// one, so it runs first and cannot undo it.
//
// Both spellings are dropped, not just the current one — but only in a
// build that carries this line. Design doc 0064 renamed OnBehalfOfHeader
// by dropping its "X-" prefix with no dual-accept window, and this proxy
// is a separate Cloud Run service from the API (design doc 0032) that can
// lag behind it during a staggered upgrade. What this closes is a *new*
// web UI in front of an API that has not yet adopted 0064 and still
// honors the retired spelling: without this line, the proxy would strip
// only the current name and forward the retired one straight through. It
// cannot close the reverse — an old web UI, built before this line
// existed, in front of a new API — because an old binary cannot run code
// it does not contain; the only mitigation for that direction is upgrade
// order (docs/guides/operating.md#upgrades, issue #418).
func stripDelegation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(httpauth.OnBehalfOfHeader)
		r.Header.Del("X-" + httpauth.OnBehalfOfHeader)
		next.ServeHTTP(w, r)
	})
}
