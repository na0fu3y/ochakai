// `ochakai use` and `ochakai whoami`: pick the server client commands
// talk to without carrying $OCHAKAI_URL around (design doc 0004 §2
// decision 5). Explicit settings always win — --url, then $OCHAKAI_URL,
// then the saved selection — so scripts and CI never inherit hidden
// state from a human's config file.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// cliConfig is ~/.config/ochakai/config.json ($XDG_CONFIG_HOME honored):
// named server URLs plus which one is current. URLs only — never tokens.
type cliConfig struct {
	Current   string            `json:"current,omitempty"`
	Instances map[string]string `json:"instances,omitempty"`
}

func (c *cliConfig) currentURL() string { return c.Instances[c.Current] }

func (c *cliConfig) names() []string {
	names := make([]string, 0, len(c.Instances))
	for n := range c.Instances {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func cliConfigPath() (string, error) { return configPathFor(runtime.GOOS) }

// configPathFor resolves the config location the way gh and gcloud do:
// an explicit $XDG_CONFIG_HOME wins everywhere, Windows falls back to
// %AppData%, everyone else to ~/.config.
func configPathFor(goos string) (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" && goos == "windows" {
		dir = os.Getenv("AppData")
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "ochakai", "config.json"), nil
}

func loadCLIConfig() (*cliConfig, error) {
	cfg := &cliConfig{Instances: map[string]string{}}
	path, err := cliConfigPath()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.Instances == nil {
		cfg.Instances = map[string]string{}
	}
	return cfg, nil
}

func saveCLIConfig(cfg *cliConfig) error {
	path, err := cliConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// defaultURL is the --url default: $OCHAKAI_URL, else the `use` selection.
// Config errors are swallowed here (a broken file must not take every
// command down); `ochakai use` surfaces them.
func defaultURL() string {
	if v := os.Getenv("OCHAKAI_URL"); v != "" {
		return v
	}
	if cfg, err := loadCLIConfig(); err == nil {
		return cfg.currentURL()
	}
	return ""
}

func cmdUse(_ context.Context, args []string) error {
	fs := newBareFlagSet(
		"use",
		"Usage: ochakai use [flags] [name | url]\n\nPick the server later client commands talk to, saved to\n~/.config/ochakai/config.json ($XDG_CONFIG_HOME honored;\n%AppData%\\ochakai on Windows).\nWith a URL: save it (named by --name, default its host) and switch.\nWith a name: switch to a saved server. With no argument: list.\n--url and $OCHAKAI_URL always override the saved selection.",
		"  ochakai use http://localhost:8080 --name local\n  ochakai use https://ochakai-prod.run.app --name prod\n  ochakai use prod\n")
	name := fs.String("name", "", "name to save the URL under (default: its host)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	cfg, err := loadCLIConfig()
	if err != nil {
		return err
	}
	switch len(pos) {
	case 0:
		// Only name\turl lines go to stdout: completion scripts parse it.
		if len(cfg.Instances) == 0 {
			fmt.Fprintln(os.Stderr, "no servers saved; run `ochakai use <url>`")
			return nil
		}
		for _, n := range cfg.names() {
			marker := " "
			if n == cfg.Current {
				marker = "*"
			}
			fmt.Printf("%s %s\t%s\n", marker, n, cfg.Instances[n])
		}
	case 1:
		arg := pos[0]
		if strings.Contains(arg, "://") {
			u, err := url.Parse(arg)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				return fmt.Errorf("invalid server URL %q (want http(s)://host)", arg)
			}
			n := *name
			if n == "" {
				n = u.Host
			}
			cfg.Instances[n] = strings.TrimRight(arg, "/")
			cfg.Current = n
		} else {
			if _, ok := cfg.Instances[arg]; !ok {
				return fmt.Errorf("unknown server %q (saved: %s); save one with `ochakai use <url> --name %s`",
					arg, strings.Join(cfg.names(), ", "), arg)
			}
			cfg.Current = arg
		}
		if err := saveCLIConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("using %s (%s)\n", cfg.Current, cfg.currentURL())
	default:
		fs.Usage()
		return errReported
	}
	if env := os.Getenv("OCHAKAI_URL"); env != "" {
		fmt.Fprintf(os.Stderr, "note: $OCHAKAI_URL=%s is set and takes precedence over this selection\n", env)
	}
	return nil
}

func cmdWhoami(ctx context.Context, args []string) error {
	fs, target := newFlagSet(
		"whoami",
		"Usage: ochakai whoami [flags]\n\nPrint which server client commands target and where that choice came\nfrom (--url / $OCHAKAI_URL / `ochakai use`), the identity your\ncredentials present (the server's actor resolution is authoritative),\nthe producer $OCHAKAI_PRODUCER declares for writes from this shell, if\nany, and whether the server is reachable.\n\nThe last three lines are what the deployment is, when there is\nsomething to say: `version` is the build answering, which is not what\n`ochakai version` prints — that is this binary — `mode` when it refuses\nwrites, and `posture` when it accepts them on terms worth knowing\nfirst: a sandbox erases what you write on its next restore, and a dev\ndeployment authenticates nobody.",
		"  ochakai whoami\n  ochakai whoami --json\n")
	asJSON := fs.Bool("json", false, "print JSON")
	if _, err := exactArgs(fs, args, 0); err != nil {
		return err
	}
	if *target == "" {
		return errors.New("no server selected: run `ochakai use <url>`, set OCHAKAI_URL, or pass --url")
	}

	report := struct {
		URL      string `json:"url"`
		Source   string `json:"source"`
		Identity string `json:"identity,omitempty"`
		Producer string `json:"producer,omitempty"`
		Auth     string `json:"auth,omitempty"`
		Error    string `json:"error,omitempty"`
		Health   string `json:"health"`
		Version  string `json:"version,omitempty"`
		Mode     string `json:"mode,omitempty"`
		Posture  string `json:"posture,omitempty"`
		Scope    string `json:"scope,omitempty"`
	}{URL: *target, Source: urlSource(fs), Producer: os.Getenv("OCHAKAI_PRODUCER")}

	c, err := newClient(ctx, *target)
	if err != nil {
		// Not missing credentials any more: a client that cannot resolve
		// them is still built and still asks the server (apiclient.New).
		// What reaches here is a URL or a producer this shell got wrong.
		report.Error = err.Error()
		report.Health = "skipped (no client)"
	} else {
		var actor string
		if actor, report.Auth, err = c.Identity(); err != nil {
			report.Error = err.Error()
		} else {
			report.Identity = actor
		}
		if err := c.Health(ctx); err != nil {
			report.Health = "error: " + err.Error()
		} else {
			report.Health = "ok"
			// Whether the server accepts writes is the other thing worth
			// knowing before a command fails (design doc 0040): a
			// read-only deployment answers every read normally and
			// refuses every write with a 403.
			if ro, err := c.ReadOnly(ctx); err == nil {
				report.Mode = map[bool]string{true: "read-only", false: "read-write"}[ro]
			}
			// Writable is not the whole answer, and the rest of it is
			// what somebody has to know *before* writing: a sandbox
			// accepts the write and erases it on the next restore
			// (design doc 0087), and a dev deployment accepts it from
			// anybody as anybody. Both say so on stats rather than in a
			// header of their own, which the freeze does not allow
			// (0087 §4). The bundled web UI reads the same field for its
			// banner; this is the same announcement for the surface the
			// quick start actually opens with, and for the deployments
			// that serve no pages at all.
			if st, err := c.Stats(ctx, 0, nil); err == nil {
				// Which build is on the other end, out of the same
				// answer. `ochakai version` prints what this binary is,
				// and that is a different question: the trap the
				// operating guide names is a web UI and an API left on
				// different versions, and until this field existed
				// nothing but the bare URL's prose could say which one
				// you had reached.
				report.Version = st.Version
				switch {
				case st.Sandbox:
					report.Posture = "sandbox — the base is restored on a schedule, so what you write here is disposable"
				case st.InsecureDev:
					report.Posture = "insecure dev — authentication is off, and every caller is human:anonymous"
				}
			}
			// Where this caller stands when a policy bounds it: the
			// directories the rules that name it grant, by the widest
			// power each one carries. Printed only on a deployment that
			// bounds this caller — the policy read answers everybody, and
			// says nothing to a caller nothing bounds (decision 0170).
			if body, err := c.Policy(ctx); err == nil && body.Mine != nil {
				report.Scope = scopeLine(*body.Mine)
			}
		}
	}

	if *asJSON {
		if err := printJSON(report); err != nil {
			return err
		}
	} else {
		fmt.Printf("server:    %s (%s)\n", report.URL, report.Source)
		if report.Error != "" {
			fmt.Printf("identity:  error: %s\n", report.Error)
		} else {
			fmt.Printf("identity:  %s (%s)\n", report.Identity, report.Auth)
		}
		if report.Producer != "" {
			// What the writes from this shell will say made them
			// (design doc 0052). A declaration nobody can see is one
			// nobody notices is wrong.
			fmt.Printf("producer:  %s\n", report.Producer)
		}
		fmt.Printf("health:    %s\n", report.Health)
		if report.Scope != "" {
			fmt.Printf("scope:     %s\n", report.Scope)
		}
		if report.Version != "" {
			// Printed only when there is something to print, like the
			// two below it: a blank here would read as a deployment
			// with no version rather than as one that predates the
			// field.
			fmt.Printf("version:   %s\n", report.Version)
		}
		if report.Mode != "" {
			fmt.Printf("mode:      %s\n", report.Mode)
		}
		if report.Posture != "" {
			fmt.Printf("posture:   %s\n", report.Posture)
		}
	}
	if report.Error != "" || report.Health != "ok" {
		return errReported // details are already on screen
	}
	return nil
}

// urlSource names where the effective --url value came from, mirroring
// the resolution order --url > $OCHAKAI_URL > config.
func urlSource(fs *flag.FlagSet) string {
	explicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "url" {
			explicit = true
		}
	})
	switch {
	case explicit:
		return "--url"
	case os.Getenv("OCHAKAI_URL") != "":
		return "$OCHAKAI_URL"
	}
	if cfg, err := loadCLIConfig(); err == nil && cfg.Current != "" && cfg.currentURL() != "" {
		return fmt.Sprintf("ochakai use %q", cfg.Current)
	}
	return "unknown"
}

// scopeLine spells the directories a bounded caller may reach, grouped
// by the widest power a rule grants there, so `whoami` answers the
// question a 404 raises: is it absent, or is it outside my scope.
func scopeLine(mine []domain.AccessRule) string {
	if len(mine) == 0 {
		return "nothing — no rule names this caller"
	}
	var read, write, verify, admin []string
	for _, r := range mine {
		p := r.Prefix
		if p == "" {
			p = "/"
		}
		switch {
		case r.MayAdmin:
			admin = append(admin, p)
		case r.MayVerify:
			verify = append(verify, p)
		case r.MayWrite:
			write = append(write, p)
		default:
			read = append(read, p)
		}
	}
	var parts []string
	if len(read) > 0 {
		parts = append(parts, "read "+strings.Join(read, ", "))
	}
	if len(write) > 0 {
		parts = append(parts, "read,write "+strings.Join(write, ", "))
	}
	if len(verify) > 0 {
		parts = append(parts, "read,write,verify "+strings.Join(verify, ", "))
	}
	if len(admin) > 0 {
		parts = append(parts, "read,write,verify,admin "+strings.Join(admin, ", "))
	}
	return strings.Join(parts, "; ")
}
