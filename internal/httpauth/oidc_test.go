package httpauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
)

// fakeIssuer is an OpenID Connect issuer: a discovery document, a key
// set, and a signer for minting the tokens a test wants verified.
type fakeIssuer struct {
	url    string
	key    *rsa.PrivateKey
	kid    string
	signer jose.Signer
	client *http.Client

	// jwksAsked counts requests for the key set, answered or not; while
	// jwksDown is set they are answered with a 503.
	jwksAsked atomic.Int32
	jwksDown  atomic.Bool
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	iss := &fakeIssuer{key: key, kid: "test-key-1"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": iss.url, "jwks_uri": iss.url + "/jwks",
		})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		iss.jwksAsked.Add(1)
		if iss.jwksDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
			Key: key.Public(), KeyID: iss.kid, Algorithm: string(jose.RS256), Use: "sig",
		}}})
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	iss.url = srv.URL
	iss.signer, err = jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", iss.kid))
	if err != nil {
		t.Fatal(err)
	}
	// The verifier must reach a server with a test certificate.
	iss.client = srv.Client()
	return iss
}

func (f *fakeIssuer) token(t *testing.T, claims any) string {
	t.Helper()
	s, err := jwt.Signed(f.signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// testAudience is what these deployments answer to; a token minted for
// anything else is one of the refusals below.
const testAudience = "ochakai"

// verifierFor points an OIDC verifier at the fake issuer, over the test
// server's own client so its certificate is trusted.
func verifierFor(t *testing.T, iss *fakeIssuer) *OIDC {
	t.Helper()
	v, err := NewOIDC(strings.Replace(iss.url, "http://", "https://", 1), testAudience)
	if err != nil {
		t.Fatal(err)
	}
	v.issuer = iss.url // the fake speaks https through a test certificate
	v.client = iss.client
	return v
}

func standardClaims(iss *fakeIssuer, audience string) jwt.Claims {
	now := time.Now()
	return jwt.Claims{
		Issuer:   iss.url,
		Subject:  "user-1",
		Audience: jwt.Audience{audience},
		Expiry:   jwt.NewNumericDate(now.Add(time.Hour)),
		IssuedAt: jwt.NewNumericDate(now),
	}
}

func TestOIDCVerifiesAToken(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)
	token := iss.token(t, struct {
		jwt.Claims
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}{standardClaims(iss, "ochakai"), "tanaka@example.co.jp", true})

	id, err := v.Verify(context.Background(), token)
	if err != nil {
		t.Fatalf("a token this issuer signed for this audience should verify: %v", err)
	}
	if id.Name != "tanaka@example.co.jp" || id.Machine {
		t.Errorf("identity = %+v, want the verified email as a person", id)
	}
}

// Each of these is a token somebody could present, and each has to be
// refused for its own reason. A verifier that accepts any of them is not
// authenticating anything.
func TestOIDCRefusals(t *testing.T) {
	iss := newFakeIssuer(t)
	other := newFakeIssuer(t)

	for name, tc := range map[string]struct {
		token func() string
		want  string
	}{
		"another audience": {
			token: func() string { return iss.token(t, standardClaims(iss, "some-other-service")) },
			want:  "audience",
		},
		"another issuer": {
			// Signed by a key this deployment never trusted.
			token: func() string {
				c := standardClaims(other, "ochakai")
				c.Issuer = iss.url // claims to be ours; the signature is not
				return other.token(t, c)
			},
			want: "signature",
		},
		"expired": {
			token: func() string {
				c := standardClaims(iss, "ochakai")
				c.Expiry = jwt.NewNumericDate(time.Now().Add(-2 * time.Hour))
				return iss.token(t, c)
			},
			want: "expired",
		},
		"unsigned": {
			// alg=none, the classic forgery: header and payload with an
			// empty signature.
			token: func() string {
				return "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." +
					"eyJpc3MiOiJodHRwczovL2V4YW1wbGUiLCJhdWQiOiJvY2hha2FpIn0."
			},
			want: "not a signed JWT",
		},
		"empty": {
			token: func() string { return "" },
			want:  "no bearer token",
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := verifierFor(t, iss)
			_, err := v.Verify(context.Background(), tc.token())
			if err == nil {
				t.Fatalf("%s was accepted", name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not say %q, which is what an operator acts on", err, tc.want)
			}
		})
	}
}

// An issuer that will not vouch for an address has said the claim is the
// user's own text. Provenance built on that is a name anybody can take,
// so the subject is recorded instead.
func TestOIDCDoesNotBelieveAnUnverifiedEmail(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)
	token := iss.token(t, struct {
		jwt.Claims
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}{standardClaims(iss, "ochakai"), "someone@example.com", false})

	id, err := v.Verify(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	if id.Name != "user-1" || !id.Machine {
		t.Errorf("identity = %+v, want the subject rather than an email nobody vouched for", id)
	}
}

// A token with no email at all — a machine's — is recorded by subject and
// as a process, so provenance never reads as a person who does not exist.
func TestOIDCRecordsAMachineBySubject(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)
	id, err := v.Verify(context.Background(), iss.token(t, standardClaims(iss, "ochakai")))
	if err != nil {
		t.Fatal(err)
	}
	if id.Name != "user-1" || !id.Machine {
		t.Errorf("identity = %+v, want the subject as a process", id)
	}
}

// The pair is refused where it is written, so a deployment cannot come up
// half-configured — an issuer with no audience accepts tokens minted for
// other services.
func TestNewOIDCRefusesAHalfConfiguredPair(t *testing.T) {
	for name, args := range map[string][2]string{
		"no audience": {"https://issuer.example", ""},
		"no issuer":   {"", "ochakai"},
		"plain http":  {"http://issuer.example", "ochakai"},
	} {
		if _, err := NewOIDC(args[0], args[1]); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// The verified identity is what the request is recorded as, and an
// unverifiable one never reaches a handler: the check that used to
// happen in front of the process now happens in the middleware.
func TestMiddlewareAuthenticatesWithTheVerifier(t *testing.T) {
	iss := newFakeIssuer(t)
	cfg := &config.Config{Verifier: verifierFor(t, iss)}

	var seen domain.Actor
	h := Middleware(cfg, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = Actor(r.Context())
	}))

	token := iss.token(t, struct {
		jwt.Claims
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}{standardClaims(iss, "ochakai"), "tanaka@example.co.jp", true})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("a verified caller got %d: %s", rec.Code, rec.Body)
	}
	if seen.Name != "tanaka@example.co.jp" || seen.Kind != domain.ActorHuman {
		t.Errorf("recorded actor = %+v", seen)
	}

	// And the same request without a token gets no further.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/search?q=x", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("an unauthenticated caller got %d, want 401", rec.Code)
	}
}

// Some issuers sign for any machine that asks, with any audience it asks
// for: a service account in a stranger's Google Cloud project gets a
// token this deployment's issuer and audience both match. Such a machine
// comes in only when the operator's configuration names it.
func TestAMachineFromAnOpenIssuerIsAdmittedByName(t *testing.T) {
	const account = "job@somebody-elses.iam.gserviceaccount.com"
	iss := newFakeIssuer(t)
	openIssuers[iss.url] = true
	t.Cleanup(func() { delete(openIssuers, iss.url) })

	type emailClaims struct {
		jwt.Claims
		Email         string `json:"email,omitempty"`
		EmailVerified *bool  `json:"email_verified,omitempty"`
	}
	yes, no := true, false
	claims := func(email string, verified *bool) string {
		return iss.token(t, emailClaims{standardClaims(iss, testAudience), email, verified})
	}
	for name, tc := range map[string]struct {
		token      string
		delegators []string
		admins     []string
		want       string // the actor, or empty for a refusal
	}{
		"a person":                          {token: claims("tanaka@example.co.jp", &yes), want: "human:tanaka@example.co.jp"},
		"a service account":                 {token: claims(account, &yes)},
		"one that left its email out":       {token: claims("", nil)},
		"an email nobody verified":          {token: claims("tanaka@example.co.jp", &no)},
		"one named as delegating":           {token: claims(account, &yes), delegators: []string{account}, want: "process:" + account},
		"one named as an administrator":     {token: claims(account, &yes), admins: []string{"process:" + account}, want: "process:" + account},
		"one named by its subject":          {token: claims("", nil), delegators: []string{"user-1"}, want: "process:user-1"},
		"another one is named":              {token: claims(account, &yes), delegators: []string{"app@ours.iam.gserviceaccount.com"}},
		"everybody is an administrator":     {token: claims(account, &yes), admins: []string{"*"}},
		"the name is there, but a person's": {token: claims(account, &yes), admins: []string{"human:" + account}},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := &config.Config{Verifier: verifierFor(t, iss), Delegators: tc.delegators, Admins: tc.admins}
			var seen string
			h := Middleware(cfg, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = Actor(r.Context()).String()
			}))
			req := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=x", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if seen != tc.want {
				t.Errorf("recorded %q, want %q: %d %s", seen, tc.want, rec.Code, rec.Body)
			}
			if tc.want == "" && rec.Code != http.StatusUnauthorized {
				t.Errorf("a refused machine got %d, want 401", rec.Code)
			}
		})
	}
}

// An email is not enough to make a Google token a person's: a service
// account acting for a user of its own Workspace may carry that user's.
// Who asked for the token tells them apart.
func TestAGoogleTokenIsAPersonsWhenAClientAskedForIt(t *testing.T) {
	iss := newFakeIssuer(t)
	openIssuers[iss.url] = true
	t.Cleanup(func() { delete(openIssuers, iss.url) })
	o := verifierFor(t, iss)
	o.google = newGoogleAccess(testAudience, o.client)

	for name, tc := range map[string]struct {
		azp     string
		machine bool
	}{
		"an OAuth client":   {azp: "123-abc.apps.googleusercontent.com"},
		"a service account": {azp: "112010400000000710080", machine: true},
		"nobody":            {machine: true},
	} {
		t.Run(name, func(t *testing.T) {
			id, err := o.Verify(t.Context(), iss.token(t, struct {
				jwt.Claims
				Email           string `json:"email"`
				EmailVerified   bool   `json:"email_verified"`
				AuthorizedParty string `json:"azp,omitempty"`
			}{standardClaims(iss, testAudience), "tanaka@example.co.jp", true, tc.azp}))
			if err != nil {
				t.Fatal(err)
			}
			if id.Machine != tc.machine || id.Unvouched != tc.machine {
				t.Errorf("asked for by %q: machine %v, unvouched %v, want both %v", tc.azp, id.Machine, id.Unvouched, tc.machine)
			}
		})
	}
}

// Google is one of them, and so are the CI platforms that sign for all
// their customers under one name.
func TestTheOpenIssuersAreNamed(t *testing.T) {
	for _, issuer := range []string{
		GoogleIssuer,
		"https://token.actions.githubusercontent.com",
		"https://gitlab.com",
		"https://agent.buildkite.com",
		"https://app.terraform.io",
		"https://app.eu.terraform.io",
		"https://oidc.circleci.com",
	} {
		o, err := NewOIDC(issuer+"/", testAudience)
		if err != nil {
			t.Fatal(err)
		}
		if !openIssuers[o.issuer] {
			t.Errorf("%s signs for any machine and is not treated so", issuer)
		}
	}
	// The issuer CircleCI gives one organization vouches for that
	// organization's jobs.
	o, err := NewOIDC("https://oidc.circleci.com/org/6f2c1f0e-0000-4000-8000-000000000000", testAudience)
	if err != nil {
		t.Fatal(err)
	}
	if openIssuers[o.issuer] {
		t.Errorf("%s signs for one organization and is treated as open", o.issuer)
	}
}

// The two paths are the whole of design doc 0086, so each is pinned
// against the other: with no verifier the claims are read as Cloud Run
// vouched for them, and with one the same unsigned token is refused.
// A regression that dropped the verifier would otherwise look like a
// working deployment.
func TestVerifierDecidesWhetherATokenIsCheckedAtAll(t *testing.T) {
	// A token nobody signed, naming somebody.
	unsigned := "x." + base64.RawURLEncoding.EncodeToString(
		[]byte(`{"email":"impostor@example.com"}`)) + ".y"

	cloudRun := &config.Config{} // no verifier: the check happened in front
	actor, err := callerFrom(cloudRun, unsigned)
	if err != nil || actor.Name != "impostor@example.com" {
		t.Fatalf("the Cloud Run path reads the claims it was handed: %+v, %v", actor, err)
	}

	iss := newFakeIssuer(t)
	own := &config.Config{Verifier: verifierFor(t, iss)}
	if _, err := callerFrom(own, unsigned); err == nil {
		t.Error("a deployment that verifies its own tokens accepted an unsigned one")
	}
}

// Design doc 0116: a token with no verified email records a person as a
// process, and nothing about the response says so — so the process says
// it, once. Once is the whole design: a machine's token has the same
// shape, so the correct configuration raises this too, and an alarm on
// every request is one nobody reads.
func TestATokenWithNoEmailSaysWhoItIsRecordingAsOnce(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	for range 2 {
		id, err := v.Verify(context.Background(), iss.token(t, standardClaims(iss, testAudience)))
		if err != nil {
			t.Fatalf("a token this issuer signed should verify: %v", err)
		}
		if id.Name != "user-1" || !id.Machine {
			t.Fatalf("identity = %+v, want the subject as a process (0086 §4)", id)
		}
	}

	if got := strings.Count(buf.String(), "carried no email"); got != 1 {
		t.Errorf("warned %d times, want exactly 1:\n%s", got, buf.String())
	}
	if !strings.Contains(buf.String(), "subject=user-1") {
		t.Errorf("the warning names no subject, so nobody can act on it:\n%s", buf.String())
	}
}

// The same verifier says nothing when the issuer vouched for an email:
// that is the ordinary case, and a warning there would be the alarm that
// always rings.
func TestAVerifiedEmailWarnsAboutNothing(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	token := iss.token(t, struct {
		jwt.Claims
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}{standardClaims(iss, testAudience), "tanaka@example.co.jp", true})
	if _, err := v.Verify(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("warned about a verified email:\n%s", buf.String())
	}
}

// Design doc 0121: the two paths do not read the same header, and the
// configuration this fixes is an OIDC deployment behind Cloud Run IAM —
// Google's own two-header split, where the platform checks
// X-Serverless-Authorization and the application checks Authorization.
// Preferring the Google header there answered 401 to every request while
// the caller's real credential sat in the message unread.
func TestOIDCReadsTheCallersHeaderNotCloudRuns(t *testing.T) {
	iss := newFakeIssuer(t)
	cfg := &config.Config{Verifier: verifierFor(t, iss)}
	var seen domain.Actor
	h := Middleware(cfg, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = Actor(r.Context())
	}))
	token := iss.token(t, struct {
		jwt.Claims
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}{standardClaims(iss, "ochakai"), "tanaka@example.co.jp", true})

	// What Cloud Run forwards after its own IAM check: the signature is
	// stripped, and this issuer never minted it.
	googles := "Bearer " + fakeIDToken(`{"email":"caller@example.iam.gserviceaccount.com"}`)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Serverless-Authorization", googles)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("an OIDC deployment behind Cloud Run IAM answered %d: %s", rec.Code, rec.Body)
	}
	if seen.Name != "tanaka@example.co.jp" || seen.Kind != domain.ActorHuman {
		t.Errorf("recorded actor = %+v; want the person the issuer vouched for", seen)
	}

	// The Cloud Run header alone is not a credential here, and the
	// refusal says where the token should have been rather than
	// reporting a signature failure for a header in the wrong place.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/search?q=x", nil)
	req.Header.Set("X-Serverless-Authorization", googles)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "reads Authorization") {
		t.Errorf("the refusal does not say which header this deployment reads: %s", body)
	}
}

// And the Cloud Run path keeps the precedence its own reason still
// supports: there, one of the two headers was validated in front of the
// process, so reading the other would let an authorized caller be
// recorded as somebody else.
func TestCloudRunPathStillPrefersTheServerlessHeader(t *testing.T) {
	cfg := &config.Config{} // no verifier
	h := http.Header{}
	h.Set("Authorization", "Bearer "+fakeIDToken(`{"email":"impostor@example.com"}`))
	h.Set("X-Serverless-Authorization", "Bearer "+fakeIDToken(`{"email":"real@example.com"}`))
	token, err := callerToken(cfg, h)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := callerFrom(cfg, token)
	if err != nil || actor.Name != "real@example.com" {
		t.Errorf("actor = %+v, err = %v; want the header Cloud Run validated", actor, err)
	}
}

// keyClock stands in for the verifier's clock, so the key cache's two
// windows can be stepped to their edges.
func keyClock(v *OIDC) func(time.Duration) {
	start := time.Now()
	at := start
	v.now = func() time.Time { return at }
	return func(d time.Duration) { at = start.Add(d) }
}

// unknownKid is a token this issuer's key signed under a key ID its key
// set does not publish — what anyone can mint to make a verifier think
// the issuer rotated.
func unknownKid(t *testing.T, iss *fakeIssuer) string {
	t.Helper()
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: iss.key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "forged"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := jwt.Signed(signer).Claims(standardClaims(iss, testAudience)).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type keyStep struct {
	at    time.Duration
	token string
	asked int32
}

// verifyAt walks a verifier through steps, each a token presented at a
// moment and how many times the key set should have been asked for by
// then. Only good is expected to verify.
func verifyAt(t *testing.T, iss *fakeIssuer, v *OIDC, at func(time.Duration), good string, steps []keyStep) {
	t.Helper()
	for _, s := range steps {
		at(s.at)
		_, err := v.Verify(context.Background(), s.token)
		if (s.token == good) != (err == nil) {
			t.Fatalf("at %v: %v", s.at, err)
		}
		if got := iss.jwksAsked.Load(); got != s.asked {
			t.Errorf("at %v: key set asked for %d times, want %d", s.at, got, s.asked)
		}
	}
}

// The issuer's keys are kept for an hour, and a token verified inside it
// asks the issuer nothing.
func TestIssuerKeysAreKeptForAnHour(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)
	good := iss.token(t, standardClaims(iss, testAudience))
	verifyAt(t, iss, v, keyClock(v), good, []keyStep{
		{0, good, 1},
		{time.Hour - time.Second, good, 1},
		{time.Hour, good, 2}, // an hour old is stale
		{2*time.Hour - time.Second, good, 2},
		{2 * time.Hour, good, 3},
	})
}

// A token under a key ID nobody published makes the verifier ask again,
// since issuers rotate — but at most once a minute, or anyone who can
// reach the deployment could make it hammer the issuer one forged token
// at a time.
func TestAnUnknownKeyIsAskedAboutAtMostOnceAMinute(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)
	good := iss.token(t, standardClaims(iss, testAudience))
	forged := unknownKid(t, iss)
	verifyAt(t, iss, v, keyClock(v), good, []keyStep{
		{0, good, 1},
		{0, forged, 1},
		{time.Minute - time.Second, forged, 1},
		{time.Minute, forged, 2},
		{time.Minute + 30*time.Second, forged, 2},
		{2*time.Minute - time.Second, forged, 2},
		{2 * time.Minute, forged, 3},
		// The refetch renewed the hour, so a good token asks nothing.
		{time.Hour + time.Minute, good, 3},
	})
}

// An issuer that is failing is asked no more often than one that
// answers: a refused fetch starts the minute too. Meanwhile the keys
// already held keep verifying — an issuer that is briefly down does not
// take authentication down with it.
func TestAFailingIssuerIsAskedAtMostOnceAMinute(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)
	at := keyClock(v)
	good := iss.token(t, standardClaims(iss, testAudience))
	forged := unknownKid(t, iss)
	verifyAt(t, iss, v, at, good, []keyStep{{0, good, 1}})

	iss.jwksDown.Store(true)
	verifyAt(t, iss, v, at, good, []keyStep{
		{time.Minute, forged, 2},
		{time.Minute + 30*time.Second, forged, 2},
		// Stale keys while the issuer is down: one attempt, then the
		// keys held are served for the minute.
		{time.Hour + time.Minute, good, 3},
		{time.Hour + time.Minute + 30*time.Second, good, 3},
		{time.Hour + 2*time.Minute, good, 4},
	})

	// Back up: the next minute's ask fetches, and the keys are fresh
	// for another hour.
	iss.jwksDown.Store(false)
	verifyAt(t, iss, v, at, good, []keyStep{
		{time.Hour + 3*time.Minute, good, 5},
		{2*time.Hour + 2*time.Minute, good, 5},
	})
}

// A deployment that has never held the issuer's keys asks for them at
// most once every noKeysRetry while the issuer fails, and answers the
// last refusal in between: without keys to fall back on, each request
// would otherwise be one more request to a failing issuer.
func TestAnIssuerNeverAnsweredIsAskedAtMostEveryTenSeconds(t *testing.T) {
	iss := newFakeIssuer(t)
	v := verifierFor(t, iss)
	at := keyClock(v)
	good := iss.token(t, standardClaims(iss, testAudience))

	iss.jwksDown.Store(true)
	for _, s := range []struct {
		at    time.Duration
		asked int32
	}{
		{0, 1},
		{noKeysRetry - time.Second, 1},
		{noKeysRetry, 2},
		{noKeysRetry + time.Second, 2},
	} {
		at(s.at)
		if _, err := v.Verify(context.Background(), good); err == nil {
			t.Fatalf("at %v: verified with no keys", s.at)
		}
		if got := iss.jwksAsked.Load(); got != s.asked {
			t.Errorf("at %v: key set asked for %d times, want %d", s.at, got, s.asked)
		}
	}

	// Back up: the next ask after the wait fetches, and the keys are
	// then held as any others are.
	iss.jwksDown.Store(false)
	verifyAt(t, iss, v, at, good, []keyStep{
		{2 * noKeysRetry, good, 3},
		{2*noKeysRetry + time.Minute, good, 3},
	})
}

// The issuer's documents are read up to 1 MiB and refused past it, so a
// stuck or hostile response cannot be read into memory forever.
func TestAnIssuerDocumentIsReadUpToAMebibyte(t *testing.T) {
	const limit = 1 << 20
	const frame = `{"pad":""}`
	var size atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"pad":"`+strings.Repeat("x", int(size.Load())-len(frame))+`"}`)
	}))
	t.Cleanup(srv.Close)
	v, err := NewOIDC("https://issuer.example", testAudience)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Pad string }

	size.Store(limit)
	if err := v.getJSON(context.Background(), srv.URL, &doc); err != nil || len(doc.Pad) != limit-len(frame) {
		t.Errorf("a document of exactly 1 MiB: %v", err)
	}
	size.Store(limit + 1)
	// Bounded, so a limit that stops refusing fails here rather than
	// spinning the decoder until the test binary is killed.
	done := make(chan error, 1)
	go func() { done <- v.getJSON(context.Background(), srv.URL, &doc) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "larger than this deployment will read") {
			t.Errorf("a document one byte over 1 MiB: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a document one byte over 1 MiB was still being read after 10s")
	}
}

// Every question to the issuer — and to Google's tokeninfo, over the same
// client — has a deadline: an issuer that never answers must not hold a
// caller's request, and the goroutine serving it, forever.
func TestTheIssuerIsAskedWithADeadline(t *testing.T) {
	v, err := NewOIDC(GoogleIssuer, clientID)
	if err != nil {
		t.Fatal(err)
	}
	if d := v.client.Timeout; d <= 0 || d > 30*time.Second {
		t.Errorf("issuer client timeout = %v, want a deadline of seconds", d)
	}
	if v.google.client != v.client {
		t.Error("tokeninfo is asked over a client other than the issuer's")
	}
}

// Once the limit is spent, a read is an error and not an empty success:
// a reader that answered (0, nil) would leave its caller spinning.
func TestASpentLimitIsAnError(t *testing.T) {
	l := &limitedReader{r: strings.NewReader("abc"), n: 2}
	p := make([]byte, 8)
	if n, err := l.Read(p); n != 2 || err != nil || string(p[:n]) != "ab" {
		t.Fatalf("first read = %d %q, %v", n, p[:n], err)
	}
	if n, err := l.Read(p); n != 0 || err == nil {
		t.Errorf("read past the limit = %d, %v; want an error", n, err)
	}
}
