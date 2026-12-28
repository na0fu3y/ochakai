// Package config loads ochakai configuration from environment variables.
// ochakai targets Google Cloud (Cloud Run + Cloud SQL, optionally Vertex
// AI) exclusively — design doc 0003.
package config

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"

	"cloud.google.com/go/compute/metadata"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/embed"
)

type Config struct {
	// Addr is the listen address, ":" + PORT (Cloud Run's contract).
	Addr string
	// DatabaseURL is the Cloud SQL connection string (required).
	DatabaseURL string
	// DBIAMAuth enables Cloud SQL IAM database authentication: the
	// connection password is a short-lived access token fetched from the
	// GCE metadata server, so no database password exists anywhere.
	DBIAMAuth bool
	// InsecureDev disables authentication for local development: every
	// request acts as human:anonymous. Never enable on a deployment.
	//
	// This and the two posture fields below are derived from OCHAKAI_MODE
	// and never set independently, which is what makes the combinations
	// that had to be refused or corrected unspellable (design doc 0060).
	InsecureDev bool
	// Delegators lists the caller identities allowed to forward an end
	// user's identity with Ochakai-On-Behalf-Of (design doc 0027): the
	// service accounts of applications that embed ochakai and serve many
	// people. "*" trusts every authenticated caller. Empty (the default)
	// disables delegation, and a header from anyone not listed is an
	// error rather than a silent downgrade — a caller that believes it is
	// writing as tanaka must not find out later that it was not.
	//
	// On a deployment with no directory grants this decides only whose
	// name is recorded: every caller that reaches ochakai can already
	// read and write everything (design doc 0065 §1). Once there are
	// grants, or administrators, they are matched against the forwarded
	// name (design doc 0109), so a caller listed here can act with the
	// access of anyone it names.
	Delegators []string

	// Admins names the principals that may do anything: read and write
	// the whole bundle, run the operations that take it as a whole, and
	// edit the access policy itself (design doc 0109 §3).
	//
	// This one is authorization, and it is configuration rather than
	// data for the reason a policy needs a floor: the rules live in the
	// database, and whoever may edit them may grant themselves anything,
	// so the answer to "who may edit them" cannot also live there. It
	// arrives from the deployment's own configuration, which is the one
	// place inside ochakai nobody can reach through ochakai.
	//
	// Spelled as principals — human:name, process:name, or "*" — the
	// same way the policy's rows and the ledger's actors are spelled
	// (0065 §2). Empty is the default, and a deployment with a policy
	// but no administrators refuses to start rather than lock its
	// operator out of it (0109 §3).
	Admins []string

	// OIDCIssuer and OIDCAudience configure the second way a deployment
	// can say who is calling: an OpenID Connect issuer of its own, for a
	// deployment that is not behind Cloud Run's IAM check (design doc
	// 0086). Both are set together or neither is — an issuer without an
	// audience would accept a token it minted for some other service,
	// which is the confused deputy `aud` exists to prevent, so the pair
	// is checked at startup rather than left to be discovered.
	//
	// No secret arrives with them: verification reads the issuer's
	// public keys over HTTPS, so a deployment configured this way still
	// has nothing to issue and nothing to rotate (0065, 0003).
	OIDCIssuer   string
	OIDCAudience string

	// Verifier is built from the pair above at startup, and is nil on the
	// Cloud Run path — where the token was verified in front of the
	// process and parsing it is all that is left to do.
	Verifier any

	// Version is the build this process is, set by main at startup from
	// the ldflags stamp or the module build info. It sits here beside
	// the postures below because it is answered the same way they are
	// — on `stats`, as part of what the deployment says it is — and it
	// is the one field in this struct that no environment variable can
	// set: a deployment that could be told what version to claim would
	// be able to lie about which binary is answering.
	Version string

	// ReadOnly makes the deployment refuse every change to knowledge
	// (design doc 0040). It is not authorization: it does not look at the
	// caller, and it cannot be narrowed to some entries or some people —
	// it says this deployment does not write, for everyone equally,
	// including whoever operates it. Usage telemetry still records, being
	// the server's own observation rather than content a caller wrote.
	ReadOnly bool

	// Sandbox is the disposable public deployment (design doc 0087):
	// anonymous, writable, and restored on a schedule by whoever runs
	// it. The server's part is to say so — anything written here is
	// going to be erased, and a caller that does not know that may
	// curate into it.
	Sandbox bool

	// PublicReadOnly is the posture for a deployment anyone may reach: a
	// demo, or a reference-only copy handed out (design doc 0042). It
	// reads no identity at all — the Authorization header is ignored,
	// because without Cloud Run IAM in front nothing verified its
	// signature and believing it would let any caller name any person;
	// delegation is ignored for the same reason; every caller is
	// human:anonymous and none is refused.
	//
	// It implies ReadOnly and cannot be separated from it. Not reading
	// provenance is only defensible because nothing is written, so a
	// deployment that is publicly readable and writable is not a
	// configuration this program accepts — and since 0060 it is not one
	// anybody can write down either: OCHAKAI_MODE=public is one word, and
	// there is no second variable to disagree with it.
	PublicReadOnly bool

	// GCSBucket names the bucket holding file bytes as GCS objects
	// (blob/<sha256>, design doc 0013). Auth is ADC. When empty,
	// files are unsupported — markdown concepts only.
	GCSBucket string

	// RecordMisses keeps the searches that found nothing, with the query
	// as it was typed (design doc 0051 §3.4). It is the one thing
	// ochakai stores that a caller did not choose to curate, so it has
	// an off switch — OCHAKAI_RECORD_MISSES=false — and it is off by
	// construction on a public deployment, which reads no identity and
	// would be keeping strangers' questions where every other stranger
	// can read them.
	//
	// Default on: the list of unanswered questions is what tells a
	// curator what to write next, and a measurement nobody switches on
	// is a measurement nobody has.
	RecordMisses bool

	// Embedding is nil when semantic search is off. It is filled from
	// the model resource name in OCHAKAI_EMBEDDINGS here, and by
	// EnableDiscoveredEmbedding when the deployment is running on Google
	// Cloud and named nothing — semantic search is the default there
	// (design doc 0147 §1).
	Embedding *EmbeddingConfig

	// EmbeddingsOff says the deployment refuses semantic search it would
	// otherwise get (OCHAKAI_EMBEDDINGS=off, design doc 0147 §2). It is
	// not the same as naming nothing, which means "discover it": this is
	// the one way to run lexical-only on Google Cloud, and it is what a
	// deployment sets when it wants no Vertex AI call made on its behalf
	// at all.
	EmbeddingsOff bool

	// Agent is nil on a deployment with no agent, which is the default
	// (design doc 0142 §5). OCHAKAI_AGENT names the model: a Vertex AI
	// model resource name says where, and a bare model id is run in the
	// project and region this process is deployed to.
	Agent *AgentConfig

	// OAuthClientID is the web application client the page signs a person
	// in with, to read BigQuery as that person: to run a query the agent
	// proposed (design doc 0142 §4), and to read a dataset's schema into
	// draft table concepts (design doc 0148). Empty means the team web UI
	// reads no warehouse — `ochakai ui` does it through its proxy. A public
	// identifier, not a secret: it travels to every browser that opens the
	// page. It does not need the agent: reading a schema asks no model.
	OAuthClientID string
	// BigQueryProject is the project a query the page runs is billed to
	// (OCHAKAI_BIGQUERY_PROJECT). Empty means each person names their
	// own: which project a person may start a job in is an operator's
	// fact, and asking everybody who reads an answer to know it is asking
	// the one person the agent exists for to know the most.
	BigQueryProject string
}

// AgentConfig is the generative model behind the agent. Unlike an
// embedding it is never discovered: the default is off, and a deployment
// that names one has asked for it — so a model that does not answer
// stops the start rather than being quietly dropped.
type AgentConfig struct {
	// Project and Location are empty when the deployment named a bare
	// model id; the start fills them from the metadata server.
	Project  string
	Location string
	Model    string
}

// EmbeddingConfig enables hybrid search via Vertex AI embeddings
// (ADC auth, no API keys); see design doc 0147 §1.1.
// Model gemini-embedding-2 (locations global/us/eu) also embeds image
// and PDF files for search (design doc 0147 §5).
type EmbeddingConfig struct {
	Project  string
	Location string // e.g. "us-central1"; "global" for gemini-embedding-2
	Model    string // e.g. "gemini-embedding-001" or "gemini-embedding-2"
	Dim      int    // output dimensionality stored in pgvector
	// Discovered records that this is the product's default rather than
	// something the deployment wrote down: the project came off the
	// metadata server, and the model and location are ochakai's own. It
	// decides what a failure means — a deployment that named a model
	// asked for semantic search and is told when it is not there, while
	// a discovered one falls back to lexical search rather than refusing
	// to start (design doc 0147 §1.3).
	Discovered bool
}

// envBool reads a variable that is true or false, or def when it is unset.
// Any other spelling is an error rather than def: OCHAKAI_RECORD_MISSES=off
// left the recording on, for an operator who had just turned it off.
func envBool(name string, def bool) (bool, error) {
	switch v := os.Getenv(name); v {
	case "":
		return def, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s is %q; it takes true or false, or is unset for the default (%t)", name, v, def)
	}
}

// splitList parses a comma-separated env var, dropping blanks.
func splitList(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Mode is what a deployment is, as one word. The postures are exclusive
// by construction rather than by rule: three booleans could spell a
// combination that had to be rejected at startup, and two more that had
// to be silently corrected, while a mode can only be one of these
// (design doc 0060).
//
// The two axes underneath are whether the caller is identified and
// whether anyone may write, and each spelling below is one cell of that
// square. The fourth cell — anonymous and writable — is ModeDev, which
// says in its name that it is not for a deployment.
const (
	// ModeDefault is the empty value: Cloud Run IAM decides who reaches
	// the deployment, and whoever reaches it can read and write
	// (design doc 0002).
	ModeDefault = ""
	// ModeReadOnly serves knowledge without changing it. The caller is
	// still identified; every write is refused, including the
	// operator's (design doc 0040).
	ModeReadOnly = "read-only"
	// ModePublic is the posture for a deployment anyone may reach. It
	// reads no identity at all and refuses every write (design doc
	// 0042).
	ModePublic = "public"
	// ModeDev disables authentication for local development: every
	// request acts as human:anonymous and writes are allowed. Never on a
	// deployment.
	ModeDev = "dev"
	// ModeSandbox is the fourth cell of the square deployed on purpose:
	// anonymous and writable, reachable by anyone, and **disposable**
	// (design doc 0087). It exists so the loop this product is about —
	// draft, ruling, outcome — can be tried without standing up a
	// database, which the read-only demo could never show.
	//
	// It is not ModeDev under another name. dev says in its own
	// documentation that it is not for a deployment, and an operator
	// reading a config cannot tell an accident from an intent; a word of
	// its own can be granted allUsers deliberately, and — the part that
	// matters — it makes the impermanence something the product says
	// rather than something a README hopes was read. A sandbox that does
	// not announce itself steals the work somebody curated into it.
	ModeSandbox = "sandbox"
)

// Modes is every spelling OCHAKAI_MODE takes, for the error that lists
// them.
var Modes = []string{ModeReadOnly, ModePublic, ModeDev, ModeSandbox}

// Anonymous reports whether no identity is read from the request at all:
// the Authorization header is ignored, delegation is ignored, and every
// caller is human:anonymous. Both postures anyone may reach answer yes,
// for the same reason — nothing in front of the process verified a
// token, so believing one would let any caller name any person (design
// docs 0042 §2.2, 0087 §3).
//
// Derived rather than stored, and that is the point: a field would be
// one more thing a hand-built config could set inconsistently, which is
// the class of mistake one word for the posture exists to remove
// (design doc 0060).
func (c *Config) Anonymous() bool { return c.PublicReadOnly || c.Sandbox }

// Known is every OCHAKAI_-prefixed variable ochakai reads, the server's
// and the CLI's in one list: unknownVars below reads a process
// environment, which does not say which half of the binary is about to
// run, and a shell that exported OCHAKAI_URL for the client is not a
// misconfigured server.
//
// Written out here and checked against the source rather than trusted —
// TestConfigKnowsEveryVariableTheSourceReads reads the os.Getenv calls
// back out of the non-test Go and fails when the two disagree (design
// doc 0035). PORT and NO_COLOR are absent on purpose: this list is
// ochakai's own namespace, and the two spellings it borrows belong to
// Cloud Run and to every program that reads NO_COLOR.
var Known = []string{
	"OCHAKAI_ADMINS",
	"OCHAKAI_AGENT",
	"OCHAKAI_BIGQUERY_PROJECT",
	"OCHAKAI_DATABASE_URL",
	"OCHAKAI_DB_IAM_AUTH",
	"OCHAKAI_DELEGATING_CALLERS",
	"OCHAKAI_EMBEDDINGS",
	"OCHAKAI_GCS_BUCKET",
	"OCHAKAI_IAP_AUDIENCE",
	"OCHAKAI_MODE",
	"OCHAKAI_OAUTH_CLIENT_ID",
	"OCHAKAI_OIDC_AUDIENCE",
	"OCHAKAI_OIDC_ISSUER",
	"OCHAKAI_PRODUCER",
	"OCHAKAI_RECORD_MISSES",
	"OCHAKAI_URL",
}

// KnownElsewhere is the rest of the answer to "does ochakai read this?":
// names nothing in the binary reads, because the reader ochakai ships for
// them is not Go. OCHAKAI_RECALL_LIMIT is the recall hook in
// examples/claude-code (and this repository's own copy under .claude);
// OCHAKAI_ID_TOKEN is the python job in examples/bigquery-catalog.
//
// They belong here for the reason OCHAKAI_URL belongs in Known, which no
// server reads either: a shell that exported a variable for something
// ochakai ships is not a misconfigured deployment, and a start that
// refuses it names ochakai's own documentation as a mistake. The refusal
// matches the namespace by prefix while Known is built from the calls in
// the Go, and that difference is exactly the gap these two fall into.
//
// A prefix would have been the cheaper carve-out and is the wrong shape
// here: OCHAKAI_RECALL_LMIT typed one letter short would go through it,
// which is the failure design doc 0112 exists to catch, and
// OCHAKAI_ID_TOKEN has no prefix to sit behind. So this is a list, read
// back out of the shipped readers rather than trusted —
// TestConfigKnowsWhatTheShippedReadersRead fails when the two disagree
// (design doc 0035, the habit Known already gets, extended past Go).
//
// The error message stays the Known list alone. What an operator is
// configuring when a start refuses them is a server, and a hook's
// variable offered as a suggestion there would be a worse answer than
// none.
var KnownElsewhere = []string{
	"OCHAKAI_ID_TOKEN",
	"OCHAKAI_RECALL_LIMIT",
}

// namespace is the prefix ochakai claims, and testPrefix is the part of
// it this repository's own harness keeps: OCHAKAI_TEST_DATABASE_URL and
// OCHAKAI_TEST_SMOKE_REQUIRED are exported across `scripts/check --db`
// and CI's browser smoke, so a process started under one must not read it
// as a misconfiguration. Nothing the program ships reads anything under
// testPrefix, which TestNothingShippedReadsATestVariable holds — the
// exception is checked rather than named and trusted.
const (
	namespace  = "OCHAKAI_"
	testPrefix = "OCHAKAI_TEST_"
)

// unknownVars names every variable in ochakai's namespace that ochakai
// does not read, in the order they would be listed back to an operator.
// environ is passed in rather than read here so a test can hand it one.
func unknownVars(environ []string) []string {
	known := make(map[string]bool, len(Known)+len(KnownElsewhere))
	for _, name := range Known {
		known[name] = true
	}
	for _, name := range KnownElsewhere {
		known[name] = true
	}
	var unknown []string
	for _, kv := range environ {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(name, namespace) ||
			strings.HasPrefix(name, testPrefix) || known[name] {
			continue
		}
		unknown = append(unknown, name)
	}
	sort.Strings(unknown)
	return unknown
}

// CheckEnv fails when the environment carries a variable in ochakai's
// namespace that ochakai does not read, for the reason design doc 0064
// §2 refuses an unrecognized query parameter: until now a deployment
// that misspelled a variable, or kept one a fold retired, started in the
// posture it had not asked for and said nothing. Every name is listed at
// once, so a deployment carrying two of them is one redeploy rather than
// two (design doc 0112).
//
// Exported because the two commands configured by environment are two
// processes: serve reaches it through FromEnv below, and serve-ui — which
// has no Config — calls it directly. The CLI does not: a client reads a
// wrong OCHAKAI_URL and says which instance it is talking to, where a
// server reads a wrong posture and serves it for months.
func CheckEnv() error {
	unknown := unknownVars(os.Environ())
	if len(unknown) == 0 {
		return nil
	}
	return fmt.Errorf("ochakai does not read %s; it reads %s",
		strings.Join(unknown, ", "), strings.Join(Known, " / "))
}

func FromEnv() (*Config, error) {
	if err := CheckEnv(); err != nil {
		return nil, err
	}
	dbIAMAuth, err := envBool("OCHAKAI_DB_IAM_AUTH", false)
	if err != nil {
		return nil, err
	}
	// The only default-on boolean here.
	recordMisses, err := envBool("OCHAKAI_RECORD_MISSES", true)
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		Addr:        ":" + envOr("PORT", "8080"),
		DatabaseURL: os.Getenv("OCHAKAI_DATABASE_URL"),
		DBIAMAuth:   dbIAMAuth,
		Admins:      splitList(os.Getenv("OCHAKAI_ADMINS")),
		Delegators:  splitList(os.Getenv("OCHAKAI_DELEGATING_CALLERS")),
		GCSBucket:   os.Getenv("OCHAKAI_GCS_BUCKET"),
		OIDCIssuer:  os.Getenv("OCHAKAI_OIDC_ISSUER"),

		OIDCAudience: os.Getenv("OCHAKAI_OIDC_AUDIENCE"),
		RecordMisses: recordMisses,
	}
	switch mode := os.Getenv("OCHAKAI_MODE"); mode {
	case ModeDefault:
	case ModeReadOnly:
		cfg.ReadOnly = true
	case ModePublic:
		// The implication is spelled here rather than checked: there is
		// no way to ask for the public posture and not get read-only, so
		// the dangerous combination never exists to be rejected (design
		// doc 0042 §2.1).
		cfg.PublicReadOnly = true
		cfg.ReadOnly = true
		// Same shape, same reason: a public deployment reads no identity
		// (0042 §2.2), so it does not keep what its callers typed either
		// — and OCHAKAI_RECORD_MISSES=true alongside does not turn it
		// back on (design doc 0051 §3.4).
		cfg.RecordMisses = false
	case ModeDev:
		cfg.InsecureDev = true
	case ModeSandbox:
		// Anonymous like public, writable like the default. The
		// anonymity is spelled here rather than checked, as public's
		// read-only is (design doc 0042 §2.1): there is no way to ask
		// for a sandbox and get a deployment that records who wrote
		// what, so the combination that would be wrong never exists.
		cfg.Sandbox = true
		// And it keeps nothing its visitors typed, for public's reason
		// (0042 §2.2, 0051 §3.4): a deployment that does not identify
		// its callers does not collect what strangers asked it.
		cfg.RecordMisses = false
	default:
		// Not a posture, and guessing at one is the wrong way to be
		// wrong: a deployment that misspelled "read-only" and got a
		// writable one would find out from its knowledge, not from its
		// logs (design doc 0060 §2.3).
		return nil, fmt.Errorf("OCHAKAI_MODE is %q; it takes %s, or is unset for the default posture",
			mode, strings.Join(Modes, " / "))
	}
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("OCHAKAI_DATABASE_URL is required")
	}
	for _, a := range cfg.Admins {
		// Refused at startup rather than left to never match: an
		// administrator spelled "tanaka@example.co.jp" instead of
		// "human:tanaka@example.co.jp" is a deployment whose operator
		// believes they have access and finds out from a 404 (design
		// doc 0109 §3).
		if !domain.ValidPrincipal(a) {
			return nil, fmt.Errorf("OCHAKAI_ADMINS has %q; spell each one human:<name>, process:<name>, or %q",
				a, domain.AnyPrincipal)
		}
	}
	for _, d := range cfg.Delegators {
		// The same failure from the other side: this list takes the bare
		// identity a caller authenticates as, so an entry spelled the way
		// OCHAKAI_ADMINS wants it would match nobody, and every request
		// that application forwards would be a 403.
		if kind, name, ok := strings.Cut(d, ":"); ok && domain.ValidActorKind(kind) {
			return nil, fmt.Errorf("OCHAKAI_DELEGATING_CALLERS has %q; it takes the caller's identity without the kind: %q", d, name)
		}
	}

	switch v := os.Getenv("OCHAKAI_EMBEDDINGS"); v {
	case "", embeddingsOn:
	case embeddingsOff:
		cfg.EmbeddingsOff = true
	default:
		// The third form is a model resource name, and anything that is
		// not one of the three is a startup error. Guessing is the wrong
		// way to be wrong here twice over: a deployment that spelled the
		// refusal "false" would pay Vertex AI for every write it asked
		// not to make, and one that misspelled a model would find out
		// from its search results rather than from its logs (design doc
		// 0147 §2).
		e, err := embeddingFromResourceName(v)
		if err != nil {
			return nil, err
		}
		cfg.Embedding = e
	}

	switch v := strings.TrimSpace(os.Getenv("OCHAKAI_AGENT")); v {
	case "":
	default:
		a, err := agentFromName(v)
		if err != nil {
			return nil, err
		}
		if cfg.Anonymous() {
			// An anonymous caller would be spending the operator's model
			// on nobody's behalf, and nothing it asked could be
			// attributed (design doc 0142 §5).
			return nil, fmt.Errorf("OCHAKAI_AGENT cannot be combined with OCHAKAI_MODE=%s: that posture reads no identity, and the agent answers somebody",
				os.Getenv("OCHAKAI_MODE"))
		}
		cfg.Agent = a
	}
	// Neither of the two below needs the agent. The page reads BigQuery as
	// the person for two things — a query the agent proposed, and a
	// dataset's schema to seed from (design doc 0148) — and the second
	// asks no model.
	if id := strings.TrimSpace(os.Getenv("OCHAKAI_OAUTH_CLIENT_ID")); id != "" {
		if !strings.HasSuffix(id, ".apps.googleusercontent.com") {
			return nil, fmt.Errorf("OCHAKAI_OAUTH_CLIENT_ID is %q; it takes a Google OAuth web client id, <number>-<id>.apps.googleusercontent.com", id)
		}
		cfg.OAuthClientID = id
	}
	if p := strings.TrimSpace(os.Getenv("OCHAKAI_BIGQUERY_PROJECT")); p != "" {
		if !bigQueryProject.MatchString(p) {
			return nil, fmt.Errorf("OCHAKAI_BIGQUERY_PROJECT is %q; it takes a Google Cloud project id, such as my-project", p)
		}
		cfg.BigQueryProject = p
	}

	// The pair is refused at startup rather than half-honoured: an
	// issuer with no audience accepts tokens minted for other services,
	// and an audience with no issuer authenticates nothing while looking
	// configured. Both are the shape of failure design doc 0027 §5.2
	// refuses — a deployment that believes it is authenticating must not
	// find out otherwise from an audit.
	if (cfg.OIDCIssuer == "") != (cfg.OIDCAudience == "") {
		return nil, fmt.Errorf(
			"OCHAKAI_OIDC_ISSUER and OCHAKAI_OIDC_AUDIENCE are set together or not at all (design doc 0086)")
	}
	if cfg.OIDCIssuer != "" && (cfg.InsecureDev || cfg.Anonymous()) {
		// Both of those postures answer "who is calling" without reading
		// anything, so an issuer beside them is a configuration that
		// says two different things. Naming the conflict is the whole
		// reason OCHAKAI_MODE became one word (design doc 0060).
		return nil, fmt.Errorf(
			"OCHAKAI_OIDC_ISSUER cannot be combined with OCHAKAI_MODE=%s: that posture reads no identity",
			os.Getenv("OCHAKAI_MODE"))
	}
	if cfg.OIDCIssuer != "" && slices.Contains(cfg.Delegators, "*") {
		// A deployment that verifies its own tokens can be reached by
		// anybody the issuer signs in — the Claude connector's shape
		// (design doc 0151). "*" there would let every such person send
		// Ochakai-On-Behalf-Of and be recorded as anyone they like
		// (0116 §5). Name the delegating callers one by one instead.
		return nil, fmt.Errorf(
			"OCHAKAI_DELEGATING_CALLERS=* cannot be combined with OCHAKAI_OIDC_ISSUER: every caller the issuer verifies could name anyone as the author; list the delegating callers instead (design doc 0151)")
	}
	return cfg, nil
}

// Embedding spellings OCHAKAI_EMBEDDINGS takes besides a Vertex AI model
// resource name (design doc 0147 §2).
const (
	embeddingsOn  = "on"
	embeddingsOff = "off"
)

// The product's own choice of model and location, used wherever nobody
// named one — for a base made since design doc 0147. gemini-embedding-2
// takes images and PDFs and a window four times as wide, and it answers
// only in global (and the us/eu multi-regions), so choosing it chose
// where the text goes as well, which is why the location is a constant
// here and not the discovered region.
const (
	defaultEmbeddingModel    = "gemini-embedding-2"
	defaultEmbeddingLocation = "global"
)

// regionalEmbeddingModel is the default a base made before that keeps,
// in the region the deployment runs in (design doc 0147 §1.2). Moving such
// a base would strand every vector it holds in a space nothing queries
// and send its text somewhere it has never gone, so the move is left to
// the operator to name.
const regionalEmbeddingModel = "gemini-embedding-001"

// embeddingResourceForm is the third spelling, quoted back in every error
// that refuses one.
const embeddingResourceForm = "projects/<project>/locations/<location>/publishers/google/models/<model>"

// bigQueryProject is a Google Cloud project id: the six to thirty
// characters Google allows, optionally behind the domain a legacy
// domain-scoped project carries (example.com:my-project). Checked here
// so a typo stops the start instead of every person's first query.
var bigQueryProject = regexp.MustCompile(`^([a-z][a-z0-9.-]*:)?[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

// agentFromName reads OCHAKAI_AGENT: a Vertex AI model resource name, or
// a bare model id to run where this process runs. A model is not checked
// against a list here, as an embedding's is — there is no width to get
// wrong, and whether the region carries it is the probe's answer at start.
func agentFromName(v string) (*AgentConfig, error) {
	switch strings.ToLower(v) {
	case "off", "false", "0", "no", "none":
		// Read as a model id, this would stop the start with a 404 from
		// Vertex AI about a model named "off" — true, and no help.
		return nil, fmt.Errorf("OCHAKAI_AGENT is %q; the agent is off by default, so leave it unset to keep it off", v)
	}
	if !strings.Contains(v, "/") {
		return &AgentConfig{Model: v}, nil
	}
	p := strings.Split(v, "/")
	if len(p) != 8 || p[0] != "projects" || p[2] != "locations" ||
		p[4] != "publishers" || p[5] != "google" || p[6] != "models" ||
		p[1] == "" || p[3] == "" || p[7] == "" {
		return nil, fmt.Errorf("OCHAKAI_AGENT is %q; it takes a model id such as gemini-2.5-flash, or a Vertex AI model resource name (%s)",
			v, embeddingResourceForm)
	}
	return &AgentConfig{Project: p[1], Location: p[3], Model: p[7]}, nil
}

// embeddingFromResourceName reads the one spelling that carries a project,
// a location and a model at once — the Vertex AI model resource name, the
// same string the API is called with. A deployment that writes it has
// asked for semantic search by name, so Discovered stays false and a
// Vertex AI that does not answer stops the start (design doc 0147 §1.3).
func embeddingFromResourceName(v string) (*EmbeddingConfig, error) {
	unreadable := fmt.Errorf("OCHAKAI_EMBEDDINGS is %q; it takes %q, %q, or a Vertex AI model resource name (%s)",
		v, embeddingsOn, embeddingsOff, embeddingResourceForm)
	p := strings.Split(v, "/")
	if len(p) != 8 || p[0] != "projects" || p[2] != "locations" ||
		p[4] != "publishers" || p[5] != "google" || p[6] != "models" ||
		p[1] == "" || p[3] == "" || p[7] == "" {
		return nil, unreadable
	}
	// The dimension is the model's, not the deployment's: ochakai carries
	// one per model it knows, and for a model it does not know it has no
	// width to ask for (design doc 0147 §3).
	dim, ok := embed.Dimension(p[7])
	if !ok {
		return nil, fmt.Errorf("OCHAKAI_EMBEDDINGS names the model %q, which ochakai does not know a vector width for; it knows %s",
			p[7], strings.Join(embed.Models(), " / "))
	}
	return &EmbeddingConfig{Project: p[1], Location: p[3], Model: p[7], Dim: dim}, nil
}

// EnableDiscoveredEmbedding turns semantic search on for a deployment
// nobody configured — it is running on Google Cloud, and that is where
// embeddings are the default (design doc 0147 §1). What discovery
// supplies is the project, and for an older base the region too; the
// model and the width that follows from it are the product's own.
//
// Which default applies is the base's, not the binary's: a base made
// before gemini-embedding-2 became the default keeps gemini-embedding-001
// in the region it runs in (design doc 0147 §1.2). That older default needs
// the region, and a region nobody could read leaves it to be asked for by
// name rather than filled in — where the text goes is not this
// function's call to make on an operator's behalf.
//
// A deployment that set OCHAKAI_EMBEDDINGS=off never reaches here, and
// one that named a model keeps it.
func (c *Config) EnableDiscoveredEmbedding(project, region string, olderBase bool) {
	if c.EmbeddingsOff || c.Embedding != nil || project == "" {
		return
	}
	model, location := defaultEmbeddingModel, defaultEmbeddingLocation
	if olderBase {
		if region == "" {
			return
		}
		model, location = regionalEmbeddingModel, region
	}
	// Known by construction: TestTheDefaultModelsHaveAWidth holds it.
	dim, _ := embed.Dimension(model)
	c.Embedding = &EmbeddingConfig{
		Project:    project,
		Location:   location,
		Model:      model,
		Dim:        dim,
		Discovered: true,
	}
}

// DiscoverVertex names the Google Cloud project and region this process
// is running in, or "", "" when it is not running on Google Cloud. The
// answers come from the metadata server, which is the same source Cloud
// SQL IAM auth already takes its access token from — no configuration,
// and nothing to hold (design doc 0003).
//
// The region is half the answer because it decides where the text goes:
// ochakai embeds in the region it was deployed to, so a deployment in
// asia-northeast1 does not send concept bodies and search queries to
// another continent to have them embedded (design doc 0147 §1.2).
//
// Together they say where ochakai runs, not what it may do there:
// whether the service identity can call Vertex AI, and whether the model
// exists in that region at all, is one answer given by the probe at
// startup (design doc 0147 §1.3).
func DiscoverVertex(ctx context.Context) (project, region string) {
	if !metadata.OnGCE() {
		return "", ""
	}
	project, err := metadata.ProjectIDWithContext(ctx)
	if err != nil {
		return "", ""
	}
	return project, discoverRegion(ctx)
}

// discoverRegion reads the region out of the metadata server, or ""
// when it cannot be read. Cloud Run — the deployment this project
// documents (design doc 0003) — answers `instance/region` with
// projects/<number>/regions/<region>. A GCE VM has no such key and
// answers `instance/zone` with projects/<number>/zones/<region>-<letter>
// instead, so the zone's last segment is dropped to get back to a
// region.
func discoverRegion(ctx context.Context) string {
	if v, err := metadata.GetWithContext(ctx, "instance/region"); err == nil {
		if r := v[strings.LastIndex(v, "/")+1:]; r != "" {
			return r
		}
	}
	zone, err := metadata.ZoneWithContext(ctx)
	if err != nil {
		return ""
	}
	if i := strings.LastIndex(zone, "-"); i > 0 {
		return zone[:i]
	}
	return ""
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
