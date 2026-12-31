// Client-side subcommands (design docs 0004/0007): pure clients of a
// remote ochakai's /api/v1, named by --url or $OCHAKAI_URL. The only
// command that talks to the database directly is `serve` (main.go).
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/sync/errgroup"

	"github.com/na0fu3y/ochakai/internal/apiclient"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
)

var clientCommands = map[string]func(context.Context, []string) error{
	"search":    cmdSearch,
	"list":      cmdList,
	"browse":    cmdBrowse,
	"get":       cmdGet,
	"put":       cmdPut,
	"verify":    cmdVerify,
	"delete":    cmdDelete,
	"purge":     cmdPurge,
	"reembed":   cmdReembed,
	"move":      cmdMove,
	"usage":     cmdUsage,
	"stats":     cmdStats,
	"access":    cmdAccess,
	"report":    cmdReport,
	"revisions": cmdRevisions,
	"log":       cmdLog,
	"export":    cmdExport,
	"seed":      cmdSeed,
	"import":    cmdImport,
	"use":       cmdUse,
	"whoami":    cmdWhoami,
	"ui":        cmdUI,
	"mcp-stdio": cmdMCPStdio,

	"completion": cmdCompletion,
}

// runClient dispatches a client command and maps errors to exit codes:
// 0 success, 1 error, 2 "the command ran and the answer is no"
// (`stats --exit-code` with work waiting). Two codes rather than one
// because a scheduled job must not read "the server is unreachable" as
// "the queues are empty" — both are non-zero, and only one of them means
// somebody has reviewing to do.
func runClient(name string, args []string) int {
	err := clientCommands[name](context.Background(), args)
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, errWorkPending):
		return 2
	case errors.Is(err, errReported):
		return 1
	}
	fmt.Fprintf(os.Stderr, "ochakai %s: %v\n", name, err)
	return 1
}

// errReported means the FlagSet already printed the problem.
var errReported = errors.New("usage error")

// errWorkPending is not a failure: the command did what it was asked and
// is reporting the answer through the exit status, the way `git diff
// --exit-code` and `grep -q` do. Nothing is printed for it.
var errWorkPending = errors.New("work is waiting")

// helpOutput is where a command's own help goes. It is os.Stderr, which
// is where the flag package would have put it anyway; naming it is what
// lets docs/cli.md be generated from the help itself rather than written
// beside it (cmd/ochakai/clidocs_test.go).
var helpOutput io.Writer = os.Stderr

// commandFlagSets holds the FlagSet each command built, keyed by the
// command name it was created under. Nothing at runtime reads it: it is
// how the completion test enumerates what flags a command really has.
// Every command registers its flags inside its own body, so they exist
// only once the command has run — and a hand-copied list of them is
// exactly what let `ochakai search --source` ship missing from all three
// completion scripts.
var commandFlagSets = map[string]*flag.FlagSet{}

func newBareFlagSet(name, synopsis, examples string) *flag.FlagSet {
	fs := flag.NewFlagSet("ochakai "+name, flag.ContinueOnError)
	fs.SetOutput(helpOutput)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "%s\n\nFlags:\n", synopsis)
		fs.PrintDefaults()
		if examples != "" {
			fmt.Fprintf(fs.Output(), "\nExamples:\n%s", examples)
		}
	}
	commandFlagSets[name] = fs
	return fs
}

func newFlagSet(name, synopsis, examples string) (*flag.FlagSet, *string) {
	fs := newBareFlagSet(name, synopsis, examples)
	url := fs.String("url", defaultURL(), "ochakai server URL (default: $OCHAKAI_URL, else the \"ochakai use\" selection)")
	return fs, url
}

// parseArgs parses flags and returns positional arguments, allowing flags
// after positionals (stdlib flag stops at the first non-flag).
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, flag.ErrHelp
			}
			return nil, errReported
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// exactArgs parses flags and requires exactly n positional arguments. A
// wrong count prints the command's own usage and returns errReported: the
// help text says what the command takes, so repeating it in an error
// message would only be a second, shorter description to keep in sync.
func exactArgs(fs *flag.FlagSet, args []string, n int) ([]string, error) {
	pos, err := parseArgs(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != n {
		fs.Usage()
		return nil, errReported
	}
	return pos, nil
}

// idArgs is exactArgs for the commands whose first positional argument is
// a concept id: it returns that id parsed, and the arguments after it.
func idArgs(fs *flag.FlagSet, args []string, n int) (id string, rest []string, err error) {
	pos, err := exactArgs(fs, args, n)
	if err != nil {
		return "", nil, err
	}
	if id, err = parseRef(pos[0]); err != nil {
		return "", nil, err
	}
	return id, pos[1:], nil
}

func newClient(ctx context.Context, url string) (*apiclient.Client, error) {
	if url == "" {
		return nil, errors.New("server URL required: run `ochakai use <url>`, set OCHAKAI_URL, or pass --url")
	}
	c, err := apiclient.New(ctx, url)
	if err != nil {
		return nil, err
	}
	// An environment variable rather than a flag: the caller that has
	// something to declare here is an agent shelling out to the CLI, and
	// it sets the variable once for the process instead of remembering a
	// flag on every subcommand (design doc 0052 §3.3). A person running
	// `ochakai` by hand is running no producer and sets nothing.
	if p := os.Getenv("OCHAKAI_PRODUCER"); p != "" {
		if !domain.ValidProducer(p) {
			return nil, fmt.Errorf(
				`OCHAKAI_PRODUCER: want "<producer>/<version>" — one slash, no whitespace, no colon, at most %d bytes (OKF SPEC §7), got %q`,
				domain.MaxProducer, p)
		}
		c.SetProducer(p)
	}
	return c, nil
}

// repeated collects a repeatable string flag.
type repeated []string

func (r *repeated) String() string     { return strings.Join(*r, ",") }
func (r *repeated) Set(v string) error { *r = append(*r, v); return nil }

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// typeList and statusList render the domain enumerations for help text,
// so flag help can never drift from the model again.
func typeList() string {
	ss := make([]string, len(domain.Types))
	for i, t := range domain.Types {
		ss[i] = string(t)
	}
	return strings.Join(ss, "|")
}

func statusList() string {
	ss := make([]string, len(domain.Statuses))
	for i, s := range domain.Statuses {
		ss[i] = string(s)
	}
	return strings.Join(ss, "|")
}

// trustList renders SPEC §5.3's tiers for the flag's help, from the one
// place the vocabulary is spelled (design doc 0038 §4.4's rule, applied
// to the second vocabulary OKF gives ochakai).
func trustList() string { return strings.ReplaceAll(domain.TrustsHint(), ", ", "|") }

// fmUsage describes --fm from the vocabulary the server enforces, so the
// help cannot promise a key a request would be refused for (design doc
// 0047 §2).
var fmUsage = "filter by an OKF frontmatter `key=value`, exactly (repeatable, AND-ed) — the OKF keys with no flag of their own (" +
	strings.Join(domain.AskableFrontmatterKeys(), ", ") + "); a value spelling a number or a boolean matches the typed one too " +
	"(--fm required=true). A producer's own key is kept and handed back as written but is not part of the query vocabulary, and " +
	"type, status, tags, sources and stale_after have filters of their own that answer from a column instead"

// fmPairs turns repeated --fm key=value flags into the map the API takes.
// A flag with no "=" is a mistake worth naming: silently ignoring it
// would answer a narrower question than the caller asked, without saying
// so.
func fmPairs(vals []string) (map[string]string, error) {
	if len(vals) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(vals))
	for _, v := range vals {
		key, value, ok := strings.Cut(v, "=")
		if !ok || key == "" {
			return nil, fmt.Errorf("--fm wants key=value, got %q", v)
		}
		out[key] = value
	}
	return out, nil
}

// parseRef parses a concept id (an "ochakai://" prefix is tolerated).
func parseRef(s string) (string, error) {
	id := strings.TrimPrefix(s, "ochakai://")
	if id == "" {
		return "", fmt.Errorf("want a concept id (e.g. metrics/revenue), got %q", s)
	}
	return id, nil
}

// searchFilters registers the narrowing flags both cmdSearch and cmdList
// take. They are the same words on both because they mean the same thing
// on both — surface is counted in distinct names (docs/surface.md), so a
// filter shared between the two commands costs nothing to learn twice.
type searchFilters struct {
	types, statuses, tags, prefixes, createdBy, trust, fm repeated
	source, linksTo                                       *string
}

func addSearchFilters(fs *flag.FlagSet) *searchFilters {
	f := &searchFilters{}
	fs.Var(&f.types, "type", "filter by type: "+typeList()+", or any custom type (repeatable)")
	fs.Var(&f.statuses, "status", "filter by status: "+statusList()+", or any other value, matched as written (repeatable)")
	fs.Var(&f.tags, "tag", "filter by tag (repeatable)")
	fs.Var(&f.prefixes, "prefix", "only concepts under this `path`, e.g. teams/growth — matched on segment boundaries, so it does not reach teams/growth-archive (repeatable, OR-ed)")
	f.source = fs.String("source", "", "only concepts citing this `resource` (exact match against sources[].resource) — what derives from one piece of material")
	fs.Var(&f.createdBy, "created-by", "only concepts this instance recorded as created by this `principal` — human:<email> or process:<name>, as the ledger spells it (repeatable, OR-ed)")
	f.linksTo = fs.String("links-to", "", "only concepts that link at this `id`, in the body or by a path field — what points at one concept (its backlinks)")
	fs.Var(&f.trust, "trust", "filter by who confirmed the concept: "+trustList()+" (repeatable, OR-ed) — independent of --status, which is the lifecycle value")
	fs.Var(&f.fm, "fm", fmUsage)
	return f
}

// params folds the filters into the wire call both commands make. Query
// and Sort are what tells the two apart: exactly one of them is ever set,
// which is the whole of design doc 0062.
func (f *searchFilters) params(query, sortBy, cursor string, limit int) (apiclient.SearchParams, error) {
	pairs, err := fmPairs(f.fm)
	if err != nil {
		return apiclient.SearchParams{}, err
	}
	return apiclient.SearchParams{
		Query: query, Types: f.types, Statuses: f.statuses, Tags: f.tags,
		Source: *f.source, LinksTo: *f.linksTo, Prefixes: f.prefixes, CreatedBy: f.createdBy,
		Sort: sortBy, Limit: limit, Trust: f.trust,
		FM: pairs, Cursor: cursor,
	}, nil
}

func cmdSearch(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"search",
		"Usage: ochakai search [flags] <query>\n\nSearch the knowledge base; verified concepts rank higher.\nOutput: uri, status, title — description (one hit per line).\nThe order is the answer; there is no score column, because the number\nis on a different scale depending on whether the deployment embeds and\nthe line cannot say which (design doc 0110). --json carries it for a\ncaller that has calibrated one.\nA search is a ranking: it is bounded by --limit and has no page two\n(design doc 0068 §2.2), so it takes no cursor and prints none.\n`ochakai list` is the other half — the review feeds and the reverse\nlookups, which are sets rather than rankings and page with --cursor.\nThe filters below narrow either command the same way.",
		"  ochakai search \"gross margin\" --type Metric --type 'Glossary Term' --trust human-reviewed\n  ochakai search churn --json | jq -r '.hits[] | .id'\n  ochakai search 活性化 --prefix teams/growth --prefix company   # our scope and the shared one\n  ochakai search revenue --links-to metrics/revenue --type Insight   # among what reads this metric\n")
	filters := addSearchFilters(fs)
	limit := fs.Int("limit", 0, "max results (server default 10, max 50)")
	asJSON := fs.Bool("json", false, "print the raw JSON response")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if strings.TrimSpace(strings.Join(pos, " ")) == "" {
		return fmt.Errorf("search needs a query; `ochakai list` is the command for the feeds and the reverse lookups")
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	params, err := filters.params(strings.Join(pos, " "), "", "", *limit)
	if err != nil {
		return err
	}
	page, err := c.Search(ctx, params)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(page)
	}
	printHits(page, "")
	// The server ranked this without the embeddings it has, so these hits
	// are worse than this deployment ordinarily gives (design doc 0114).
	// On stderr, next to the listing's "more concepts" note and for the
	// same reason: stdout stays one hit per line, so a pipe reads the
	// same bytes whether or not the ranking degraded (design doc 0111).
	if page.Degraded {
		fmt.Fprintln(os.Stderr,
			"note: the query could not be embedded, so this ranking is lexical only — "+
				"a concept that matches by meaning and not by word is missing from it")
	}
	return nil
}

// cmdList is the listing half. A feed and a search are not one question
// asked two ways: one is a total order that pages, the other a ranking
// that does not (design doc 0068 §2.2), and they disagree about --limit's
// default, about whether --cursor means anything, and about whether
// there is a first column at all — a feed leads with the key it ordered
// by, and nothing else has one to lead with (design doc 0110). While
// both lived in `ochakai search`, its help had
// to say all of that before a reader reached the flags (design doc 0062).
func cmdList(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"list",
		"Usage: ochakai list [flags] [feed]\n\nList concepts as a set rather than a ranking: the review feeds, the two\nreverse lookups, and the plain enumeration. A listing is a total order,\nso it pages — a page with more behind it prints the way on to stderr,\nand passing that back with --cursor reads the next one.\n\nThe feed is the argument; it sets the order and the first column:\n\n  usage         most-read first over the last 90 days, then by\n                lifetime reads, then never-read oldest first at the\n                bottom. With --status draft, the draft review feed\n  verified_at   oldest verification first, never-verified last — the\n                canary feed\n  failed        unanswered failure reports (report_outcome failed),\n                worst first over the last 90 days — the re-verification\n                feed, which `ochakai verify` empties\n  stale_after   past the expiry their author declared, most overdue\n                first. Verifying does not empty this one: the date is\n                the writer's declaration, so clearing it means editing\n                the concept to re-declare an expiry\n\nWithout a feed it lists in address order: the concepts the filters\nmatch, and with no filter at all, the whole base. That is the plain\nenumeration — what is under this directory — and it is a listing like\nany other, so it pages and counts as no read against the concepts it\nnames. The two reverse lookups are the same listing under a filter of\ntheir own: --source is what cites one resource (the reverse of\nsources[].resource), --links-to is what points at one concept (its\nbacklinks). None of the three prints a first column, the address being\nthe first field.\n\nTo rank by relevance instead, use `ochakai search`.",
		"  ochakai list usage --status draft --limit 50        # the draft review queue\n  ochakai list failed --trust human-reviewed          # the re-verification queue\n  ochakai list stale_after                            # past their declared expiry\n  ochakai list verified_at --type 'Attested Computation' --trust human-reviewed --limit 100\n  ochakai list --source https://wiki.example/finance/revenue-recognition  # what cites this\n  ochakai list --links-to metrics/revenue --type Insight   # which insights read this metric\n  ochakai list --prefix metrics/sales                 # everything under a directory, by id\n  ochakai list usage --status draft --created-by human:tanaka@example.com   # my drafts\n  ochakai list --prefix metrics/sales --json | jq -r '.hits[].id'   # the ids, for a script\n")
	filters := addSearchFilters(fs)
	limit := fs.Int("limit", 0, "max results (server default 100, max 1000)")
	cursor := fs.String("cursor", "", "resume a listing where the last page ended: the `cursor` the previous page printed, with the same feed and filters")
	asJSON := fs.Bool("json", false, "print the raw JSON response")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		fs.Usage()
		return errReported
	}
	feed := ""
	if len(pos) == 1 {
		if feed = pos[0]; !domain.ValidListSort(feed) {
			return fmt.Errorf("%q is not a feed; the feeds are %s", feed, strings.Join(domain.ListSorts, ", "))
		}
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	params, err := filters.params("", feed, *cursor, *limit)
	if err != nil {
		return err
	}
	page, err := c.Search(ctx, params)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(page)
	}
	printHits(page, feed)
	// The way on, on stderr: stdout stays one hit per line, so a pipe
	// reads the same whether or not there is another page (design doc
	// 0050 §4). The command does not walk the pages itself — --limit is
	// the bound the caller set, and a listing that grew past it on its
	// own would surprise whoever piped it into head.
	if page.Cursor != "" {
		fmt.Fprintf(os.Stderr, "note: more concepts — rerun with --cursor %s\n", page.Cursor)
	}
	return nil
}

// printHits writes one hit per line. A feed's own number or date leads the
// line, because the reader asked to be ordered by it and can compare two of
// them. Nothing else leads: a search is ordered by a relevance score the
// product cannot calibrate — 0068 §3 struck `min_score` off the wire for
// exactly that, the scale being fragment-match weight in lexical mode and
// RRF's ~1/60 in hybrid, with nothing on the line saying which — and a
// reverse lookup is ordered by address, its score a constant 0 (design doc
// 0110).
func printHits(page *apiclient.SearchResult, feed string) {
	// Nothing on stdout is the right answer and a bad message: a reader
	// who gets a silent prompt back cannot tell an empty base from a
	// query that missed from a command that did not run. So the fact
	// goes to stderr, where it costs a pipeline nothing (design doc
	// 0068 §2.2 keeps stdout the ranking, and this is not part of it).
	if len(page.Hits) == 0 {
		switch {
		case feed != "":
			fmt.Fprintf(os.Stderr, "the %s feed is empty\n", feed)
		default:
			fmt.Fprintln(os.Stderr, "no concept matched")
		}
		return
	}
	for _, h := range page.Hits {
		// The address in bold and the prose that trails the row dimmed
		// (design doc 0111). Nothing between them is touched: the status
		// is a value the reader compares down the column, and a feed's
		// first field is the key they asked to be ordered by (0110).
		line := fmt.Sprintf("%s\t%s\t%s", bold(h.URI()), statusField(h.Status), domain.DisplayTitle(h.Title, h.ID))
		// A feed leads with the key it ordered by. The feeds are the whole
		// of that list: a search and a reverse lookup arrive here with no
		// feed and lead with the address, so their first field is the one
		// every row has always had in second place.
		switch feed {
		case "verified_at":
			lead := "-" // never verified sorts last
			if h.VerifiedAt != nil {
				lead = h.VerifiedAt.Format(time.RFC3339)
			}
			line = lead + "\t" + line
		case "usage":
			lead := "0" // never-used drafts sort last
			if h.Usage != nil {
				lead = strconv.FormatInt(h.Usage.SearchHits, 10)
			}
			line = lead + "\t" + line
		case "failed":
			lead := "0"
			if h.Usage != nil {
				lead = strconv.FormatInt(h.Usage.Failed, 10)
			}
			line = lead + "\t" + line
		case "stale_after":
			line = h.StaleAfter + "\t" + line
		}
		if h.Description != "" {
			line += dim(" — " + h.Description)
		}
		// The passage that answers "why did this match?", when the answer
		// is not already on the line: the server sends one only when the
		// query landed in the body rather than in the name or the
		// description. The fields before it stay tab-separated, so a
		// pipeline cutting them is unaffected.
		if h.Snippet != "" {
			line += dim(" · " + h.Snippet)
		}
		fmt.Println(line)
	}
}

func cmdBrowse(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"browse",
		"Usage: ochakai browse [flags] [prefix]\n\nList one level of the ID hierarchy (the folder view of design doc\n0075 §2, the CLI counterpart of the web UI's Browse tab).\nWithout an argument, the top-level directories with their concept\ncounts; with a prefix, the subdirectories and concepts directly under\nit. Directories print as \"name/\tcount\", concepts as\n\"segment\ttype\tstatus\ttitle\", and the files in the directory as\n\"name\tfile\tmedia-type\tbytes\".\n\nA level is a listing, so it pages: a page with more behind it prints\nthe way on to stderr, and passing that back with --cursor reads the\nnext one. The subdirectories ride on the first page only — they are a\ngrouping rather than a run, so there is no position in them to resume\nfrom.",
		"  ochakai browse\n  ochakai browse queries\n  ochakai browse ga4/tables\n")
	asJSON := fs.Bool("json", false, "print the raw JSON response")
	cursor := fs.String("cursor", "", "resume a level where the last page ended: the `cursor` the previous page printed, for the same prefix")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		fs.Usage()
		return errReported
	}
	var prefix string
	if len(pos) == 1 {
		prefix = strings.TrimPrefix(pos[0], "ochakai://")
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	res, err := c.Browse(ctx, prefix, *cursor)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(res)
	}
	// A level is addresses all the way down, so the same rule as a hit
	// line: the first field is the one you copy into the next command,
	// and it is the one in bold (design doc 0111).
	for _, d := range res.Dirs {
		fmt.Printf("%s\t%d\n", bold(d.Name+"/"), d.Count)
	}
	prefix = strings.TrimSuffix(prefix, "/")
	for _, e := range res.Concepts {
		seg := e.ID
		if prefix != "" {
			seg = strings.TrimPrefix(seg, prefix+"/")
		}
		fmt.Printf("%s\t%s\t%s\t%s\n", bold(seg), typeField(e.Type), statusField(e.Status), domain.DisplayTitle(e.Title, e.ID))
	}
	// The files in the directory, after the concepts and marked as what
	// they are: a file is an object in the bundle (design doc 0046 §3.3)
	// and has no type or status to print, so the column that would hold
	// them holds what it does have.
	for _, f := range res.Files {
		fmt.Printf("%s\tfile\t%s\t%d\n", bold(f.Name), f.MediaType, f.Size)
	}
	// The cursor is what a caller acts on, so it is the note: "there is
	// more" without the way on is the wall design doc 0101 removed.
	if res.Cursor != "" {
		fmt.Fprintf(os.Stderr, "note: more at this level — rerun with --cursor %s\n", res.Cursor)
	}
	return nil
}

func cmdUsage(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"usage",
		"Usage: ochakai usage [flags] <id>\n\nShow how often a concept was actually used: appeared in search results,\nfetched individually, reported worked or failed — and when it was last\nused. The measure of the write-back loop: evidence for promoting a\ndraft, and a staleness signal for verified concepts nobody uses.\n\nThe report lines are what those reports said: outcome, time, who, and\nthe note they wrote, newest first and at most 10. Only reports carrying\na note appear, so counting them is not counting reports — worked and\nfailed are — and they are pruned with the raw events after 180 days.\nA note is folded onto its one line; --json has it whole.",
		"  ochakai usage queries/sales/monthly-revenue\n  ochakai usage metrics/revenue --json\n")
	asJSON := fs.Bool("json", false, "print JSON")
	id, _, err := idArgs(fs, args, 1)
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	u, err := c.Usage(ctx, id)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(u)
	}
	last := "-"
	if u.LastUsedAt != nil {
		last = u.LastUsedAt.Format(time.RFC3339)
	}
	fmt.Printf("search_hits\t%d\nfetches\t%d\nworked\t%d\nfailed\t%d\nlast_used_at\t%s\n",
		u.SearchHits, u.Fetches, u.Worked, u.Failed, last)
	// The two the feeds rank on, named with their window: the lifetime
	// counts above say what a concept was ever worth, these say whether
	// anybody wants it now (design doc 0090).
	fmt.Printf("recent_days\t%d\nrecent_fetches\t%d\nrecent_failed\t%d\n",
		u.Recent.Days, u.Recent.Fetches, u.Recent.Failed)
	// What the reports said, on the same key-then-fields shape the gap
	// lines of `ochakai stats` use, so a list keeps composing with cut
	// and grep the way the numbers above do (design doc 0137).
	//
	// These are only the reports that carried a note, which is why they
	// are not a count: worked and failed above are. Printing them after
	// the numbers keeps a caller reading the first two fields of every
	// line unaffected by whether this concept has any.
	for _, r := range u.Reports {
		fmt.Printf("report\t%s\t%s\t%s\t%s\n",
			r.Outcome, r.At.Format(time.RFC3339), r.By.String(), oneLine(r.Note))
	}
	return nil
}

// oneLine folds a note onto the single line its report occupies. A note
// is free-form and a caller may well have written a paragraph; the
// surrounding output is one record per line, and a note that breaks that
// breaks every reader of it (design doc 0110's first column is only a
// first column if there is one per line). The whole note is in --json.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// statusField renders a status for a line of tab-separated output. A
// status is the producer's string as written (decision 0166), so it may
// span lines, carry a tab or surrounding space, or be empty-looking;
// printed bare, any of those breaks the one-record-per-line shape every
// reader of the output relies on, or makes two values look like one.
// Such a value is printed Go-quoted instead, which is one line and says
// exactly what is stored; an ordinary value, the three OKF defines among
// them, is printed as it is. --json carries every value raw.
func statusField(s domain.Status) string { return producerField(string(s)) }

// typeField is statusField for a type, which is the producer's string as
// written for the same reason (decision 0167): a block scalar's lines, a
// quoted value's surrounding space. "BigQuery Table" prints as it is.
func typeField(t string) string { return producerField(t) }

// producerField is the rule statusField and typeField share: a value
// that would break its line, or not read as the one value it is, prints
// Go-quoted, and every other prints bare.
func producerField(v string) string {
	plain := v != "" && strings.TrimSpace(v) == v && !strings.HasPrefix(v, `"`) &&
		strings.IndexFunc(v, func(r rune) bool { return !unicode.IsPrint(r) && r != ' ' }) < 0
	if plain {
		return v
	}
	return strconv.Quote(v)
}

func cmdStats(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"stats",
		"Usage: ochakai stats [flags]\n\nShow the improvement loop as the instance sees it: what the knowledge\nbase is made of now, how much each queue is holding, what review did\nlately, what callers reported, and what they searched for and did not\nfind. `usage` measures one concept; this measures the base.\n\nA scope line says what the numbers cover whenever that is not the whole\nbundle — because a prefix was given, or because an access policy grants\nyou part of it. Then `misses` reads `withheld` rather than a count: an\nunanswered search carries no id, so it cannot be scoped, and the\ninstance's own list is an administrator's to read.\n\nOne line per number, so it composes: cron it and diff the output, or\ngrep one line out of it for a prompt or a dashboard. The gap lines are\nthe questions no concept's words matched, most-asked first — even where\nthe vector half of search returned something — the list of what to\nwrite next, or which word to add to a concept's synonyms.\n\nThe queue lines — drafts waiting to be published or turned down,\nconcepts whose failure reports are unanswered, concepts past the expiry\ntheir author declared, concepts edited or moved since they were last\nverified — carry the command that lists that queue, with the scope you\nasked under, so the next step is the text on the line.\nThe verification-age feed is not one of them: it ranks every verified\nconcept rather than holding the ones that need something, so its size is\nthe size of the knowledge base and never reaches zero.\nWith --exit-code the command exits 2 while any queue is\nnon-empty and 0 when all are, which is how a scheduled job goes red on\nwork nobody has picked up. An error still exits 1, so \"unreachable\"\ncannot be read as \"nothing to do\".",
		"  ochakai stats\n  ochakai stats --days 7\n  ochakai stats --prefix teams/growth       # our subtree only\n  ochakai stats --json | jq .queues.drafts\n  ochakai stats --exit-code                 # in CI: red while somebody owes a review\n")
	days := fs.Int("days", 0, "how far back the flow numbers reach, 1-180 (default: 30; raw events are pruned after 180 days)")
	var prefixes repeated
	fs.Var(&prefixes, "prefix", "measure only concepts under this `path`, e.g. teams/growth — matched on segment boundaries (repeatable, OR-ed). The unanswered questions are not scoped: one no concept's words matched has no concept to belong to")
	exitCode := fs.Bool("exit-code", false, "exit 2 while any review queue is non-empty (0 when all are empty, 1 on error) — for cron and CI")
	asJSON := fs.Bool("json", false, "print JSON")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	st, err := c.Stats(ctx, *days, prefixes)
	if err != nil {
		return err
	}
	if *asJSON {
		if err := printJSON(st); err != nil {
			return err
		}
		return pendingWork(st.Queues, *exitCode)
	}
	// What the deployment is, before what is in it: a posture the numbers
	// below have to be read through. A sandbox is restored on a schedule,
	// so every count here is temporary and so is anything the reader
	// writes; a dev deployment authenticates nobody, so no ruling it
	// records names anybody. Both are answered on this endpoint because
	// the wire is frozen against headers of their own (design docs 0087
	// §4, 0064), and the bundled web UI's banner reaches only the people
	// who open it — a deployment that has no pages, or a caller who came
	// by CLI, would otherwise never be told (0087 §3).
	//
	// Printed only when there is something to say. This is a posture, not
	// a count, so there is no reading of "absent" that has to be told
	// from zero: the ordinary posture is the one nothing is said about,
	// and a server too old to carry these fields is too old to be either.
	if st.Sandbox {
		fmt.Print("sandbox\ttrue\tthe base is restored on a schedule — what you write here is disposable\n")
	}
	if st.InsecureDev {
		fmt.Print("insecure_dev\ttrue\tauthentication is off — every caller is human:anonymous, including whoever rules on a concept\n")
	}
	// What the deployment cannot do, and — for whoever may set it — the
	// name of the thing that would change that (design doc 0131). Read
	// through a nil check rather than off the zero value, because a
	// server that predates the field says nothing here and "nothing" must
	// not print as "off": the pointer is what tells the two apart.
	if st.Files != nil && !st.Files.Enabled {
		line := "files\toff\tthis deployment stores markdown concepts only"
		if st.Files.Variable != "" {
			line += " — set " + st.Files.Variable + " to a bucket to accept files"
		}
		fmt.Println(line)
	}
	// Tab-separated key/value, like `usage`: the vocabularies are printed
	// in their own order (domain.Statuses, domain.Trusts) so a value
	// added to either shows up here without this command being edited.
	// What the numbers cover, printed before them and only when it is
	// not the whole bundle — so a partial answer is never read as a
	// whole one (design doc 0123). Empty means the caller can see none
	// of what is counted here.
	if st.Scope != nil {
		if len(st.Scope) == 0 {
			fmt.Print("scope\t-\n")
		} else {
			fmt.Printf("scope\t%s\n", strings.Join(st.Scope, " "))
		}
	}
	fmt.Printf("concepts\t%d\n", st.Concepts.Total)
	for _, s := range domain.Statuses {
		fmt.Printf("%s\t%d\n", s, st.Concepts.Status[string(s)])
	}
	// A status OKF does not define is kept as written (decision 0163), and
	// the server counts it under its own spelling; those follow the three,
	// sorted, so the lines still add up to the total. A value that would
	// break its line or its first field is printed quoted (statusField).
	for _, s := range slices.Sorted(maps.Keys(st.Concepts.Status)) {
		if !domain.DefinedStatus(domain.Status(s)) {
			fmt.Printf("%s\t%d\n", statusField(domain.Status(s)), st.Concepts.Status[s])
		}
	}
	for _, t := range domain.Trusts {
		fmt.Printf("%s\t%d\n", t, st.Concepts.Trust[string(t)])
	}
	// The four queues take a third field: the command that lists that
	// queue, under the scope this call was made with. A number nobody can
	// act on is a statistic, and these four exist to be emptied (design
	// doc 0049) — so the next step is the text on the line. The key and
	// the count stay in the first two fields, so the format still cuts.
	// The scope the server says it counted, in preference to the one that
	// was asked for: a caller with grants under one directory gets their
	// own numbers whether or not they passed --prefix (design doc 0123),
	// and the hint has to name the subtree the counts actually came from.
	// A server that declares none is one that predates the field, and
	// then what was asked for is the best answer available — a hint that
	// quietly dropped the prefix would send a reader to the whole base.
	hintPrefixes := prefixes
	if len(st.Scope) > 0 {
		hintPrefixes = st.Scope
	}
	var scope strings.Builder
	for _, p := range hintPrefixes {
		scope.WriteString(" --prefix " + p)
	}
	for _, q := range []struct {
		name  string
		count int64
		lists string
	}{
		{"drafts", st.Queues.Drafts, "usage --status draft"},
		{"failed", st.Queues.Failed, "failed"},
		{"stale_after", st.Queues.StaleAfter, "stale_after"},
		// The edited queue is a combination rather than a sort (design
		// doc 0138): trust=unverified keeps only entries with no standing
		// verification, and the verified_at order puts the ones that were
		// confirmed once ahead of the never-verified tail, whose
		// verified_at column prints empty.
		{"edited", st.Queues.Edited, "verified_at --trust unverified"},
	} {
		fmt.Printf("%s\t%d\tochakai list %s%s\n", q.name, q.count, q.lists, scope.String())
	}
	fmt.Printf("window_days\t%d\ncreated\t%d\nverifications\t%d\nworked\t%d\nfailed\t%d\n",
		st.WindowDays, st.Concepts.Created, st.Review.Verifications,
		st.Outcomes.Worked, st.Outcomes.Failed)
	// The trend as one tab-separated row of counts, oldest first. The
	// CLI is the completeness surface (design doc 0067 §3): the number
	// is on the wire, so it is printable here, and a row of integers is
	// what a shell can put through `cut` or a plot. Absent on a base
	// nobody has ruled on yet, which is what the server sending nothing
	// means.
	if len(st.Review.Weekly) > 0 {
		weeks := make([]string, len(st.Review.Weekly))
		for i, w := range st.Review.Weekly {
			weeks[i] = strconv.FormatInt(w.Verifications, 10)
		}
		fmt.Printf("verifications_weekly\t%s\t(oldest first, from %s)\n",
			strings.Join(weeks, " "), st.Review.Weekly[0].From)
	}
	// Printed even at zero, for the reason the queue counts are: a number
	// that appears only when something is wrong cannot be told from one
	// nobody reported. Zero is what says the rest of these are whole.
	// The pair, never one of them: "12 reported" says nothing without
	// how many were used, and the gap between them is the number.
	fmt.Printf("concepts_used\t%d\nconcepts_reported\t%d\n",
		st.Outcomes.ConceptsUsed, st.Outcomes.ConceptsReported)
	fmt.Printf("dropped_events\t%d\ndropped_misses\t%d\n",
		st.Dropped.Events, st.Dropped.Misses)
	// Truncation is invisible everywhere else: a concept over the model's
	// input window is embedded from its front, keeps its vector, keeps
	// ranking, and is simply unfindable by its second half (design doc
	// 0089). The pair is printed together because one without the other
	// cannot be read — three truncated out of four is a corpus of long
	// documents, three out of four hundred is one runbook.
	if !st.Embedding.Enabled {
		// Unknown, not zero, as with misses: a deployment with no
		// semantic search has no vectors to be whole or truncated.
		fmt.Print("vectors\t-\ntruncated\t-\n")
	} else {
		fmt.Printf("vectors\t%d\ntruncated\t%d\n",
			st.Embedding.Vectors, st.Embedding.Truncated)
	}
	if st.Misses.Withheld {
		// Withheld, not zero and not "not kept": these are the whole
		// instance's, a miss has no id to scope by, and showing them
		// would say what every other team searched for (design doc
		// 0123). The word differs from the one below because the
		// remedy does: this one is answered by asking an administrator.
		fmt.Print("misses\twithheld\n")
		return pendingWork(st.Queues, *exitCode)
	}
	if !st.Misses.Recording {
		// Not zero — unknown. A deployment that keeps no questions must
		// not read as one that was asked none.
		fmt.Print("misses\t-\n")
		return pendingWork(st.Queues, *exitCode)
	}
	fmt.Printf("misses\t%d\n", st.Misses.Count)
	for _, q := range st.Misses.Queries {
		fmt.Printf("gap\t%d\t%s\n", q.Count, q.Query)
	}
	return pendingWork(st.Queues, *exitCode)
}

// pendingWork turns "somebody owes a review" into an exit status a
// scheduler can watch: 2 while a queue is holding something, 0 when the
// three are empty. An error is still 1, so an unreachable server cannot
// be read as nothing to do (design doc 0049).
func pendingWork(q domain.QueueCounts, asked bool) error {
	if asked && q.Total() > 0 {
		return errWorkPending
	}
	return nil
}

func cmdReport(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"report",
		"Usage: ochakai report [flags] <id> <worked|failed>\n\nReport whether acting on a concept gave a correct result — the last\nedge of the write-back loop. After running an attested computation or SQL you\nwrote from a concept, report worked or failed (say what went wrong with\n--note); failed counts against verified concepts flag them for\nre-verification. Prints the concept's updated usage totals.",
		"  ochakai report queries/sales/monthly-revenue worked\n  ochakai report queries/sales/monthly-revenue failed --note \"joins dropped 2024 rows after schema change\"\n")
	note := fs.String("note", "", "context recorded with the report: what was run, what went wrong (max 2000 characters)")
	asJSON := fs.Bool("json", false, "print the updated usage totals as JSON")
	id, rest, err := idArgs(fs, args, 2)
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	u, err := c.ReportOutcome(ctx, id, rest[0], *note)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(u)
	}
	fmt.Printf("reported %s ochakai://%s (worked %d, failed %d)\n", rest[0], id, u.Worked, u.Failed)
	return nil
}

func cmdRevisions(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"revisions",
		"Usage: ochakai revisions [flags] <id>\n\nList a concept's change history, newest first: who changed it, how,\nand when — the audit surface behind \"every change kept as a\nrevision\". Works for soft-deleted concepts too. The whole concept as it\nstood, as an OKF document, is in the JSON output (--json), so a diff\nbetween two revisions is a text diff.",
		"  ochakai revisions metrics/revenue\n  ochakai revisions queries/sales/monthly-revenue --json | jq -r '.revisions[0].document'\n")
	limit := fs.Int("limit", 0, "max revisions (server default 50, max 200)")
	asJSON := fs.Bool("json", false, "print the raw JSON response (includes each revision's document)")
	id, _, err := idArgs(fs, args, 1)
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	revs, err := c.Revisions(ctx, id, *limit)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(map[string]any{"revisions": revs})
	}
	for _, r := range revs {
		// The note is the reason a rejection was made, and no other
		// change carries one (design doc 0135). It trails the row, after
		// the fields a pipeline cuts, so `cut -f2` still reads the
		// change and nothing before it moved.
		fmt.Printf("#%d\t%s\t%s\t%s", r.Rev, r.Change,
			r.ChangedBy, r.ChangedAt.Format(time.RFC3339))
		if r.Note != "" {
			fmt.Print(dim("\t— " + strings.Join(strings.Fields(r.Note), " ")))
		}
		fmt.Println()
	}
	return nil
}

// cmdLog prints the generated log.md for a path: the update history in
// the shape OKF SPEC §9 defines, which is a file somebody else can read
// rather than a listing only ochakai knows how to print (design doc
// 0046 §3.8).
func cmdLog(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"log",
		"Usage: ochakai log [flags] [path]\n\nPrint the update history under a path as OKF's log.md (SPEC §9):\ndate-grouped, newest first. With no path, the whole bundle.\n\nIt is generated from the revision ledger, for every concept under the\npath at once, in the format a bundle carries — which is what makes the\nhistory portable, and where a rejection's reason is read. For one\nconcept's revisions with the whole document as it stood, use\n`ochakai revisions`.",
		"  ochakai log\n  ochakai log metrics\n  ochakai log metrics/revenue --limit 20\n")
	limit := fs.Int("limit", 0, "max concepts (default 1000)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("log takes one path at most")
	}
	var prefix string
	if len(pos) == 1 {
		prefix = pos[0]
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	doc, err := c.Log(ctx, prefix, *limit)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(doc)
	return err
}

func cmdGet(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"get",
		"Usage: ochakai get [flags] <path>\n\nPrint one object of the bundle. A knowledge concept, named by its id,\nprints as an OKF document (YAML frontmatter + markdown body), and\nnothing else, so the output round-trips through `ochakai put`. Who\nwrote and confirmed it, the files beside it, and what links at it\n(linked_from) are observations rather than part of the document, so\nthey go to stderr; --download saves the files themselves (an agent can\nthen read them from disk). --json prints the whole read instead: the\ndocument, the projection under .summary, and the provenance under\n.observed.\n\nA file, named by the path it lives at, prints as the bytes it holds —\nso a script somebody attached can be read, paged and piped like any\nother file. Neither flag applies to one: the bytes are the whole of\nwhat a file is, and they go to stdout to be redirected. Bytes that are\nnot text are refused at a terminal rather than written to it.\n\nA concept's address is <id>.md and an id is that path with the .md\nfiled off, so an argument carrying no filename extension is read as an\nid — spell a dotted id with its .md to reach it.",
		"  ochakai get metrics/revenue\n  ochakai get queries/sales/monthly-revenue --json | jq -r '.summary.content_hash'\n  ochakai get insights/reading-revenue --download ./img\n  ochakai get insights/reading-revenue/recompute.py | head -40\n")
	asJSON := fs.Bool("json", false, "print the whole read as JSON (document, summary, observed) instead of the document alone")
	download := fs.String("download", "", "save the concept's files into this directory")
	arg, _, err := idArgs(fs, args, 1)
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	// The bundle holds concepts and files at one address space (design
	// doc 0075 §1), and `put` and `delete` already read their argument
	// against both. A read that could reach only the concepts was the
	// asymmetry left over: the bytes of an attached file were reachable
	// in bulk or not at all, so `ochakai get <path> | head` — the first
	// thing anybody does to a script somebody attached — had no
	// spelling, while `ochakai put` had written the file in one line.
	//
	// The spelling picks which address to ask first and the other is
	// tried only when the first holds nothing, exactly as a delete
	// resolves the same two: nothing that is there is shadowed by the
	// fallback, and the error a reader sees is the one for the address
	// their argument actually spelled.
	first, second := bundleAddresses(arg)
	if id, ok := strings.CutSuffix(first, ".md"); ok {
		err = getConcept(ctx, c, id, *asJSON, *download)
		if !isNotFound(err) {
			return err
		}
		// A `.md` holds a concept or a markdown file that is not one — a
		// README.md (OKF SPEC §3.2, decision 0162) — so the file at the
		// same address is asked about before the other spelling is.
		for _, p := range []string{first, second} {
			if p == "" {
				continue
			}
			if fallback := getFile(ctx, c, p, *asJSON, *download); !isNotFound(fallback) {
				return fallback
			}
		}
		return err
	}
	err = getFile(ctx, c, first, *asJSON, *download)
	if second != "" && isNotFound(err) {
		if fallback := getConcept(ctx, c, strings.TrimSuffix(second, ".md"),
			*asJSON, *download); !isNotFound(fallback) {
			return fallback
		}
	}
	return err
}

// getFile writes one file's bytes to stdout. What a file is, is its
// bytes: there is no projection of one to print as JSON and no second
// place to put it, so the two flags a concept takes are refused here
// rather than quietly ignored — a reader who passed one asked for
// something this object does not have.
//
// The refusal waits until the bytes are in hand, because this is also
// the fallback half of a read whose argument spelled a concept: refusing
// on the flags first would answer "no such concept, and by the way a
// file cannot take --json" for a file that is not there either.
func getFile(ctx context.Context, c *apiclient.Client, path string, asJSON bool, download string) error {
	data, mediaType, err := c.File(ctx, path)
	if err != nil {
		return err
	}
	if asJSON || download != "" {
		return fmt.Errorf("%s is a file: --json and --download read a concept, and a file is bytes — redirect stdout to save them", path)
	}
	// curl's rule, for curl's reason: bytes that are not text will make
	// a mess of the terminal they are written to, and the reader who
	// meant to save them has a redirect to add rather than a session to
	// repair. A pipe is not a terminal, so `| file -` and `| xxd` are
	// unaffected, and the refusal names the redirect it wants.
	if !writableToTerminal(mediaType) && isTerminal(os.Stdout) {
		name := path[strings.LastIndex(path, "/")+1:]
		return fmt.Errorf("refusing to write %d bytes of %s to a terminal: redirect them (`ochakai get %s > %s`)",
			len(data), mediaType, path, name)
	}
	if _, err := os.Stdout.Write(data); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s (%s, %d bytes)\n", path, mediaType, len(data))
	return nil
}

// writableToTerminal reports whether bytes of this media type can be
// written to a terminal without wrecking it. Text may — which is every
// script, every CSV and every JSON file somebody attached, and so the
// whole of what this command was added to read. An image, a PDF and an
// archive may not, and neither may bytes ochakai could not identify:
// application/octet-stream is what a sniff returns when it recognised
// nothing, and nothing recognised is not a reason to believe it is safe.
func writableToTerminal(mediaType string) bool {
	return strings.HasPrefix(mediaType, "text/")
}

func getConcept(ctx context.Context, c *apiclient.Client, id string, asJSON bool, download string) error {
	k, err := c.Get(ctx, id)
	if err != nil {
		return err
	}
	if download != "" && len(k.Files) > 0 {
		if err := os.MkdirAll(download, 0o755); err != nil {
			return err
		}
		for _, att := range k.Files {
			// The name decides where the bytes land, and it arrives from
			// the server — so it is checked here rather than trusted,
			// exactly as extractTarGz checks the paths in an archive. A
			// server holds every name to one segment (domain.ValidFileName)
			// on the way in, so this can only fire for an answer that did
			// not come from an ochakai; the cost of believing one would be
			// a write outside the directory the caller named.
			if !domain.ValidFileName(att.Name) {
				return fmt.Errorf("refusing to save %q: the server named a file that is not one path segment", att.Name)
			}
			data, _, err := c.File(ctx, att.Path)
			if err != nil {
				return fmt.Errorf("file %s: %w", att.Name, err)
			}
			dst := filepath.Join(download, att.Name)
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "saved %s (%s, %d bytes)\n", dst, att.MediaType, att.Size)
		}
	}
	if asJSON {
		return printJSON(k)
	}
	if _, err := os.Stdout.WriteString(k.Document); err != nil {
		return err
	}
	// stdout stays the document and nothing else, so `ochakai get | …
	// | ochakai put` is one pipe. What this instance observed is not
	// part of the document (design docs 0009, 0043 §3.5), so it goes
	// where the file hints already go.
	prov := "created by " + k.Observed.CreatedBy.String()
	if lv := k.Observed.LastVerified(); lv != nil {
		conf := fmt.Sprintf("verified by %s on %s", lv.By.String(), lv.At.Format("2006-01-02"))
		// The one thing a confirmation cannot say by itself: whether the
		// content moved after it. The ledger keeps the row an edit made
		// stale — what an edit takes away is the tier, which stands only
		// on a verification of the current content (design doc 0138) —
		// so the line reports both instants rather than deciding between
		// them. Without this it read "verified by X" over a document
		// nobody had confirmed, which was the one place the four faces
		// actively misled (the web UI prints both dates, and the JSON
		// carries both keys).
		if g := k.Observed.Generated.At; g.After(lv.At) {
			conf += fmt.Sprintf(", then edited on %s", g.Format("2006-01-02"))
		}
		prov = conf + "; " + prov
	}
	fmt.Fprintln(os.Stderr, prov)
	// Each file, with the command that reads it. The hint names the
	// file's own address rather than --download, because that is the
	// question a reader has here — "what is in that one?" — and the flag
	// answers a different one, saving every file the concept holds.
	if download == "" {
		for _, att := range k.Files {
			fmt.Fprintf(os.Stderr, "file: %s (%s, %d bytes) — `ochakai get %s` for its bytes\n",
				att.Name, att.MediaType, att.Size, att.Path)
		}
	}
	// The one thing the document cannot say about itself (design doc
	// 0106): what links at it. Pointers, so they ride beside the file
	// hints rather than in the document.
	for i := range k.LinkedFrom {
		row := &k.LinkedFrom[i]
		desc := row.Description
		if desc != "" {
			desc = " — " + desc
		}
		fmt.Fprintf(os.Stderr, "linked from: %s (%s, %s)%s\n",
			row.ID, typeField(string(row.Type)), row.Trust, desc)
	}
	return nil
}

// cmdPut writes a concept, whether or not one was there. The wire has
// been create-or-replace since design doc 0043 §3.5 — a PUT states what
// the concept should say, and whether the id was free is a precondition
// rather than a different act — but the CLI kept `create` and `update`,
// so a caller had to answer a question the format does not ask. Two
// commands, one endpoint, and a writer who guessed wrong got 409 or
// clobbered something.
//
// The preconditions are where existence is expressed, as on the wire:
// --only-if-new is If-None-Match "*" (what `create` always sent), and
// --if-match is the version `update` took. Neither is the default,
// because "write this" is what most callers mean.
//
// Named `put` and not `write` or `set`: it is the method it sends, and
// this CLI is a thin client of the REST API (design docs 0004, 0007).
//
// It writes both kinds of object, because the bundle holds both kinds at
// one address space and the wire has taken both since design doc 0046
// §3.5: what an object is, is decided by its bytes (design doc 0075 §1).
// `ochakai attach` was the second address for the half of that the CLI
// could already reach — the same PUT, at the same path, spelled with a
// word the rest of the product retired (design doc 0077).
func cmdPut(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"put",
		"Usage: ochakai put [flags] <path>\n\nWrite one object of the bundle from -f or stdin, creating it or\nreplacing what is there. The bytes decide which kind it is, as they do\non the wire: an OKF document (--- frontmatter with type, markdown body\n— the format `ochakai get` prints) is a concept, and the argument is\nits id; anything else is a file, and the argument is the path it lives\nat, extension included. Every change is kept as a revision.\n\nAs a concept: title is optional (the id's last segment is the display\nname when it is absent), JSON input is accepted at a concept's address\ntoo (see api/openapi.yaml), the argument is the id — an OKF document\ncarries none, and an `id` key in its frontmatter is a producer's own,\nkept as written and never read as an address — new concepts default\nto draft, and provenance is recorded from your Google identity.\nWith --only-if-new the write lands only if the id is free, and fails\ninstead of replacing. With --if-match it lands only if the concept still\nhas the version you read, and fails instead of overwriting someone\nelse's edit.\n\nPick the type by what the concept holds. These are the recommended\nvocabulary; any other value works as a type, and one of your own\nis first-class:\n\n"+domain.TypesGuide()+"\n\nAs a file: any bytes, up to 5 MiB, and the media type is sniffed from\nthem rather than taken from the name. Nothing derives the file's\nconcept from where it sits, so the hint printed afterwards is the\nrelative markdown link to paste into a body — a file no concept links\nis a file nobody finds.",
		"  ochakai put runbook/restore -f concept.md\n  ochakai get insights/revenue-seasonality | sed s/40%/45%/ | ochakai put insights/revenue-seasonality-v2 --only-if-new\n  ochakai put insights/reading-revenue/weekly.png -f weekly.png\n  for f in *.csv; do ochakai put \"tables/orders/$f\" -f \"$f\"; done\n")
	file := fs.String("f", "", "input file (default: stdin)")
	onlyIfNew := fs.Bool("only-if-new", false, "write only if the id is free; a taken id fails instead of being replaced")
	ifMatch := fs.String("if-match", "", "write only if the concept still has this `version` — its content hash (`ochakai get <id> --json` prints it as .summary.content_hash; a REST GET returns it as the ETag header); a stale version fails with a conflict instead of overwriting. Verifying a concept does not move it: only an edit does")
	asJSON := fs.Bool("json", false, "print the written object as JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		fs.Usage()
		return errReported
	}
	path := ""
	if len(pos) == 1 {
		if path, err = parseRef(pos[0]); err != nil {
			return err
		}
	}
	data, err := readInput(*file)
	if err != nil {
		return err
	}
	if !isConceptInput(data, path) {
		c, err := newClient(ctx, *url)
		if err != nil {
			return err
		}
		return putFile(ctx, c, path, data, *asJSON, *onlyIfNew, *ifMatch)
	}
	k, claimed, err := decodeEntry(data)
	if err != nil {
		return err
	}
	// A concept's address is "<id>.md" (design doc 0064 §5) and every
	// other command in this CLI names it by the id, so both spellings
	// reach the same object and the ".md" comes off here.
	if path != "" {
		k.ID = strings.TrimSuffix(path, ".md")
	}
	// An OKF document carries no id (SPEC §2: a concept's id is its path),
	// so for one the argument is the only place an id can come from — a
	// JSON payload is the wire's own shape and names its id there. Saying
	// so here beats the server's `invalid id ""`, which describes the id
	// format and not the missing argument.
	if k.ID == "" {
		return errors.New("no id: pass the concept's path as the argument (e.g. `ochakai put queries/monthly-revenue -f concept.md`)")
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	doc, err := documentOf(k)
	if err != nil {
		return err
	}
	written, created, changed, notes, err := c.Put(ctx, k.ID, doc, *ifMatch, *onlyIfNew)
	if err != nil {
		var apiErr *apiclient.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusPreconditionFailed {
			if *onlyIfNew {
				return fmt.Errorf("conflict: ochakai://%s already exists — --only-if-new refuses to replace it; drop the flag to overwrite, or pick a different id", k.ID)
			}
			return fmt.Errorf("conflict: ochakai://%s changed since the version in --if-match — `ochakai get %s` again, redo the edit, and retry with the new content_hash", k.ID, k.ID)
		}
		return err
	}
	reportNotes(okf.NoteStoredClaim(notes, claimed, written.Document))
	if *asJSON {
		return printJSON(written)
	}
	switch {
	case created:
		fmt.Printf("created %s (%s)\n", written.URI(), statusField(written.Summary.Status))
	case !changed:
		fmt.Printf("unchanged %s (%s)\n", written.URI(), statusField(written.Summary.Status))
	default:
		fmt.Printf("updated %s (%s)\n", written.URI(), statusField(written.Summary.Status))
	}
	return nil
}

// isConceptInput answers the question the server answers for itself:
// whether this write is a concept's. The bytes decide: a document whose
// frontmatter names a `type` is a concept, and a `.md` with no
// frontmatter or no `type` is not one (OKF SPEC §3.2) — the server
// stores it as a file at that same path (decision 0162). A bare path
// says nothing either way: `queries/revenue` is a concept's id and also
// a perfectly good file path. So the CLI asks the same question the
// server does rather than inventing a rule of its own; that is what "a
// thin client over REST" means here (design doc 0067 §2), and it is why
// one `put` doing two things is not the defect design doc 0068 §1 names:
// the two are one act at one address, told apart by what is being
// written.
//
// A `.md` whose frontmatter does not parse is sent as a concept, and the
// parse below says why it is not one.
//
// JSON is the exception, and it is the CLI's own: it is an input form
// this command accepts, never a form the bundle stores, so it is read as
// a concept only where a concept could live. Otherwise
// `ochakai put schemas/orders.json -f orders.json` would store a JSON
// *file* as a concept and refuse it for having no type.
func isConceptInput(data []byte, path string) bool {
	isJSON := bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("{"))
	if strings.HasSuffix(path, ".md") {
		return isJSON || !okf.NotAConcept(data)
	}
	if okf.CarriesType(data) {
		return true
	}
	return isJSON && conceptAddress(path)
}

// conceptAddress reports whether path can be a concept's: its own
// address "<id>.md", or the id — which is that path with the ".md" filed
// off, and so carries no filename extension of its own.
func conceptAddress(path string) bool {
	if path == "" || strings.HasSuffix(path, ".md") {
		return true
	}
	return !strings.Contains(path[strings.LastIndex(path, "/")+1:], ".")
}

// putFile writes one file at its bundle path. A file has no version to
// hold a precondition against — the concept preconditions are refused
// rather than dropped, because a precondition that is silently ignored
// is the write it was meant to prevent.
func putFile(ctx context.Context, c *apiclient.Client, path string, data []byte,
	asJSON, onlyIfNew bool, ifMatch string,
) error {
	if path == "" {
		return errors.New("no path: pass the file's bundle path as the argument (e.g. `ochakai put insights/reading-revenue/weekly.png -f weekly.png`)")
	}
	if onlyIfNew || ifMatch != "" {
		if strings.HasSuffix(path, ".md") {
			return errors.New("--only-if-new and --if-match are preconditions on a concept's version, and this input carries no `type`, " +
				"so it is not a concept (OKF SPEC §3.2) but a file, which is content-addressed and has none")
		}
		return errors.New("--only-if-new and --if-match are preconditions on a concept's version; a file is content-addressed and has none")
	}
	// Markdown that reached here carried no `type`, so the server will
	// store it as a file (OKF SPEC §3.2). Saying so beats letting a writer
	// discover it in `ochakai browse` (design doc 0075 §3.3).
	if bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("---")) {
		reportNotes([]string{"the frontmatter carries no `type`, so this is stored as a file rather than as a concept"})
	}
	f, err := c.PutBundleFile(ctx, path, data)
	if err != nil {
		// A `.md` holds a concept or a markdown file, never both, and the
		// server does not turn one into the other (decision 0162). The
		// refusal is a 409 when a concept is there.
		var apiErr *apiclient.APIError
		if strings.HasSuffix(path, ".md") && errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusConflict {
			return fmt.Errorf("%w\n\t%s holds a concept, and this input carries no `type`, so it is not one (OKF SPEC §3.2): "+
				"add the `type` to replace the concept, or delete and purge the concept to keep these bytes there as a file", err, path)
		}
		// The write was refused, and the refusal is about files —
		// typically that this instance stores none. If the argument was
		// a concept's address, that is very likely not the write the
		// caller meant: they wrote a concept and left out the
		// frontmatter, and got back a sentence about GCS. The bytes
		// decide which kind an object is, so the CLI cannot know; it can
		// say what would have made this one a concept.
		if conceptAddress(path) {
			return fmt.Errorf("%w\n\t%s is a concept's address, and this input is not an OKF document: "+
				"a concept opens with `---` frontmatter carrying a `type` (`ochakai put -h` lists them). "+
				"For a file, give the path its extension", err, path)
		}
		return err
	}
	if asJSON {
		return printJSON(f)
	}
	fmt.Printf("wrote %s (%s, %d bytes)\n", path, f.MediaType, f.Size)
	// Which concept a file belongs to is derived from the bodies that
	// link it (design doc 0075 §5), so a file nothing links is a file
	// nobody finds. The link is relative to the document of the concept
	// whose namespace the file sits in, which sits one directory up:
	// "<last directory segment>/<name>".
	dir, name := "", path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		dir, name = path[:i], path[i+1:]
	}
	rel := name
	if dir != "" {
		rel = dir[strings.LastIndex(dir, "/")+1:] + "/" + name
	}
	link := fmt.Sprintf("[%s](%s)", name, rel)
	if strings.HasPrefix(f.MediaType, "image/") {
		link = "!" + link
	}
	fmt.Fprintf(os.Stderr, "hint: link it from a concept's body so it can be found: %s\n", link)
	return nil
}

// documentOf is the OKF document the CLI sends for what the caller
// supplied. Input that was already a document is sent back as the bytes
// it arrived as — the writer's comments, key order, scalar style and
// every key the family readers did not keep a field for. Anything the
// parse did not read is still in there, and the server stores what it is
// given (design doc 0046 §2.2), so a CLI write and a REST write of the
// same file store the same bytes.
//
// It used to render okf.Canonical from the parsed fields, on a comment
// claiming that was "the same renderer the server stores" — true until
// 0046 §2.2 made the stored form the writer's own bytes, and a silent
// rewrite of somebody's document ever since (design doc 0079).
//
// The canonical rendering stays the answer for JSON input, which carries
// no document to send: a local convenience that ends here (design doc
// 0043 §5 — the server has one write format).
func documentOf(k *domain.Knowledge) ([]byte, error) {
	if k.Doc != "" {
		return []byte(k.Doc), nil
	}
	return okf.Canonical(k)
}

// reportNotes prints what the server read differently than it was
// written. A reinterpretation is never silent (design doc 0036 §3.4),
// and stderr keeps it out of a piped --json body.
func reportNotes(notes []string) {
	for _, n := range notes {
		fmt.Fprintln(os.Stderr, "note:", n)
	}
}

// noteTally is reportNotes for a bundle: it groups the notes by their
// text and prints each one once, with what it was true of.
//
// One write produces at most a couple of notes and reportNotes prints
// them as they come. A bundle is where that stops working: the
// commonest note — a document from somewhere else, whose trust family
// stayed the claim it was — is true of *every* concept in the bundle,
// so importing the ten-concept demo printed the same forty words ten
// times, and a seeded catalog prints them once per table, with the
// `created` lines they belong to scrolled off the top. The sentence is
// worth reading once; which concepts it was true of is worth keeping.
type noteTally struct {
	byText map[string][]string
	n      int
}

func (t *noteTally) add(uri string, notes []string) {
	if t.byText == nil {
		t.byText = map[string][]string{}
	}
	for _, n := range notes {
		t.byText[n] = append(t.byText[n], uri)
		t.n++
	}
}

// report prints the groups, sorted. Not in arrival order: the writes run
// concurrently, so two runs of the same bundle would order them
// differently, and an import's output is something people diff.
func (t *noteTally) report() {
	texts := make([]string, 0, len(t.byText))
	for text := range t.byText {
		texts = append(texts, text)
	}
	sort.Strings(texts)
	for _, text := range texts {
		uris := t.byText[text]
		sort.Strings(uris)
		if len(uris) == 1 {
			fmt.Fprintf(os.Stderr, "note: %s: %s\n", uris[0], text)
			continue
		}
		// Enough to recognize which part of the bundle, not the whole
		// list: a note true of every concept would otherwise print the
		// bundle twice.
		const show = 5
		shown, more := uris, 0
		if len(shown) > show {
			shown, more = shown[:show], len(shown)-show
		}
		list := strings.Join(shown, ", ")
		if more > 0 {
			list += fmt.Sprintf(", and %d more", more)
		}
		fmt.Fprintf(os.Stderr, "note: %s\n      %d concepts: %s\n", text, len(uris), list)
	}
}

// cmdVerify records a verification. Re-verifying a concept that is already
// verified is the point as much as promoting a draft: it is how a review
// feed empties (design doc 0025 §6), and `update` cannot express it —
// an unchanged payload writes nothing and verified_at is carried over.
func cmdVerify(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"verify",
		"Usage: ochakai verify [flags] <id>\n\nAppend a verification against the concept as it stands: you and the time\nare added to its ledger. The first confirmation and the tenth re-check\nare the same command, and re-checking is what takes a concept out of\nboth review feeds (`ochakai list verified_at`, `ochakai list failed`).\nA draft is published first: its status becomes stable, as an edit by\nyou, and the verification is recorded against that. A stable or\ndeprecated concept is not edited, so its status and ETag stay put.\nWith --if-match the verification is recorded only if the concept still\nhas the version you read, and fails instead of vouching for an edit\nyou never saw.",
		"  ochakai verify metrics/revenue\n  ochakai verify metrics/revenue --json | jq -r '.observed.verified[-1].at'\n  ochakai verify metrics/revenue --if-match \"$(ochakai get metrics/revenue --json | jq -r .summary.content_hash)\"\n")
	ifMatch := fs.String("if-match", "", "verify only if the concept still has this `version` — its content hash (`ochakai get <id> --json` prints it as .summary.content_hash; a REST GET returns it as the ETag header); a stale version fails with a conflict instead of verifying content you did not read")
	asJSON := fs.Bool("json", false, "print the verified concept as JSON")
	id, _, err := idArgs(fs, args, 1)
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	k, err := c.Verify(ctx, id, *ifMatch)
	if err != nil {
		var apiErr *apiclient.APIError
		if *ifMatch != "" && errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusPreconditionFailed {
			return fmt.Errorf("conflict: ochakai://%s changed since the version in --if-match — `ochakai get %s` again, re-read it, and retry with the new content_hash", id, id)
		}
		return err
	}
	if *asJSON {
		return printJSON(k)
	}
	by := "?"
	if v := k.Observed.LastVerified(); v != nil {
		by = v.By.String()
	}
	fmt.Printf("verified ochakai://%s by %s\n", k.ID, by)
	return nil
}

// cmdDelete removes one object of the bundle, whichever kind is at the
// address. `ochakai detach` was the second command for the file half,
// addressing it by <concept id> <name> instead of by the path it lives
// at (design doc 0077).
func cmdDelete(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"delete",
		"Usage: ochakai delete [flags] <path>\n\nRemove one object of the bundle: a knowledge concept, named by its id\n(soft-delete — history is retained server-side), or a file, named by\nthe path it lives at (the removal is kept as a revision of the concept\nthat linked it; content-addressed bytes stay referenced by history).\nA concept's address is <id>.md and an id is that path with the .md\nfiled off, so an argument carrying no filename extension is read as an\nid — spell a dotted id with its .md to reach it.\nWith --if-match a concept is deleted only if it still has the version\nyou read, and the delete fails instead of removing someone else's edit.\nWith --note the removal is a ruling: it records that the concept was\nreviewed and not accepted, and why. The reason is information, not a\nwall — the id is writable again from every surface, this one and MCP\nincluded, and --note changes nothing else. `ochakai log` prints the\nrulings, and an exported bundle carries them as OKF SPEC §9 log\nentries, which is where the next writer can read one.",
		"  ochakai delete terms/obsolete-kpi\n  ochakai delete metrics/bad-revenue --note \"double-counts refunds; see policies/revenue-recognition\"\n  ochakai delete insights/reading-revenue/weekly.png\n")
	ifMatch := fs.String("if-match", "", "delete only if the concept still has this `version` — its content hash (`ochakai get <id> --json` prints it as .summary.content_hash; a REST GET returns it as the ETag header); a stale version fails with a conflict instead of deleting")
	note := fs.String("note", "", "why it was not accepted — recorded on the revision and printed by \"ochakai log\"; it blocks nothing, the id stays writable")
	pos, err := exactArgs(fs, args, 1)
	if err != nil {
		return err
	}
	arg, err := parseRef(pos[0])
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	// A delete carries no bytes to say what it is removing, so the
	// spelling picks which of the two addresses to ask first, and the
	// other is tried only when the first holds nothing. Nothing that is
	// there can be shadowed by the fallback, and both an id with a dot in
	// it and a file whose name has no extension stay reachable.
	first, second := bundleAddresses(arg)
	err = c.Delete(ctx, first, *ifMatch, *note)
	if second != "" && isNotFound(err) {
		if fallback := c.Delete(ctx, second, *ifMatch, *note); !isNotFound(fallback) {
			first, err = second, fallback
		}
	}
	if err != nil {
		return err
	}
	verb := "deleted"
	if *note != "" {
		verb = "rejected"
	}
	if id, ok := strings.CutSuffix(first, ".md"); ok {
		fmt.Printf("%s ochakai://%s\n", verb, id)
		return nil
	}
	fmt.Printf("%s %s\n", verb, first)
	return nil
}

// bundleAddresses returns the bundle path the argument spells, and the
// one it might have meant. A concept lives at "<id>.md" and a file at
// its own path, so an argument that carries no filename extension is an
// id and an argument that carries one is a path; an argument already
// ending in ".md" is a bundle path, and the server reads it as a concept
// or as a markdown file by itself.
//
// Read and delete share it because they address the same two kinds of
// object at one address space (design doc 0075 §1), and a rule spelled
// twice is a rule that will be answered differently in the two places.
func bundleAddresses(arg string) (first, second string) {
	if strings.HasSuffix(arg, ".md") {
		return arg, ""
	}
	if strings.Contains(arg[strings.LastIndex(arg, "/")+1:], ".") {
		return arg, arg + ".md"
	}
	return arg + ".md", arg
}

// isNotFound reports a 404: nothing lives at that address.
func isNotFound(err error) bool {
	var apiErr *apiclient.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// cmdPurge is the second half of a two-step destruction: delete makes an
// concept invisible and recoverable, purge makes it gone. It exists because
// a soft-deleted concept still owns its id — Create revives one in place,
// but Move cannot, so without purge a renamed-away id would be blocked
// forever (design doc 0021).
func cmdPurge(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"purge",
		"Usage: ochakai purge [flags] <id>\n\nHard-delete an already soft-deleted concept: the concept, its revisions,\nusage, and file metadata are erased and the id is freed for a\nmove. History is gone — `ochakai delete` first, then purge. A live\nconcept is refused.",
		"  ochakai delete terms/obsolete-kpi\n  ochakai purge terms/obsolete-kpi\n")
	id, _, err := idArgs(fs, args, 1)
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	if err := c.Purge(ctx, id); err != nil {
		return err
	}
	fmt.Printf("purged ochakai://%s\n", id)
	return nil
}

// cmdReembed exists because vectors are written on concept writes only: a
// base imported before semantic search was configured has none, and
// hybrid search stays quietly lexical-only until every concept happens to
// be rewritten.
func cmdReembed(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"reembed",
		"Usage: ochakai reembed [flags]\n\nEmbed concepts that have no vector for the configured model — concepts\nwritten before semantic search was enabled, or before the model was\nchanged. Runs bounded passes until nothing is left, so it can be started\nonce and left alone.",
		"  ochakai reembed\n  ochakai reembed --limit 50   # smaller passes, e.g. behind a short request timeout\n  ochakai reembed --once       # one pass, then report what is left\n")
	limit := fs.Int("limit", 0, "max concepts to embed per pass (server default 200)")
	once := fs.Bool("once", false, "run a single pass instead of continuing until nothing is left")
	asJSON := fs.Bool("json", false, "print the raw JSON response of each pass")
	if _, err := exactArgs(fs, args, 0); err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	// One pass is one HTTP request and one concept is one call to the
	// embedding provider, so a pass has to stay well inside the server's
	// request timeout — which makes "run it until it is done" the client's
	// job. Looping here also means an operator types one command instead
	// of watching a number and deciding when to stop.
	var embedded, files, failed int
	cursor := ""
	for pass := 1; ; pass++ {
		res, err := c.Reembed(ctx, cursor, *limit)
		if err != nil {
			return err
		}
		embedded += res.Concepts
		files += res.Files
		failed += res.Failed
		if *asJSON {
			if err := printJSON(res); err != nil {
				return err
			}
		} else {
			fmt.Printf("pass %d: embedded %d concepts, %d files, failed %d, still missing %d\n",
				pass, res.Concepts, res.Files, res.Failed, res.Missing)
		}
		if *once || res.Missing == 0 {
			break
		}
		// The cursor, not the progress count, decides when to stop: a
		// pass whose every item the provider refuses still advances, and
		// the corpus beyond that window deserves its turn. An exhausted
		// cursor with work still missing means those failures are all
		// that is left.
		if res.Cursor == "" || res.Cursor == cursor {
			fmt.Fprintf(os.Stderr,
				"stopping: %d items still missing and the corpus is exhausted; see the server log for why they failed\n",
				res.Missing)
			return errReported
		}
		cursor = res.Cursor
	}
	if !*asJSON {
		fmt.Printf("done: embedded %d concepts, %d files, failed %d\n", embedded, files, failed)
	}
	return nil
}

func cmdMove(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"move",
		"Usage: ochakai move [flags] <id> <new-id>\n       ochakai move --directory [flags] <old> <new>\n\nMove (rename) a knowledge concept to a new id. Revisions, usage, and\nfiles follow, and inbound references (link targets, the paths OKF puts\nin resource, sources, computation, executor and attester, and a `model`\nkey where a document carries one) are rewritten so nothing breaks.\n\nWith --directory the two arguments are directories, and everything\naddressed under the old one moves: the concepts, the concepts that were\ndeleted and still hold their ids, and the files — including the ones no\nconcept's namespace covers. It moves whole or not at all, in one\ntransaction, so a refused move has changed nothing. Doing this by hand\ncannot be made to work: the last two are invisible to `ochakai list`,\nso a loop over it leaves them behind and the old directory never\nempties.\n\nThe flag is how you say which, and it is not sugar: a concept and a\ndirectory may share a name, so `metrics/revenue` addresses two things\nand only you know which was meant. The destination directory has to be\nempty.\n\nWhere the deployment has an access policy, a move runs when its whole\nrewrite fits inside what you may write: the concept, the destination,\nand everything that links at the concept — for a directory, everything\nthat links at anything in it. When something you cannot\nwrite links at it, the move is refused rather than performed without\nthose rewrites — the links it skipped would point at an id that is gone\n— and an administrator can move it for you.\n\nA move rewrites content — links in the moved body and in every referrer\n— and reassigns who the content stands by, so a verification no longer\nstands for it and its trust tier returns to unverified until somebody\nconfirms the moved content (`ochakai verify`). The `edited` queue in\n`ochakai stats` holds everything that lapsed this way.",
		"  ochakai move insights/revenue-seasonality insights/sales/revenue-seasonality\n  ochakai move --directory teams/growth teams/growth-archive\n")
	directory := fs.Bool("directory", false,
		"move a whole directory: both arguments are paths, and every object under the first one "+
			"moves to the second (a concept whose id is exactly that path is a different address and stays)")
	id, rest, err := idArgs(fs, args, 2)
	if err != nil {
		return err
	}
	newID, err := parseRef(rest[0])
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	if *directory {
		n, err := c.MovePrefix(ctx, id, newID)
		if err != nil {
			return err
		}
		// The count is the part a caller could not have worked out: what
		// went includes the objects `ochakai list` cannot show them.
		fmt.Printf("moved %s/ -> %s/ (%d objects)\n", id, newID, n)
		return nil
	}
	moved, err := c.Move(ctx, id, newID)
	if err != nil {
		return err
	}
	fmt.Printf("moved ochakai://%s -> %s\n", id, moved.URI())
	// A move reassigns who the content stands by, so its verifications no
	// longer stand and the trust tier is unverified again (design doc
	// 0138). Said here, on stderr, because the mover is the one person
	// who can re-confirm in the same breath — and the referrers the move
	// rewrote are in the edited queue, which stats already points at.
	if len(moved.Observed.Verified) > 0 {
		fmt.Fprintf(os.Stderr, "its verifications no longer stand for the moved content; re-confirm with: ochakai verify %s\n", moved.ID)
	}
	return nil
}

func cmdExport(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"export",
		"Usage: ochakai export [flags] <dir | ->\n\nDownload the whole knowledge base as an OKF bundle (markdown + YAML\nfrontmatter) into dir, created if it is not there, or stream the tar.gz to stdout with \"-\".\nYour knowledge is yours.\n\nWith --prefix it is one directory of the base instead, which anyone\nwho may read that directory can take. A subtree bundle says so in its\nroot index.md and in the name it streams under, because a part of a\nbase and the whole of one are otherwise the same shape — and the day\nthat matters is the day somebody restores it.",
		"  ochakai export ./knowledge\n  ochakai export - > ochakai-okf.tar.gz\n  ochakai export --prefix teams/growth - > growth.tar.gz   # one directory, not a backup of the base\n  ochakai export --no-files - > concepts.tar.gz   # the concepts, without the files' bytes\n")
	noFiles := fs.Bool("no-files", false, "export the markdown only, skipping file bytes")
	prefix := fs.String("prefix", "", "export one `directory` of the bundle rather than the whole base: the archive carries that subtree, says so in its root index.md, and is not a backup of the base. Anyone who may read the directory may take it; the whole base stays with the administrators")
	pos, err := exactArgs(fs, args, 1)
	if err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	rc, err := c.Export(ctx, !*noFiles, *prefix)
	if err != nil {
		return err
	}
	defer rc.Close()
	// Said on stderr, so it reaches somebody piping the archive
	// somewhere without landing in the archive. The stream has no
	// filename to carry the fact the way a download does.
	if *prefix != "" {
		fmt.Fprintf(os.Stderr,
			"note: this is the %s subtree, not a backup of the base — everything outside it is missing by design\n",
			*prefix)
	}
	if pos[0] == "-" {
		_, err := io.Copy(os.Stdout, rc)
		return err
	}
	n, err := extractTarGz(pos[0], rc)
	if err != nil {
		return err
	}
	fmt.Printf("exported %d files to %s\n", n, pos[0])
	return nil
}

// importWorkers is how many requests an import (or its dry run) keeps in
// flight. The unit of work is one small HTTP round trip, so the win is
// latency hiding, not bandwidth — eight is enough to hide a Cloud Run
// round trip without turning an import into a load test of the smallest
// instance this is documented to run on.
const importWorkers = 8

// eachConcurrently runs fn(i) for every i in [0, n) across importWorkers
// goroutines. The first error cancels the context the remaining calls
// see and is the one returned; calls already in flight finish.
func eachConcurrently(ctx context.Context, n int, fn func(ctx context.Context, i int) error) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(importWorkers)
	for i := range n {
		if ctx.Err() != nil {
			break
		}
		g.Go(func() error { return fn(ctx, i) })
	}
	return g.Wait()
}

func cmdImport(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"import",
		"Usage: ochakai import [flags] <dir | file.tar.gz | ->\n\nImport an OKF bundle (a directory of markdown + YAML frontmatter, or\na tar.gz of one; \"-\" reads the tar.gz from stdin). The inverse of\n`ochakai export`: each path names its concept (the path minus .md is\nthe id), the frontmatter type key names the type (required — a\nmarkdown file without one — a README.md, a SKILL.md — is not a\nconcept and is kept as a file at its own path, with a warning that\n--strict does not fail on, since OKF says such a file does not affect\nconformance; one whose frontmatter does not parse is kept at a\nrenamed `.markdown` path, with a note),\nan index.md is sent so the server keeps what it says each\nsubdirectory is for (the listing itself is generated), log.md is\nskipped, keys the format does\nnot define are kept as written, and existing concepts are replaced (kept as revisions; concepts identical\nto what is stored are left untouched and reported as unchanged;\na document the server refuses as a concept — e.g. one whose status\nholds a NUL — is not stored, and is reported by path\nand reason; the bundle you imported from still has it, and the files\nit pointed at are written anyway).\nFiles referenced by a concept's body markdown links become\nattributed to it, wherever they sit in the bundle (their location is\npreserved for re-export); unreferenced data files inside a concept's\ndirectory (<id>/<name>) attribute to that concept the same way. Everything else the\nbundle carried is written at the path it arrived at — what enters\nleaves, so nothing is dropped for belonging to no concept. The packed shape is\nthe structure: an archive wrapped in a single directory imports\nunder that directory — the bundle keeps its own namespace. Works\nwith any OKF bundle, not just ochakai's own.\nA file that cannot be stored at all — empty, oversized, at a path\nochakai cannot address, or sent to a deployment that holds no files —\nis skipped; a value read differently than\nit was written is a note and the concept still imports. A document\nthat says who generated or confirmed it is one of those: the keys\nare kept as the document's own claim, under `x-ochakai-received`, and\nnever become this instance's provenance — so a bundle from another\ninstance imports with a note per concept, while one exported from\nhere imports silently. Both are\nreported and neither fails the command, because a consumer takes the\ndocument rather than rejecting it. --strict is the opposite posture,\nfor a sync nobody watches: a bundle that is not read exactly as\nwritten fails, and the counts land in the summary line either way.\n--dry-run is the same run with nothing written: each object is sent\nas a plan the server answers without storing it, so the notes, the\nrefusals and the created / updated / unchanged counts are the ones\nthe import would produce.",
		"  ochakai import ./knowledge\n  ochakai import ga4-bundle.tar.gz --dry-run\n  ochakai import ./knowledge --dry-run --strict   # gate a CI sync on the import's own verdict\n  ochakai export - | OCHAKAI_URL=https://other ochakai import -\n")
	dryRun := fs.Bool("dry-run", false, "report what the import would do, and write nothing: every object is sent with the server's dry-run parameter, so the counts, the notes and the refusals are the ones the import itself would meet")
	strict := fs.Bool("strict", false, "refuse a bundle that is not read exactly as written: any note or skip fails the command instead of being reported. With --dry-run the same verdict is reached with nothing written, which is what makes it a CI gate")
	pos, err := exactArgs(fs, args, 1)
	if err != nil {
		return err
	}
	files, err := readBundle(pos[0])
	if err != nil {
		return err
	}
	entries, atts, loose, skipped, notes := okf.FromBundle(files)
	indexes := okf.BundleIndexes(files)
	for _, s := range skipped {
		fmt.Fprintln(os.Stderr, "skip:", s)
	}
	// Notes are not skips: the concept is imported, with one field read
	// differently than it was written. Reporting them keeps a foreign
	// bundle's reinterpreted status or dropped stale_after visible without
	// pretending the document was rejected (OKF SPEC §11).
	noted := len(notes)
	for _, n := range notes {
		fmt.Fprintln(os.Stderr, "note:", n)
	}
	// A `.md` that is not a concept (OKF SPEC §3.2 rule 2) — a README.md,
	// a SKILL.md — is written as a file at its own path. The spec asks a
	// validator to warn about one and says it does not affect
	// conformance, so the line is a warning and not a note: nothing was
	// read differently than written, which is what --strict fails on
	// (decision 0162).
	for _, f := range loose {
		if strings.HasSuffix(f.Path, ".md") {
			fmt.Fprintln(os.Stderr, "warn:", f.Path+": "+okf.NotAConceptWarning)
		}
	}
	// Everything the parser reinterpreted is known before the first write,
	// so --strict refuses here and the knowledge base is left untouched.
	// The alternative — writing 65 concepts and failing on the 66th — is
	// the half-applied sync this flag exists to prevent.
	if *strict && (noted > 0 || len(skipped) > 0) {
		return strictErr(noted, len(skipped), "nothing was written")
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	if *dryRun {
		return dryRunImport(ctx, c, entries, atts, loose, indexes, skipped, noted, *strict)
	}
	// A 400 is the server's judgment on one document (e.g. a status
	// holding a NUL, which the write path cannot hold) — a verdict on one file, not a broken pipeline, so the bundle keeps
	// going instead of aborting halfway (design doc 0019).
	//
	// The document does not enter the knowledge base, and this is the one
	// place ochakai holds less than the bundle it was handed. Design doc
	// 0079 §1 is why that is the answer rather than storing the bytes as
	// a file: the source bundle is untouched, the skip names the path and
	// the reason, --strict fails on it, and the alternative was a rule
	// frozen into the wire forever (design doc 0064).
	//
	// Anything else (auth, network, 5xx) still aborts.
	//
	// The loop keeps importWorkers requests in flight: a real catalog is
	// thousands of documents, and one round trip at a time priced the
	// flagship use case in minutes. Lines land in completion order, so
	// two runs of the same bundle may print them differently — the
	// summary line is the stable part.
	var created, updated, unchanged int
	var tally noteTally
	refused := map[string]bool{}
	// One mutex guards the counters, the skip list and the output; the
	// network calls happen outside it.
	var mu sync.Mutex
	skipEntry := func(k *domain.Knowledge, err error) {
		refused[k.ID] = true
		skipped = append(skipped, k.ID+".md: refused as a concept and not stored: "+err.Error()+
			" — the document is still in the bundle you imported from")
		fmt.Fprintln(os.Stderr, "skip:", skipped[len(skipped)-1])
	}
	// An import rules on nothing. A document that carries a verified key
	// says so as a claim, kept beside the concept under `x-ochakai-received`
	// (design doc 0046 §2.2); it does not move the trust tier, because
	// **a merge is not a verify** — Git's review is not ochakai's ruling
	// surface, and a verification comes down from
	// `POST /api/v1/review/{id}` (design doc 0009 §3.2).
	//
	// This used to call c.Verify on every such document, recording the
	// importer as its verifier. That was 0009 §3.2 as it read when the
	// code was written — the section was titled "verifier は取り込んだ者"
	// — and the record's body was replaced when it was settled, leaving
	// the citation pointing at the sentence that forbids it. Nothing is
	// lost by stopping: what the document asserted is still on the
	// concept, as the claim it always was.
	err = eachConcurrently(ctx, len(entries), func(ctx context.Context, i int) error {
		d := &entries[i]
		k := &d.Knowledge
		doc, err := documentOf(k)
		if err != nil {
			mu.Lock()
			defer mu.Unlock()
			skipEntry(k, err)
			return nil
		}
		// One call per document, with no precondition: import deliberately
		// replaces whatever is stored (the bundle is the source of truth
		// for this loop), and whether the id was free is not something the
		// bundle says anything about.
		stored, wasCreated, changed, notes, err := c.Put(ctx, k.ID, doc, "", false)
		if err != nil {
			if isInvalid(err) {
				mu.Lock()
				defer mu.Unlock()
				skipEntry(k, err)
				return nil
			}
			return fmt.Errorf("%s: %w", k.URI(), err)
		}
		// The parse above already moved the document's own trust family
		// under `x-ochakai-received`, so the server never saw the keys and cannot
		// report them. What it can answer is whether the claim stayed —
		// this instance's own export form coming home is dropped instead
		// (design doc 0046 §2.2), which is what keeps the Git review loop
		// note-free.
		notes = okf.NoteStoredClaim(notes, d.Claimed, stored.Document)
		mu.Lock()
		defer mu.Unlock()
		tally.add(k.URI(), notes)
		switch {
		case wasCreated:
			created++
			fmt.Printf("created %s\n", k.URI())
		case !changed:
			unchanged++
			fmt.Printf("unchanged %s\n", k.URI())
		default:
			updated++
			fmt.Printf("updated %s\n", k.URI())
		}
		return nil
	})
	if err != nil {
		return err
	}
	// After the loop rather than inside it: a note that is true of the
	// whole bundle is one sentence about the bundle, and it cannot be
	// grouped until every write has answered.
	tally.report()
	noted += tally.n
	attached, orphaned := 0, 0
	err = eachConcurrently(ctx, len(atts), func(ctx context.Context, i int) error {
		a := atts[i]
		// At the path the bundle carried it at, which is the whole of
		// what preserving a foreign location means now (design doc 0046
		// §3.3): the concept claims it because its body points there.
		if _, err := c.PutBundleFile(ctx, a.Path, a.Data); err != nil {
			if !fileRefused(err) {
				return fmt.Errorf("write %s: %w", a.Path, err)
			}
			mu.Lock()
			defer mu.Unlock()
			skipped = append(skipped, a.Path+": rejected by the server: "+err.Error())
			fmt.Fprintln(os.Stderr, "skip:", skipped[len(skipped)-1])
			return nil
		}
		// A file is an object of the bundle at its own path, and
		// attribution is derived from a concept's body rather than stored
		// beside it (design doc 0075 §5) — so whether that concept was
		// refused says nothing about whether this file can be kept. It
		// used to be dropped along with the concept, which made one
		// refusal cost every file the document pointed at (design doc
		// 0079 §1). It is written either way; only the line saying who
		// claims it changes, because right now nobody does.
		mu.Lock()
		defer mu.Unlock()
		if refused[a.ID] {
			orphaned++
			fmt.Printf("wrote %s (its concept %s was not imported)\n", a.Path, a.ID)
			return nil
		}
		attached++
		fmt.Printf("attached %s (%s)\n", a.Path, a.ID)
		return nil
	})
	if err != nil {
		return err
	}
	// The files that belong to no concept, at the paths they arrived at.
	// A bundle carries more than its concepts, and what enters it leaves
	// it (design doc 0046 §3.2): a producer's seed data in a shared
	// directory, a diagram nothing links yet, a markdown file with no
	// type. Whether a concept ever claims one is a question that concept's
	// body answers (§3.3), so nothing is attributed here.
	var written int
	err = eachConcurrently(ctx, len(loose), func(ctx context.Context, i int) error {
		f := loose[i]
		if _, err := c.PutBundleFile(ctx, f.Path, f.Data); err != nil {
			if !fileRefused(err) {
				return fmt.Errorf("write %s: %w", f.Path, err)
			}
			mu.Lock()
			defer mu.Unlock()
			skipped = append(skipped, f.Path+": rejected by the server: "+err.Error())
			fmt.Fprintln(os.Stderr, "skip:", skipped[len(skipped)-1])
			return nil
		}
		mu.Lock()
		defer mu.Unlock()
		written++
		fmt.Printf("wrote %s\n", f.Path)
		return nil
	})
	if err != nil {
		return err
	}
	// A file whose concept was refused belongs to nobody, so it counts
	// where the bundle's other unclaimed objects do.
	written += orphaned
	indexSkips, err := sendIndexes(ctx, c, indexes, false)
	if err != nil {
		return err
	}
	skipped = append(skipped, indexSkips...)
	fmt.Printf("imported %d concepts (%d created, %d updated, %d unchanged, %d attributed, %d loose, %d skipped, %d notes)\n",
		created+updated+unchanged, created, updated, unchanged, attached, written, len(skipped), noted)
	// The parse-time gate above cannot see what the server read differently
	// or refused, so --strict asks again with the writes already done. The
	// summary is printed first: the exit code says the sync is not clean,
	// and the line above it says how far it got.
	if *strict && (noted > 0 || len(skipped) > 0) {
		return strictErr(noted, len(skipped), "the concepts above are already written")
	}
	return nil
}

// dryRunImport is the import loop with the writes withheld. It is not a
// second, cheaper reading of the bundle: every object goes to the server
// with ?dry_run=true, so the notes, the refusals and the create /
// update / unchanged verdict are the ones the import itself would meet
// (design doc 0061).
//
// The version that only listed what it had parsed is what made
// `--dry-run --strict` a false green. Half of what --strict fails on is
// the server's judgment — a document whose trust family stays a claim, a
// concept the write path refuses — and none of it is visible from the
// bundle alone, so a CI gate on the dry run passed bundles the import
// then failed on.
func dryRunImport(ctx context.Context, c *apiclient.Client, entries []okf.Doc,
	atts []okf.AttributedFile, loose []okf.BundleFile, indexes map[string][]byte, skipped []string, noted int, strict bool,
) error {
	// Concurrent for the same reason the real import is: the dry run is
	// the same N round trips, and a CI gate pays for them on every push.
	var created, updated, unchanged int
	var tally noteTally
	refused := map[string]bool{}
	var mu sync.Mutex
	skip := func(what, why string) {
		skipped = append(skipped, what+": "+why)
		fmt.Fprintln(os.Stderr, "skip:", skipped[len(skipped)-1])
	}
	err := eachConcurrently(ctx, len(entries), func(ctx context.Context, i int) error {
		d := &entries[i]
		k := &d.Knowledge
		doc, err := documentOf(k)
		if err != nil {
			mu.Lock()
			defer mu.Unlock()
			refused[k.ID] = true
			skip(k.ID+".md", "rejected by the server: "+err.Error())
			return nil
		}
		planned, plan, notes, err := c.Plan(ctx, k.ID, doc)
		if err != nil {
			if isInvalid(err) {
				mu.Lock()
				defer mu.Unlock()
				refused[k.ID] = true
				skip(k.ID+".md", "refused as a concept and not stored: "+err.Error()+
					" — the document is still in the bundle you imported from")
				return nil
			}
			return fmt.Errorf("%s: %w", k.URI(), err)
		}
		// The same question the write path asks, of the same answer: a
		// claim still on the concept the write would leave behind is one
		// the document made and this instance did not observe.
		notes = okf.NoteStoredClaim(notes, d.Claimed, planned.Document)
		mu.Lock()
		defer mu.Unlock()
		tally.add(k.URI(), notes)
		switch plan {
		case apiclient.PlanCreated:
			created++
			fmt.Printf("would create %s\n", k.URI())
		case apiclient.PlanUnchanged:
			unchanged++
			fmt.Printf("would leave unchanged %s\n", k.URI())
		default:
			updated++
			fmt.Printf("would update %s\n", k.URI())
		}
		return nil
	})
	if err != nil {
		return err
	}
	tally.report()
	noted += tally.n
	// A file's plan is a yes or a no: the counts the summary keeps for
	// files are of the objects the bundle carries, not of the rows they
	// would move, so ok=false means the server refused this one.
	planFile := func(ctx context.Context, path string, data []byte) (ok bool, err error) {
		if _, err := c.PlanBundleFile(ctx, path, data); err != nil {
			if !fileRefused(err) {
				return false, fmt.Errorf("write %s: %w", path, err)
			}
			mu.Lock()
			defer mu.Unlock()
			skip(path, "rejected by the server: "+err.Error())
			return false, nil
		}
		return true, nil
	}
	attached, orphaned := 0, 0
	err = eachConcurrently(ctx, len(atts), func(ctx context.Context, i int) error {
		a := atts[i]
		ok, err := planFile(ctx, a.Path, a.Data)
		if err != nil || !ok {
			return err
		}
		// Written whether or not its concept was — the write loop's rule
		// (design docs 0075 §5, 0079 §1), planned rather than done.
		mu.Lock()
		defer mu.Unlock()
		if refused[a.ID] {
			orphaned++
			fmt.Printf("would write %s (its concept %s would not be imported)\n", a.Path, a.ID)
			return nil
		}
		attached++
		fmt.Printf("would attach %s (%s)\n", a.Path, a.ID)
		return nil
	})
	if err != nil {
		return err
	}
	var wrote int
	err = eachConcurrently(ctx, len(loose), func(ctx context.Context, i int) error {
		f := loose[i]
		ok, err := planFile(ctx, f.Path, f.Data)
		if err != nil || !ok {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		wrote++
		fmt.Printf("would write %s\n", f.Path)
		return nil
	})
	if err != nil {
		return err
	}
	wrote += orphaned
	indexSkips, err := sendIndexes(ctx, c, indexes, true)
	if err != nil {
		return err
	}
	skipped = append(skipped, indexSkips...)
	fmt.Printf("dry run: %d concepts (%d created, %d updated, %d unchanged, %d attributed, %d loose, %d skipped, %d notes)\n",
		created+updated+unchanged, created, updated, unchanged, attached, wrote, len(skipped), noted)
	// The whole point of the dry run under --strict: the same verdict the
	// import would reach, reached with nothing written.
	if strict && (noted > 0 || len(skipped) > 0) {
		return strictErr(noted, len(skipped), "nothing was written")
	}
	return nil
}

// strictErr is what --strict fails with. It counts rather than repeats:
// every note and skip has already been printed to stderr as it happened,
// and the error's job is to name the exit code's reason and say what the
// knowledge base looks like now.
func strictErr(notes, skipped int, state string) error {
	return fmt.Errorf("--strict: the bundle was not read exactly as written (%d %s, %d %s); %s",
		notes, plural(notes, "note"), skipped, plural(skipped, "skipped file"), state)
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// isInvalid reports a 400: the server understood the request and judged
// this one document invalid — a per-file verdict, not a broken pipeline.
func isInvalid(err error) bool {
	var apiErr *apiclient.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest
}

// sendIndexes sends each index.md the bundle carried, so the server
// keeps what it says about the subdirectories it lists (decision 0154)
// and, at the root, about the bundle (OKF SPEC §8.1); the listings
// themselves ochakai generates. A 4xx is a verdict on that
// one index — a server older than 0154 answers 409, a scoped caller 403 —
// and is reported as a skip, which --strict counts.
func sendIndexes(ctx context.Context, c *apiclient.Client, indexes map[string][]byte, dry bool) ([]string, error) {
	paths := slices.Sorted(maps.Keys(indexes))
	var skipped []string
	for _, p := range paths {
		plan, err := c.DescribeDirectories(ctx, p, indexes[p], dry)
		if err != nil {
			var apiErr *apiclient.APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode < 400 || apiErr.StatusCode >= 500 {
				return nil, fmt.Errorf("write %s: %w", p, err)
			}
			skipped = append(skipped, p+": what it says about the bundle and its directories was not kept: "+err.Error())
			fmt.Fprintln(os.Stderr, "skip:", skipped[len(skipped)-1])
			continue
		}
		if plan == apiclient.PlanUpdated {
			verb := "kept"
			if dry {
				verb = "would keep"
			}
			what := "its subdirectories"
			if !strings.Contains(p, "/") { // the bundle root's
				what = "the bundle and its subdirectories"
			}
			fmt.Printf("%s what %s says about %s\n", verb, p, what)
		}
	}
	return skipped, nil
}

// fileRefused reports a verdict on one file rather than a broken
// pipeline: a 400, or the 501 of a deployment that holds no files
// (no OCHAKAI_GCS_BUCKET, design doc 0131). The second used to end the
// import at the first file it met — every bundle OKF publishes carries
// one (a viz.html, an attester's .py) — so a deployment that could hold
// every concept in it imported none of what came after. A file the
// deployment cannot keep is skipped and reported like any other, and
// --strict still fails on it.
func fileRefused(err error) bool {
	var apiErr *apiclient.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode == http.StatusBadRequest ||
		apiErr.StatusCode == http.StatusNotImplemented && apiErr.Code == "unsupported"
}

// readBundle loads an OKF bundle into a path→content map from a directory,
// a tar.gz file, or stdin ("-", tar.gz).
func readBundle(path string) (map[string][]byte, error) {
	if path == "-" {
		return readBundleTarGz(os.Stdin)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return readBundleDir(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readBundleTarGz(f)
}

// readBundleDir walks root, skipping dot-concepts (.git and friends —
// bundles live happily in git).
//
// Everything is read through an os.Root, so a name that leaves the
// directory cannot be followed. A bundle is ordinary content — cloned,
// unpacked, handed over — and a symlink inside one pointing at
// ~/.ssh/id_rsa used to be read and uploaded under whatever concept id
// the link was named. Walking already declined to descend a symlinked
// directory; what it did not decline was a symlinked file, which is the
// half that reads something. The kernel enforces the boundary now
// instead of the walk's shape implying it.
func readBundleDir(root string) (map[string][]byte, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	files := map[string][]byte{}
	err = fs.WalkDir(dir.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && p != "." {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		data, err := dir.ReadFile(p)
		if err != nil {
			return err
		}
		files[p] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func readBundleTarGz(r io.Reader) (map[string][]byte, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("not a gzip stream (directories are imported directly): %w", err)
	}
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(hdr.Name)) {
			return nil, fmt.Errorf("refusing unsafe path %q in archive", hdr.Name)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		files[hdr.Name] = data
	}
}

// readInput reads what is being written from path ("" or "-" = stdin).
// The bytes are read before anything is decided about them, because it
// is the bytes that decide what object they are (isConceptInput).
func readInput(path string) ([]byte, error) {
	if path == "" || path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

// decodeEntry reads a knowledge concept in either of the interchange
// formats from design doc 0004 §5: an OKF document (leading ---) or
// JSON.
//
// claimed names the server-owned keys the document carried, which the
// parse kept as its own claim rather than as provenance (design doc 0046
// §2.2). Whether the claim survives the write is the server's answer, so
// it travels to the call site rather than being reported here.
func decodeEntry(data []byte) (*domain.Knowledge, []string, error) {
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	if bytes.HasPrefix(trimmed, []byte("---")) {
		d, notes, err := okf.Parse(trimmed)
		for _, n := range notes {
			fmt.Fprintln(os.Stderr, "note:", n)
		}
		if err != nil {
			return nil, nil, err
		}
		// A verified key on a single-document write is not acted on: this
		// is an edit, and confirming a concept is a separate call
		// (ochakai verify). Only bundle import turns the key into a
		// verification, because that is the review gate (design doc 0043
		// §3.2).
		return &d.Knowledge, d.Claimed, nil
	}
	var k domain.Knowledge
	if err := json.Unmarshal(data, &k); err != nil {
		return nil, nil, fmt.Errorf("input is neither an OKF document nor valid JSON: %w", err)
	}
	return &k, nil, nil
}

// extractTarGz unpacks the OKF bundle under dir, refusing concepts that
// could escape it (absolute or non-local paths) and anything but regular
// files.
//
// Two guards rather than one, because they answer different questions.
// filepath.IsLocal reads the name the archive carries and refuses ".."
// and absolute paths — the archive's own claim, checked before anything
// touches the disk. os.Root refuses the paths a name cannot describe: a
// directory under dir that is already a symlink somewhere else, left by
// an earlier extraction or by whoever owns that directory, which no
// amount of reading hdr.Name would reveal.
func extractTarGz(dir string, r io.Reader) (int, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	tr := tar.NewReader(gz)
	n := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := filepath.FromSlash(hdr.Name)
		if !filepath.IsLocal(name) {
			return n, fmt.Errorf("refusing unsafe path %q in archive", hdr.Name)
		}
		if parent := filepath.Dir(name); parent != "." {
			if err := root.MkdirAll(parent, 0o755); err != nil {
				return n, err
			}
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return n, err
		}
		if _, err := io.Copy(f, tr); err != nil {
			f.Close()
			return n, err
		}
		if err := f.Close(); err != nil {
			return n, err
		}
		n++
	}
}

// cmdAccess reads and replaces the access policy (design doc 0109).
//
// One command with one document rather than grant and revoke verbs:
// the policy is small, an operator edits what they just read, and a
// document keeps in git — which is the review path a boundary deserves
// and the one a pair of imperative commands would have no place for.
// It reuses -f for the same reason `put` has it, so the surface grows
// by a command and by no flags at all.
func cmdAccess(ctx context.Context, args []string) error {
	fs, url := newFlagSet(
		"access",
		"Usage: ochakai access [flags]\n\nShow the access policy, or replace it with the document from -f or\nstdin. Replacing it is an administrator's (OCHAKAI_ADMINS), or a\nprefix administrator's for their own directories. Anybody may show it:\na caller the policy bounds is shown the rules that name them — their\nown principal or * — under `granted to you`, and then the rules they\nmay edit, if any. With no policy there is nothing to show either way.\n\nEach rule grants one principal — human:<name>, process:<name>, or *\nfor every authenticated caller — the right to read under one directory,\nto write there when may_write is true, to verify there when may_verify\nis, and to edit the rules under it when may_admin is, each including\nthe ones before it. A concept that was ever verified is deleted, purged\nand moved only by somebody who may verify it. A rule that does not say\nmay_verify grants it with may_write, as every rule did before the two\nwere separate. A may_admin caller reads and replaces only the rules\nat or under the directories it administers; the rest are invisible and\nsurvive its write. may_admin at the root is refused — who may edit the\nwhole policy is what OCHAKAI_ADMINS answers. Prefixes match on segment\nboundaries, so sales covers sales/orders and does not cover\nsales-legacy/orders; the empty prefix is the whole bundle. There are no\ndeny rules: what no rule grants is not readable, and a caller sees a\n404 rather than a refusal, because whether something is there is the\nboundary itself.\n\nA deployment with no rules has no boundary — every caller reads and\nwrites everything, which is what ochakai does by default. Writing the\nfirst rule turns the boundary on for everybody at once, so read the\npolicy back before you close the terminal.\n\nThe operations that take the bundle as a whole — export of the whole\nbase, reembed, and this command — stay with the administrators. Three\nothers do not. `stats`: a caller with grants reads their own numbers,\nand the answer says which subtree it counted, though the unanswered\nsearches beside them are withheld, having no id to scope by — a grant\nat the root is the whole bundle, so that answer declares no subtree and\nkeeps its misses. `export --prefix`: anyone who may read a directory\nmay take its archive, which says which directory it is. And `move`,\nwhen everything its rewrite touches — the concept, the destination, and\neverything that links at the concept — is yours to write.\n\nThe policy is one document, replaced whole, so two editors who both\nread it can each drop the other's rules. With --if-match the\nreplacement lands only if the policy still has the version you read,\nand fails instead.",
		"  ochakai access\n  ochakai access --json > policy.json\n  ochakai access -f policy.json\n  ochakai access -f policy.json --if-match \"$(jq -r .version policy.json)\"\n  echo '{\"rules\":[]}' | ochakai access -f -   # remove every boundary\n")
	file := fs.String("f", "", "replace the policy with the JSON document in this file (`-` or unset with a pipe: stdin). Without it, the policy is printed")
	asJSON := fs.Bool("json", false, "print the policy as JSON — the same document -f takes back")
	ifMatch := fs.String("if-match", "", "replace the policy only if it still has this `version` (`ochakai access --json` prints it as .version; a REST GET returns it as the ETag header); a stale version fails with a conflict instead of dropping the rules somebody else added")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	c, err := newClient(ctx, *url)
	if err != nil {
		return err
	}
	// Reading is the default and writing is asked for by name: a
	// command that replaced the policy because stdin happened not to be
	// a terminal would be one an operator could run by pipeline accident.
	var rules []domain.AccessRule
	var version string
	var mine *[]domain.AccessRule
	if *file == "" {
		if *ifMatch != "" {
			return errors.New("--if-match is a precondition on replacing the policy: pass -f with the document to write")
		}
		body, err := c.Policy(ctx)
		if err != nil {
			return err
		}
		rules, version, mine = body.Rules, body.Version, body.Mine
	} else {
		data, err := readInput(*file)
		if err != nil {
			return err
		}
		var body apiclient.AccessBody
		if err := json.Unmarshal(data, &body); err != nil {
			return fmt.Errorf("the policy document is not the JSON `ochakai access --json` prints: %w", err)
		}
		if rules, version, err = c.SetPolicy(ctx, body.Rules, *ifMatch); err != nil {
			var apiErr *apiclient.APIError
			if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusPreconditionFailed {
				return fmt.Errorf("conflict: the access policy changed since the version in --if-match — " +
					"`ochakai access --json` again, redo the edit, and retry with the new .version")
			}
			return err
		}
	}
	if *asJSON {
		return printJSON(apiclient.AccessBody{Rules: rules, Version: version, Mine: mine})
	}
	// A caller the policy bounds reads the rows that name them first:
	// what they may replace, if anything, follows. The two are printed
	// apart because only the second is what -f takes back.
	if mine != nil {
		if len(*mine) == 0 {
			fmt.Println("granted to you: nothing — this caller sees no part of the bundle")
		} else {
			fmt.Println("granted to you:")
			for _, r := range *mine {
				fmt.Printf("  %s\t%s\t%s\n", displayPrefix(r.Prefix), r.Principal, accessOf(r))
			}
		}
		if len(rules) == 0 {
			fmt.Println("rules you may edit: none")
			return nil
		}
		fmt.Println("rules you may edit:")
	} else if len(rules) == 0 {
		fmt.Println("no rules: every caller that reaches this deployment reads and writes everything")
		fmt.Printf("version\t%s\n", version)
		return nil
	}
	for _, r := range rules {
		fmt.Printf("%s\t%s\t%s\n", displayPrefix(r.Prefix), r.Principal, accessOf(r))
	}
	// The version last, on its own line: it is what --if-match takes,
	// and a reader scanning the rules should not have to step over it.
	fmt.Printf("version\t%s\n", version)
	return nil
}

// accessOf spells what one rule grants, as the containment reads:
// each level includes the ones before it.
func accessOf(r domain.AccessRule) string {
	switch {
	case r.MayAdmin:
		return "read,write,verify,admin"
	case r.MayVerify:
		return "read,write,verify"
	case r.MayWrite:
		return "read,write"
	}
	return "read"
}

func displayPrefix(p string) string {
	if p == "" {
		return "/"
	}
	return p
}
