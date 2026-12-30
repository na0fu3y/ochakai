package httpauth

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Off Google Cloud there were two postures and neither is a deployment:
// `dev`, which authenticates nobody, and `read-only`, which authenticates
// nobody and refuses every write. Everything in between rested on Cloud
// Run's IAM check having already happened in front of the process —
// which is why the token is parsed and not verified on that path.
//
// This is the second way to answer "who is calling", for a deployment
// that has an OpenID Connect issuer of its own: Entra, Okta, Auth0,
// Keycloak, Google. The issuer's public keys verify the token, and
// **no secret is introduced** — signature verification reads public
// keys over HTTPS, so the property design docs 0065 and 0003 protect
// (nothing to issue, nothing to rotate) is intact. What changes is
// where the check happens: in front of the process on Cloud Run, inside
// it here.
//
// Two things this deliberately does not become. It is not
// authorization — whoever the issuer vouches for can read and write
// everything, or what the directory grants name once there are any
// (0109), exactly as on Cloud Run (0065 §1). And it is not a
// second embedding provider: semantic search is Vertex AI or nothing
// (0147), so a deployment off Google Cloud is lexical-only, which since
// migration 0036 means Japanese terms are looked up in an index rather
// than scanned for — a smaller search, not a broken one.

// Verifier checks a bearer token and answers with the claims ochakai
// records. Config holds one when a deployment configured an issuer;
// nil means Cloud Run verified the caller before the process saw it.
type Verifier interface {
	// Verify returns the identity in a token it accepts, and an error
	// naming what failed otherwise. The error reaches the caller, so it
	// says what an operator can act on and nothing about key material.
	Verify(ctx context.Context, token string) (Identity, error)
}

// Identity is what a verified token yields: a name, and whether it
// belongs to a person or to a process.
type Identity struct {
	Name    string
	Machine bool

	// Unvouched marks a machine whose token says nothing about whether
	// this deployment let it in: its issuer signs for machines in
	// everybody's projects, for whatever audience they ask. callerFrom
	// admits one only when the operator named it.
	Unvouched bool
}

// openIssuers sign a token for any machine on the platform, with the
// audience that machine asks for: a service account in any Google Cloud
// project, a workflow in any GitHub repository, a job in any GitLab.com
// project, a job or a run in any Buildkite, HCP Terraform or CircleCI
// organization. From these the audience is no evidence that the caller
// has anything to do with this deployment, and nor is the OAuth consent
// screen, which a machine never passes. An issuer that signs for one
// organization is not here: its own (Entra, Okta, Keycloak), or the one a
// platform gives each customer, as Bitbucket does and CircleCI does by
// default (https://oidc.circleci.com/org/<id>).
var openIssuers = map[string]bool{
	GoogleIssuer: true,
	"https://token.actions.githubusercontent.com": true,
	"https://gitlab.com":                          true,
	"https://agent.buildkite.com":                 true,
	"https://app.terraform.io":                    true,
	"https://app.eu.terraform.io":                 true,
	"https://oidc.circleci.com":                   true,
}

// googleClientSuffix ends the ID of every OAuth client Google registers.
const googleClientSuffix = ".apps.googleusercontent.com"

// OIDC verifies tokens against one issuer's published keys.
type OIDC struct {
	issuer   string
	audience string
	client   *http.Client

	mu      sync.Mutex
	keys    *jose.JSONWebKeySet
	fetched time.Time // when keys arrived
	tried   time.Time // when keys were last asked for, answered or not
	failed  error     // why the last ask failed, while no keys are held
	jwksURI string

	// now is the clock the key cache reads; tests stand in for it.
	now func() time.Time

	// noEmail carries the one warning of design doc 0116.
	noEmail sync.Once

	// google verifies Google's opaque access tokens, and is set only
	// when the issuer is Google's (design doc 0151).
	google *googleAccess
}

// NewOIDC builds a verifier for an issuer and the audience this
// deployment answers to. Both are required: without the audience, a
// token the same issuer minted for a different service would be
// accepted here, which is the confused deputy the aud claim exists to
// prevent.
//
// Nothing is fetched yet. A deployment must start without depending on
// the issuer answering — the keys arrive with the first request that
// needs them, and an issuer that is down is a 401 with a reason rather
// than a container that will not boot.
func NewOIDC(issuer, audience string) (*OIDC, error) {
	if issuer == "" || audience == "" {
		return nil, fmt.Errorf("OIDC needs both an issuer and an audience")
	}
	if !strings.HasPrefix(issuer, "https://") {
		// http:// would make the keys spoofable by anyone on the path,
		// which is the whole of what this verifies with.
		return nil, fmt.Errorf("OIDC issuer must be https://, got %q", issuer)
	}
	o := &OIDC{
		issuer:   strings.TrimSuffix(issuer, "/"),
		audience: audience,
		client:   &http.Client{Timeout: 10 * time.Second},
		now:      time.Now,
	}
	if o.issuer == GoogleIssuer {
		o.google = newGoogleAccess(audience, o.client)
	}
	return o, nil
}

// signatureAlgorithms is the allowlist. Asymmetric only: a symmetric
// algorithm verifies with the same secret it signs with, so accepting one
// would mean holding a secret — the thing this design refuses — and
// "none" is the classic forgery. go-jose requires the list, which is why
// the refusal is a declaration rather than a check somebody has to
// remember to write.
var signatureAlgorithms = []jose.SignatureAlgorithm{
	jose.RS256, jose.RS384, jose.RS512,
	jose.ES256, jose.ES384, jose.ES512,
	jose.PS256, jose.PS384, jose.PS512,
}

func (o *OIDC) Verify(ctx context.Context, token string) (Identity, error) {
	if token == "" {
		return Identity{}, fmt.Errorf("no bearer token (this deployment authenticates with OIDC issuer %s)", o.issuer)
	}
	// Google signs people in with opaque access tokens, which carry no
	// signature to check here; Google says what they mean (0151). Every
	// other issuer's token is a JWT, and a non-JWT from one is refused
	// below as it always was.
	if o.google != nil && opaque(token) {
		id, byEmail, err := o.google.verify(ctx, token)
		if err != nil {
			return Identity{}, err
		}
		if !byEmail {
			o.sayTheDowngrade(id.Name)
		}
		return id, nil
	}
	parsed, err := jwt.ParseSigned(token, signatureAlgorithms)
	if err != nil {
		return Identity{}, fmt.Errorf("token is not a signed JWT this deployment accepts: %w", err)
	}
	keys, err := o.keySet(ctx, false)
	if err != nil {
		return Identity{}, err
	}
	var claims struct {
		jwt.Claims
		Email         string `json:"email"`
		EmailVerified *bool  `json:"email_verified"`
		// AuthorizedParty is who asked the issuer for the token.
		AuthorizedParty string `json:"azp"`
	}
	err = parsed.Claims(keys, &claims)
	if err != nil {
		// An unknown key is the ordinary case, not an attack: issuers
		// rotate. Refetch once, then believe the answer.
		fresh, ferr := o.keySet(ctx, true)
		if ferr != nil {
			return Identity{}, ferr
		}
		if err = parsed.Claims(fresh, &claims); err != nil {
			return Identity{}, fmt.Errorf("token signature does not verify against %s's published keys", o.issuer)
		}
	}
	// Issuer, audience and expiry, with a minute of leeway for clock
	// skew — the same tolerance every OIDC library takes, and small
	// enough that an expired token is not usefully replayable.
	if err := claims.Validate(jwt.Expected{
		Issuer:      o.issuer,
		AnyAudience: jwt.Audience{o.audience},
		Time:        time.Now(),
	}); err != nil {
		return Identity{}, fmt.Errorf("token rejected: %w (this deployment expects issuer %q and audience %q)",
			err, o.issuer, o.audience)
	}
	id, byEmail := identityFrom(claims.Email, claims.EmailVerified, claims.Subject)
	// The email alone does not make a Google token a person's: a service
	// account that its own Workspace lets act for its users asks in a
	// user's name. Google signs a person in through an OAuth client, and
	// then that client is the authorized party; a service account's token
	// names the account.
	if o.google != nil && !strings.HasSuffix(claims.AuthorizedParty, googleClientSuffix) {
		id.Machine = true
	}
	// Not on the access-token path above: Google issues those to an OAuth
	// client somebody signed in through, so the audience there is
	// evidence.
	id.Unvouched = id.Machine && openIssuers[o.issuer]
	if !byEmail && !id.Unvouched {
		o.sayTheDowngrade(claims.Subject)
	}
	return id, nil
}

// sayTheDowngrade warns the first time this process records a caller as
// a process for want of a verified email (design doc 0116).
//
// 0065 §3 refuses a silent downgrade at the delegation door — an
// application that believes it is writing under its users' names, and
// finds out months later that every entry carries one service account's.
// This is the same thing one door over: an issuer that leaves email in
// the ID token rather than the access token records every person as
// `process:<sub>`, and nothing fails.
//
// It is not a refusal, because a machine's token legitimately has this
// shape and there is nothing here that tells the two apart (0086 §4).
// It is said once for the same reason: in a deployment whose callers are
// machines, the correct configuration would otherwise raise the alarm on
// every request, and an alarm that always rings tells nobody anything.
func (o *OIDC) sayTheDowngrade(subject string) {
	o.noEmail.Do(func() {
		slog.Default().Warn("a verified token carried no email; recording the caller as a process",
			"issuer", o.issuer, "subject", subject)
	})
}

// identityFrom decides what a verified token is recorded as, and says
// whether the name came from an email — which is what separates a person
// this issuer vouched for from a subject nobody can read (0116).
//
// An email the issuer says it verified is the name a person is known by,
// and it reads the same way as the Cloud Run path's. An unverified email
// is not used at all: an issuer that will not vouch for the address has
// told us the claim is the user's own text, and provenance built on that
// is a name anybody can take. Everything else is recorded by subject,
// which is what a machine's token carries.
func identityFrom(email string, verified *bool, subject string) (Identity, bool) {
	if email != "" && (verified == nil || *verified) {
		// Absent email_verified is treated as verified: several issuers
		// omit it for accounts they own outright, and refusing those
		// would leave the common enterprise case unauthenticatable.
		// A false one is never believed.
		return Identity{Name: email, Machine: strings.HasSuffix(email, ".gserviceaccount.com")}, true
	}
	return Identity{Name: subject, Machine: true}, false
}

// keySet returns the issuer's keys, fetching them when they are missing,
// stale, or when force says a rotation may have happened.
func (o *OIDC) keySet(ctx context.Context, force bool) (*jose.JSONWebKeySet, error) {
	const ttl = time.Hour
	o.mu.Lock()
	defer o.mu.Unlock()
	now := o.now()
	if o.keys != nil {
		if !force && now.Sub(o.fetched) < ttl {
			return o.keys, nil
		}
		// Asking again is rate-limited to once a minute, counted from
		// the last time anything was asked: an unknown kid is otherwise
		// a way for anyone who can reach this deployment to make it
		// hammer the issuer, one request per forged token — and an
		// issuer that is failing is the one that can least afford it,
		// so a refusal starts the minute as much as an answer does.
		if now.Sub(o.tried) < time.Minute {
			return o.keys, nil
		}
	} else if o.failed != nil && now.Sub(o.tried) < noKeysRetry {
		// Holding no keys yet is no exemption: every request would
		// otherwise ask a failing issuer again. The wait is shorter
		// than the minute above because nobody can sign in until an
		// ask succeeds, and the answer in between is the last refusal.
		return nil, o.failed
	}
	o.tried = now
	keys, err := o.ask(ctx)
	if err != nil {
		if o.keys != nil {
			// Keep serving with what we have: an issuer that is briefly
			// unreachable should not take authentication down with it.
			return o.keys, nil
		}
		o.failed = err
		return nil, err
	}
	o.keys, o.fetched, o.failed = keys, now, nil
	return o.keys, nil
}

// noKeysRetry is how often an issuer is asked for its keys while this
// deployment has never held any (keySet).
const noKeysRetry = 10 * time.Second

// ask discovers the key set's address, once, and fetches the keys.
func (o *OIDC) ask(ctx context.Context) (*jose.JSONWebKeySet, error) {
	if o.jwksURI == "" {
		uri, err := o.discover(ctx)
		if err != nil {
			return nil, err
		}
		o.jwksURI = uri
	}
	return o.fetchKeys(ctx, o.jwksURI)
}

func (o *OIDC) discover(ctx context.Context) (string, error) {
	var doc struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := o.getJSON(ctx, o.issuer+"/.well-known/openid-configuration", &doc); err != nil {
		return "", fmt.Errorf("reading %s's OpenID configuration: %w", o.issuer, err)
	}
	// The document has to agree about who it belongs to, or a redirect
	// has quietly moved which issuer this deployment trusts.
	if strings.TrimSuffix(doc.Issuer, "/") != o.issuer {
		return "", fmt.Errorf("%s's OpenID configuration names issuer %q", o.issuer, doc.Issuer)
	}
	if !strings.HasPrefix(doc.JWKSURI, "https://") {
		return "", fmt.Errorf("%s publishes a non-https jwks_uri", o.issuer)
	}
	return doc.JWKSURI, nil
}

func (o *OIDC) fetchKeys(ctx context.Context, uri string) (*jose.JSONWebKeySet, error) {
	keys := &jose.JSONWebKeySet{}
	if err := o.getJSON(ctx, uri, keys); err != nil {
		return nil, fmt.Errorf("reading %s's public keys: %w", o.issuer, err)
	}
	if len(keys.Keys) == 0 {
		return nil, fmt.Errorf("%s published no keys", o.issuer)
	}
	return keys, nil
}

func (o *OIDC) getJSON(ctx context.Context, url string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, resp.Status)
	}
	// Bounded: this is a document from a host the deployment named, but
	// a stuck or hostile response must not be read into memory forever.
	return json.NewDecoder(&limitedReader{r: resp.Body, n: 1 << 20}).Decode(into)
}

type limitedReader struct {
	r interface{ Read([]byte) (int, error) }
	n int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, fmt.Errorf("document is larger than this deployment will read")
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)
	return n, err
}
