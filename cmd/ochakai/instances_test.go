package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/apiclient"
	"github.com/na0fu3y/ochakai/internal/domain"
)

func TestUseSavesSwitchesAndValidates(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OCHAKAI_URL", "")
	ctx := context.Background()

	if err := cmdUse(ctx, []string{"http://localhost:8080", "--name", "local"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdUse(ctx, []string{"https://ochakai-prod.run.app/"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadCLIConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Current != "ochakai-prod.run.app" {
		t.Errorf("current = %q, want the URL's host", cfg.Current)
	}
	if cfg.Instances["ochakai-prod.run.app"] != "https://ochakai-prod.run.app" {
		t.Errorf("trailing slash kept: %q", cfg.Instances["ochakai-prod.run.app"])
	}
	if cfg.Instances["local"] != "http://localhost:8080" {
		t.Errorf("named instance lost: %+v", cfg.Instances)
	}

	if err := cmdUse(ctx, []string{"local"}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ = loadCLIConfig(); cfg.Current != "local" {
		t.Errorf("switch by name: current = %q", cfg.Current)
	}

	if err := cmdUse(ctx, []string{"nope"}); err == nil {
		t.Error("unknown name accepted")
	}
	if err := cmdUse(ctx, []string{"ftp://example.com"}); err == nil {
		t.Error("non-http scheme accepted")
	}
}

func TestConfigPathPerOS(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", `C:\Users\na0\AppData\Roaming`)

	p, err := configPathFor("windows")
	if err != nil || !strings.HasPrefix(p, `C:\Users\na0\AppData\Roaming`) {
		t.Errorf("windows path = %q, %v; want under %%AppData%%", p, err)
	}

	p, err = configPathFor("darwin")
	if err != nil || !strings.HasSuffix(p, filepath.Join(".config", "ochakai", "config.json")) {
		t.Errorf("darwin path = %q, %v; want ~/.config/ochakai/config.json", p, err)
	}

	t.Setenv("XDG_CONFIG_HOME", filepath.Join("/", "tmp", "xdg"))
	for _, goos := range []string{"windows", "darwin", "linux"} {
		p, err := configPathFor(goos)
		want := filepath.Join("/", "tmp", "xdg", "ochakai", "config.json")
		if err != nil || p != want {
			t.Errorf("explicit XDG on %s = %q, %v; want %q", goos, p, err, want)
		}
	}
}

func TestDefaultURLPrecedence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OCHAKAI_URL", "")
	if got := defaultURL(); got != "" {
		t.Errorf("empty state: %q", got)
	}
	if err := saveCLIConfig(&cliConfig{Current: "prod", Instances: map[string]string{"prod": "https://prod.example"}}); err != nil {
		t.Fatal(err)
	}
	if got := defaultURL(); got != "https://prod.example" {
		t.Errorf("config selection ignored: %q", got)
	}
	t.Setenv("OCHAKAI_URL", "http://env.example")
	if got := defaultURL(); got != "http://env.example" {
		t.Errorf("$OCHAKAI_URL should win over config: %q", got)
	}
}

func TestWhoamiAgainstPlainHTTPServer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OCHAKAI_URL", "")
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer healthy.Close()
	if err := cmdWhoami(context.Background(), []string{"--url", healthy.URL}); err != nil {
		t.Errorf("healthy server: %v", err)
	}

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer broken.Close()
	if err := cmdWhoami(context.Background(), []string{"--url", broken.URL}); err == nil {
		t.Error("unhealthy server reported as ok")
	}
}

// `whoami` is the command a person runs to find out what they are
// pointed at, so it is where "writable" has to stop being the whole
// answer: a sandbox takes the write and erases it on its next restore
// (design doc 0087 §3). The posture rides on stats because the frozen
// wire has no header for it (0087 §4).
func TestWhoamiAnnouncesTheSandboxPosture(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OCHAKAI_URL", "")

	var stats map[string]any
	run := whoamiAgainst(t, map[string]*map[string]any{"/api/v1/stats": &stats})

	stats = map[string]any{"sandbox": true}
	out := run(t)
	if !strings.Contains(out, "posture:   sandbox") || !strings.Contains(out, "disposable") {
		t.Errorf("whoami did not say the server is a sandbox:\n%s", out)
	}
	// Still writable — the posture qualifies that answer rather than
	// replacing it, and a reader who sees only one of the two lines has
	// been told something untrue.
	if !strings.Contains(out, "mode:      read-write") {
		t.Errorf("whoami dropped the write mode:\n%s", out)
	}

	stats = map[string]any{}
	if out := run(t); strings.Contains(out, "posture:") {
		t.Errorf("ordinary deployment reported a posture:\n%s", out)
	}
}

// The version a person needs is the one on the other end, and this
// binary cannot know it: `ochakai version` prints what is on this
// machine, which during an upgrade is exactly the answer that misleads
// (docs/guides/operating.md, アップグレード). It rides on stats for the
// posture's reason — the frozen wire has no header for it (design doc
// 0087 §4) — and is withheld rather than guessed at when the server
// predates the field.
func TestWhoamiNamesTheBuildOnTheOtherEnd(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OCHAKAI_URL", "")

	var stats map[string]any
	run := whoamiAgainst(t, map[string]*map[string]any{"/api/v1/stats": &stats})

	stats = map[string]any{"version": "v9.9.9"}
	if out := run(t); !strings.Contains(out, "version:   v9.9.9") {
		t.Errorf("whoami did not name the build answering:\n%s", out)
	}
	stats = map[string]any{}
	if out := run(t); strings.Contains(out, "version:") {
		t.Errorf("a server that said no version was reported as having one:\n%s", out)
	}
}

// whoamiAgainst runs `whoami` against a server that answers the paths in
// answers with whatever each points at when it is asked, and returns what
// it printed.
func whoamiAgainst(t *testing.T, answers map[string]*map[string]any) func(*testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/v1/bundle/index.md", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("# index\n"))
	})
	for path, answer := range answers {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(*answer)
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return func(t *testing.T) string {
		t.Helper()
		return captureStdout(t, func() {
			if err := cmdWhoami(context.Background(), []string{"--url", srv.URL}); err != nil {
				t.Error(err)
			}
		})
	}
}

// Where a policy bounds the caller, `whoami` answers what a 404 raises:
// is it absent, or outside my scope (decision 0170). The three answers —
// nothing bounds you, no rule names you, these directories — are
// different, and a blank for either of the last two would read as the
// first.
func TestWhoamiSaysWhereABoundedCallerStands(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OCHAKAI_URL", "")

	var access map[string]any
	run := whoamiAgainst(t, map[string]*map[string]any{"/api/v1/access": &access})

	access = map[string]any{"rules": []any{}}
	if out := run(t); strings.Contains(out, "scope:") {
		t.Errorf("a caller nothing bounds was given a scope:\n%s", out)
	}
	for want, mine := range map[string][]domain.AccessRule{
		"nothing — no rule names this caller": {},
		"read /":                              {{Prefix: ""}},
		"read,write,verify,admin finance":     {{Prefix: "finance", MayWrite: true, MayVerify: true, MayAdmin: true}},
		"read metrics, tables; read,write drafts; read,write,verify sales; read,write,verify,admin finance": {
			{Prefix: "finance", MayWrite: true, MayVerify: true, MayAdmin: true},
			{Prefix: "metrics"},
			{Prefix: "drafts", MayWrite: true},
			{Prefix: "sales", MayWrite: true, MayVerify: true},
			{Prefix: "tables"},
		},
	} {
		access = map[string]any{"rules": []any{}, "mine": mine}
		if out := run(t); !strings.Contains(out, "scope:     "+want+"\n") {
			t.Errorf("mine = %+v: want scope %q in:\n%s", mine, want, out)
		}
	}
}

// `ochakai access` prints two lists, and only the second is what -f takes
// back: the rows that name a bounded caller, and the rules it may edit.
// No policy at all is said in words, because an empty list would read as
// nobody having access where everybody does.
func TestAccessSaysWhoseRulesItPrints(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OCHAKAI_URL", "")

	metrics := domain.AccessRule{Prefix: "metrics", Principal: "*"}
	root := domain.AccessRule{Principal: "human:sato@example.com", MayWrite: true, MayVerify: true, MayAdmin: true}
	for _, tc := range []struct {
		name string
		body apiclient.AccessBody
		want string
	}{
		{"no policy", apiclient.AccessBody{Version: "v1"},
			"no rules: every caller that reaches this deployment reads and writes everything\nversion\tv1\n"},
		{"unbounded", apiclient.AccessBody{Version: "v1", Rules: []domain.AccessRule{root}},
			"/\thuman:sato@example.com\tread,write,verify,admin\nversion\tv1\n"},
		{"bounded, named by no rule", apiclient.AccessBody{Mine: &[]domain.AccessRule{}},
			"granted to you: nothing — this caller sees no part of the bundle\nrules you may edit: none\n"},
		{"bounded, editing nothing", apiclient.AccessBody{Mine: &[]domain.AccessRule{metrics}},
			"granted to you:\n  metrics\t*\tread\nrules you may edit: none\n"},
		{"bounded, editing a subtree", apiclient.AccessBody{Version: "v1", Mine: &[]domain.AccessRule{root}, Rules: []domain.AccessRule{metrics}},
			"granted to you:\n  /\thuman:sato@example.com\tread,write,verify,admin\nrules you may edit:\nmetrics\t*\tread\nversion\tv1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(tc.body)
			}))
			defer srv.Close()
			got := captureStdout(t, func() {
				if err := cmdAccess(context.Background(), []string{"--url", srv.URL}); err != nil {
					t.Error(err)
				}
			})
			if got != tc.want {
				t.Errorf("printed:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}
