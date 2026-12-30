// Package httpauth resolves who is calling. It decides nothing about what
// they may do: reachability is Cloud Run IAM's job (design docs
// 0002/0003), and the actor resolved here is recorded on writes and, on a
// deployment that has written directory grants, matched against them by
// internal/service (design doc 0109).
package httpauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
)

type ctxKey struct{}

// writeError answers in the same envelope the rest of the API uses —
// {"error": "..."} as JSON — rather than http.Error's text/plain. These
// rejections are the ones a caller most needs to read: a delegation
// refused for an unpermitted caller says to add it to
// OCHAKAI_DELEGATING_CALLERS, and a client that parses the documented
// envelope (internal/apiclient does) would otherwise report a bare
// "Forbidden" and leave the operator guessing. Written here rather than
// borrowed from restapi, which imports this package.
func writeError(w http.ResponseWriter, status int, msg string) {
	// The code beside the sentence is the part a client branches on
	// (internal/domain/errorcode.go). Everything refused here is either
	// the caller's request (400/401) or the caller's standing (403);
	// nothing this middleware answers is a condition of the knowledge.
	code := domain.CodeInvalid
	if status == http.StatusForbidden {
		code = domain.CodeForbidden
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "code": code})
}

// Middleware resolves the actor from the Google-verified ID token that
// Cloud Run forwards after its IAM check. It parses claims WITHOUT
// verifying the signature: on a non-public Cloud Run service the token
// was already verified by Google (and X-Serverless-Authorization arrives
// with its signature replaced by SIGNATURE_REMOVED_BY_GOOGLE). ochakai
// must therefore never run publicly invokable.
//
// With cfg.InsecureDev (local development only), every request acts as
// human:anonymous instead — but Ochakai-On-Behalf-Of is still honored,
// from any caller, so a delegating integration can be developed and its
// mistakes seen locally.
func Middleware(cfg *config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, status, err := ActorFromHeader(cfg, r.Header)
		if err != nil {
			// The reason goes to the operator's log as well as to the
			// caller: a client that shows its user a spinner rather than
			// the body leaves the operator nothing else to read. The
			// token itself never appears here.
			slog.Default().Warn("refused a caller", "path", oneLogLine(r.URL.Path), "status", status, "reason", oneLogLine(err.Error()))
			writeError(w, status, "auth: "+err.Error())
			return
		}
		next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), actor)))
	})
}

// ActorFromHeader resolves the actor exactly as Middleware does, from a
// bare header set. It exists on its own because the MCP layer must
// re-derive the actor per tool call: a streamable session's context is
// captured at initialize, so the context value alone would pin every
// later call to whoever opened the session (see mcpserver).
// The returned status accompanies a non-nil error.
func ActorFromHeader(cfg *config.Config, h http.Header) (domain.Actor, int, error) {
	if cfg.Anonymous() {
		// Anyone may reach this deployment, so nothing verified the token
		// and believing it would let a stranger name any person (design
		// doc 0042). Reading it and ignoring the result would be the same
		// outcome by a longer road, and would leave a header parser on a
		// public surface for no reason. No header is read, no caller is
		// refused, and the answer does not depend on the request — which
		// is what makes it safe to write nothing down about who asked.
		// The producer header is not read either: it is admissible only
		// because the record names the authenticated caller beside it
		// (design doc 0052 §3.1), and here there is no such caller.
		return domain.Actor{Kind: domain.ActorHuman, Name: "anonymous"}, http.StatusOK, nil
	}
	actor, status, err := authenticated(cfg, h)
	if err != nil {
		return domain.Actor{}, status, err
	}
	// The producer is resolved last, so it lands on whoever the write is
	// finally recorded as. Under delegation that is the end user, and
	// "human:tanaka via process:app@… using insightflow/1.4.0" says the
	// true thing: the person acted, the application called, and this
	// build of the application is what wrote the words (design doc 0052
	// §3.3).
	producer, err := producerFrom(h)
	if err != nil {
		return domain.Actor{}, http.StatusBadRequest, err
	}
	actor.Producer = producer
	return actor, status, nil
}

// authenticated resolves who the write is recorded as: the caller Google
// verified, or the end user it forwarded. Everything here comes from
// authentication — the self-declared half is its caller's business.
func authenticated(cfg *config.Config, h http.Header) (domain.Actor, int, error) {
	if cfg.InsecureDev {
		// Delegation is processed here too, and every caller may
		// delegate: someone building an embedding host develops
		// against this mode, and short-circuiting past delegate()
		// would let them ship a header that silently did nothing —
		// exactly the failure design doc 0027 §5.2 refuses to allow in
		// production, hidden until the first deployment.
		return delegate(
			domain.Actor{Kind: domain.ActorHuman, Name: "anonymous"},
			h.Values(OnBehalfOfHeader), []string{"*"})
	}
	token, err := callerToken(cfg, h)
	if err != nil {
		return domain.Actor{}, http.StatusUnauthorized, err
	}
	actor, err := callerFrom(cfg, token)
	if err != nil {
		return domain.Actor{}, http.StatusUnauthorized, err
	}
	return delegate(actor, h.Values(OnBehalfOfHeader), cfg.Delegators)
}

// callerToken picks the header the caller's credential is in, which is
// not the same header on the two paths (design doc 0121).
//
// On the Cloud Run path both may arrive and only one of them was
// checked: Google validates X-Serverless-Authorization in preference to
// Authorization, so this must prefer it too — otherwise an authorized
// caller could put somebody else's name in Authorization and be recorded
// as them.
//
// A deployment that verifies its own tokens reads Authorization and
// nothing else. The reason for the precedence above is that one header
// was validated in front of the process; here neither was, so there is
// no impersonation to prevent — the verifier checks whichever token it
// is handed. What preferring the Google header does instead is shadow
// the caller's real credential with one this issuer never minted, and
// **that is Google's own two-header split working exactly as
// documented**: a client that must satisfy Cloud Run IAM *and* carry an
// application token puts the Google token in X-Serverless-Authorization
// and its own in Authorization. Reading the first turned that
// configuration — an OIDC deployment behind Cloud Run IAM, which is
// belt and braces rather than an exotic request — into a service that
// answered 401 to every request while a valid credential sat in the
// message unread.
func callerToken(cfg *config.Config, h http.Header) (string, error) {
	if _, ok := cfg.Verifier.(Verifier); ok && cfg.Verifier != nil {
		if token := bearerFrom(h.Get("Authorization")); token != "" {
			return token, nil
		}
		// Naming it rather than falling back: the fallback would read a
		// token minted for Google's check against this deployment's
		// issuer, and answer "signature does not verify" — an error
		// about cryptography for what is a header being in the wrong
		// place (design doc 0117's shape: say it instead of doing the
		// confusing thing quietly).
		if h.Get("X-Serverless-Authorization") != "" {
			return "", errors.New(
				"this deployment verifies its own tokens and reads Authorization; " +
					"the credential arrived in X-Serverless-Authorization, which is Cloud Run's header for the check it makes in front of the process")
		}
		return "", nil
	}
	if token := bearerFrom(h.Get("X-Serverless-Authorization")); token != "" {
		return token, nil
	}
	return bearerFrom(h.Get("Authorization")), nil
}

// callerFrom resolves the caller by whichever of the two checks this
// deployment runs (design doc 0086).
//
// With a verifier, the signature, the issuer, the audience and the
// expiry are checked here, because nothing in front of the process did
// it. Without one, the token was verified by Cloud Run's IAM check
// before the request arrived and this reads the claims it already
// vouched for — which is why parsing an unverified token is safe there
// and would be a hole anywhere else.
func callerFrom(cfg *config.Config, token string) (domain.Actor, error) {
	v, ok := cfg.Verifier.(Verifier)
	if !ok || v == nil {
		return actorFromIDToken(token)
	}
	id, err := v.Verify(context.Background(), token)
	if err != nil {
		return domain.Actor{}, err
	}
	if id.Name == "" {
		return domain.Actor{}, errors.New("the verified token names nobody: no email and no subject claim")
	}
	kind := domain.ActorHuman
	if id.Machine {
		kind = domain.ActorProcess
	}
	actor := domain.Actor{Kind: kind, Name: id.Name}
	if id.Unvouched && !named(cfg, actor) {
		return domain.Actor{}, fmt.Errorf(
			"%s is a machine the operator has not named: this issuer signs for any machine, for any audience; "+
				"call the deployment that Cloud Run IAM guards, or have the operator list it in OCHAKAI_DELEGATING_CALLERS or OCHAKAI_ADMINS "+
				"(a person is taken for one when the token carries no verified email)", actor)
	}
	return actor, nil
}

// named reports whether the operator's configuration names this caller,
// itself and not through a wildcard. The access policy is not asked: its
// "*" means everyone who may call at all, which is what this decides.
func named(cfg *config.Config, caller domain.Actor) bool {
	return slices.Contains(cfg.Delegators, caller.Name) ||
		slices.Contains(cfg.Admins, domain.PrincipalOf(caller))
}

// OnBehalfOfHeader carries the end-user identity a trusted caller is
// acting for: "human:tanaka@example.co.jp" (design doc 0027). No "X-"
// prefix (design doc 0064): RFC 6648 deprecated it for new headers, and
// it was the one spelling in this pair that disagreed with the five
// response headers, which never carried it.
const OnBehalfOfHeader = "Ochakai-On-Behalf-Of"

// ProducerHeader carries the software the caller is running, in SPEC §7's
// "<producer>/<version>" form: "insightflow/1.4.0" (design doc 0052). No
// "X-" prefix, for the same reason as OnBehalfOfHeader (design doc 0064).
const ProducerHeader = "Ochakai-Producer"

// producerFrom reads the caller's self-declaration of what software it is.
//
// No allowlist gates it, unlike delegation. OCHAKAI_DELEGATING_CALLERS
// exists because a forwarded identity names *somebody else*, and a name
// nobody vouched for is a name anybody can take. A producer names the
// caller's own build, and the caller it names is authenticated and
// recorded in the same actor — there is no third party to impersonate.
// Two deployments of the same application under different service
// accounts stay apart because the service account is still there.
//
// A malformed value is a 400, not a silent drop: an integration that
// believes it is stamping its version must not find out at the first
// export that nothing was ever recorded (design doc 0027 §5.2).
func producerFrom(h http.Header) (string, error) {
	values := h.Values(ProducerHeader)
	if len(values) > 1 {
		return "", fmt.Errorf("%s: sent %d times; send it once", ProducerHeader, len(values))
	}
	if len(values) == 0 {
		return "", nil
	}
	v := strings.TrimSpace(values[0])
	if v == "" {
		return "", nil
	}
	if !domain.ValidProducer(v) {
		return "", fmt.Errorf(
			`%s: want "<producer>/<version>" — one slash, no whitespace, no colon, at most %d bytes (SPEC §7), got %q`,
			ProducerHeader, domain.MaxProducer, v)
	}
	return v, nil
}

// maxOnBehalfOf bounds the header so a provenance column cannot be filled
// with arbitrary bulk.
const maxOnBehalfOf = 320 // the maximum length of an email address

// delegate resolves the actor to record when caller forwards an end-user
// identity. The forwarded identity becomes the actor and the caller is
// kept as Via — never dropped. Recording only the human would make a
// delegated write indistinguishable from one the human made themselves,
// which is the definition of a forgery; recording only the caller is the
// collapse this exists to fix (design doc 0002 §3).
//
// A header from a caller that is not permitted to delegate is an error,
// not a silent downgrade: an application that believes it is writing as
// tanaka must not discover months later that every entry says otherwise.
func delegate(caller domain.Actor, headers []string, delegators []string) (domain.Actor, int, error) {
	if len(headers) > 1 {
		// Taking the first and ignoring the rest would pick an identity
		// the sender did not necessarily mean; §5.2's rule against silent
		// degradation applies to ambiguity as much as to rejection.
		return caller, http.StatusBadRequest, fmt.Errorf(
			"%s: sent %d times; send it once", OnBehalfOfHeader, len(headers))
	}
	header := ""
	if len(headers) == 1 {
		header = strings.TrimSpace(headers[0])
	}
	if header == "" {
		return caller, 0, nil
	}
	if !permitted(caller.Name, delegators) {
		return caller, http.StatusForbidden, fmt.Errorf(
			"%s: %s is not permitted to act on behalf of others (add it to OCHAKAI_DELEGATING_CALLERS)",
			OnBehalfOfHeader, caller.Name)
	}
	onBehalf, err := parseOnBehalfOf(header)
	if err != nil {
		return caller, http.StatusBadRequest, err
	}
	onBehalf.Via = caller.String()
	return onBehalf, 0, nil
}

func permitted(caller string, delegators []string) bool {
	for _, d := range delegators {
		if d == "*" || d == caller {
			return true
		}
	}
	return false
}

// parseOnBehalfOf reads "kind:name". The kind is explicit rather than
// guessed from the name: the caller knows whether it is forwarding a
// person or another agent, and a guess would silently mislabel every
// identity that does not look like the domain expects.
func parseOnBehalfOf(v string) (domain.Actor, error) {
	if len(v) > maxOnBehalfOf {
		return domain.Actor{}, fmt.Errorf("%s: value exceeds %d bytes", OnBehalfOfHeader, maxOnBehalfOf)
	}
	kind, name, ok := strings.Cut(v, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" || !domain.ValidActorKind(kind) {
		return domain.Actor{}, fmt.Errorf(
			`%s: want "human:<identity>" or "process:<identity>", got %q`, OnBehalfOfHeader, v)
	}
	if strings.ContainsAny(name, " \t") {
		return domain.Actor{}, fmt.Errorf("%s: identity must not contain whitespace", OnBehalfOfHeader)
	}
	return domain.Actor{Kind: kind, Name: name}, nil
}

// actorFromIDToken extracts provenance from ID token claims: the email is
// the actor name; service accounts are processes, people are humans.
func actorFromIDToken(token string) (domain.Actor, error) {
	if token == "" {
		return domain.Actor{}, errors.New("no identity token; is the service non-public with Cloud Run IAM enforced? (for local development set OCHAKAI_MODE=dev)")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return domain.Actor{}, errors.New("malformed identity token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return domain.Actor{}, errors.New("malformed identity token payload")
	}
	var claims struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Email == "" {
		return domain.Actor{}, errors.New("identity token has no email claim")
	}
	kind := domain.ActorHuman
	if strings.HasSuffix(claims.Email, ".gserviceaccount.com") {
		kind = domain.ActorProcess
	}
	return domain.Actor{Kind: kind, Name: claims.Email}, nil
}

func bearerFrom(header string) string {
	const prefix = "Bearer "
	if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		return header[len(prefix):]
	}
	return ""
}

func WithActor(ctx context.Context, a domain.Actor) context.Context {
	return context.WithValue(ctx, ctxKey{}, a)
}

// Actor returns the authenticated actor, defaulting to process/unknown so
// a missing context never grants human provenance.
func Actor(ctx context.Context) domain.Actor {
	if a, ok := ctx.Value(ctxKey{}).(domain.Actor); ok {
		return a
	}
	return domain.Actor{Kind: domain.ActorProcess, Name: "unknown"}
}

// oneLogLine keeps a value that came with a request on one log line. The
// JSON handler already escapes it; this makes that independent of which
// handler a deployment runs, since a caller chooses the path and parts of
// the reason (what a token claimed).
func oneLogLine(v string) string {
	return strings.NewReplacer("\n", " ", "\r", " ").Replace(v)
}
