// Access is the policy that says which principals may read and write
// under which directories (design doc 0109). It is the one place in
// ochakai where the caller's identity decides what the caller may do:
// everywhere else identity is recorded as provenance and the judgement
// is left to whoever reads the concept (0065 §1).
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// AccessRule is one grant: principal may read under Prefix, write there
// when MayWrite, verify when MayVerify, and edit the rules when MayAdmin,
// each including the ones before it. There is no deny rule — see migration
// 0041 for why the table holds grants only.
type AccessRule struct {
	// Prefix is a bundle path with no trailing slash, or "" for the
	// root. It is matched on segment boundaries, like the search filter
	// (0075 §6): "metrics" covers "metrics/revenue" and does not cover
	// "metrics-legacy/churn".
	Prefix string `json:"prefix"`
	// Principal is the actor spelling the ledger uses — "human:name" or
	// "process:name" (0065 §2) — or "*" for every authenticated caller,
	// the same wildcard OCHAKAI_DELEGATING_CALLERS already spells that
	// way.
	Principal string `json:"principal"`
	// MayWrite grants writing as well as reading. Writing implies
	// reading: a principal that could change a concept it cannot read
	// would be writing blind, and the read it would need to do the job
	// safely (If-Match) would be the thing refused.
	MayWrite bool `json:"may_write"`
	// MayVerify grants verifying what is under Prefix, and with it the
	// two acts that take a verified concept away from where it was
	// verified: deleting it and moving it (decision 0177). It implies
	// MayWrite, because verifying a draft publishes it, which is an edit
	// (decision 0157). Always spelled out on the wire: a rule without the
	// key is one written before it existed (UnmarshalJSON).
	MayVerify bool `json:"may_verify"`
	// MayAdmin lets this principal edit the rules under Prefix — the
	// grants for one subtree, delegated to whoever runs it, so that
	// placing a boundary for a new team is not an operation that can
	// also remove every other team's (design doc 0124). It implies
	// MayVerify, which implies writing and reading: administering a
	// directory you cannot read is the blind write MayWrite's own comment
	// refuses.
	//
	// **Never at the root.** "Who may edit the whole policy" is the one
	// answer that cannot live inside the policy, because whoever holds it
	// can grant themselves anything — 0109 §3's revolving door, and the
	// reason OCHAKAI_ADMINS is configuration. A subtree's editors are a
	// different question: a full administrator put them there and can
	// take them away.
	MayAdmin bool `json:"may_admin,omitempty"`

	GrantedAt time.Time `json:"granted_at,omitzero"`
	GrantedBy string    `json:"granted_by,omitempty"`
}

// UnmarshalJSON reads a rule that does not say may_verify as granting it
// with may_write. Writing was verifying until the two were separate, so a
// policy kept in version control from before then goes on meaning what it
// meant, instead of taking verification from everybody it names the next
// time it is applied (decision 0177).
func (r *AccessRule) UnmarshalJSON(data []byte) error {
	type plain AccessRule
	in := struct {
		*plain
		MayVerify *bool `json:"may_verify"`
	}{plain: (*plain)(r)}
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	r.MayVerify = r.MayWrite
	if in.MayVerify != nil {
		r.MayVerify = *in.MayVerify
	}
	return nil
}

// AnyPrincipal is the wildcard that matches every authenticated caller.
const AnyPrincipal = "*"

// MaxAccessRules bounds a policy. A boundary somebody can hold in their
// head is the product being sold here; past this many rows the answer
// to "who can read this" stops being readable, and the deployment that
// needs thousands of grants needs a second deployment (0065 §1) rather
// than a longer table.
const MaxAccessRules = 1000

// ValidPrincipal reports whether s can name a principal in a grant.
// The wildcard and the two actor kinds are all that can appear; a bare
// email is refused rather than guessed at, because "tanaka@example.com"
// and "human:tanaka@example.com" would otherwise be two spellings of a
// grant, and only one of them would ever match.
func ValidPrincipal(s string) bool {
	if s == AnyPrincipal {
		return true
	}
	kind, name, ok := strings.Cut(s, ":")
	return ok && ValidActorKind(kind) && name != "" && len(s) <= 320 &&
		!strings.ContainsAny(s, " \t\r\n")
}

// PrincipalOf spells an actor the way a grant names it. The via and
// producer that Actor.String carries are deliberately absent: a
// delegated write is scoped as the end user it names, which is what
// forwarding the identity was for (0065 §3).
func PrincipalOf(a Actor) string { return a.Kind + ":" + a.Name }

// Under reports whether the bundle path id sits at or beneath prefix,
// matched on segment boundaries. The empty prefix is the root and
// covers everything.
//
// The segment boundary is the whole point and not a nicety: a plain
// string prefix would let a directory created next door — "metrics" and
// "metrics-legacy" — fall inside somebody else's scope, and in a scope
// that decides who may read, that is the most expensive shape of error
// there is (0075 §6).
func Under(id, prefix string) bool {
	if prefix == "" {
		return true
	}
	return id == prefix || strings.HasPrefix(id, prefix+"/")
}

// ValidateAccessRules checks a whole policy and returns it sorted, so
// that the document a caller reads back is the document any other
// caller reads. Duplicate (prefix, principal) pairs are an error rather
// than a last-one-wins merge: the pair is the table's primary key, and
// a policy that silently dropped half of what was sent would be a
// policy nobody could verify by reading it back.
func ValidateAccessRules(rules []AccessRule) ([]AccessRule, error) {
	if len(rules) > MaxAccessRules {
		return nil, fmt.Errorf("policy has %d rules, the maximum is %d", len(rules), MaxAccessRules)
	}
	seen := make(map[string]bool, len(rules))
	out := make([]AccessRule, 0, len(rules))
	for _, r := range rules {
		r.Prefix = Normalize(strings.Trim(strings.TrimSpace(r.Prefix), "/"))
		r.Principal = strings.TrimSpace(r.Principal)
		if r.Prefix != "" && !ValidIDPrefix(r.Prefix) {
			return nil, fmt.Errorf("invalid prefix %q", r.Prefix)
		}
		if r.MayAdmin && r.Prefix == "" {
			return nil, fmt.Errorf(
				"may_admin at the root would put \"who may edit this policy\" inside the policy, "+
					"where whoever holds it can grant themselves anything: name %q in OCHAKAI_ADMINS instead "+
					"(design doc 0109 §3)", r.Principal)
		}
		// Fixed rather than refused: a pair has one reading, and a caller
		// that asked for the wider of the two meant it.
		r.MayVerify = r.MayVerify || r.MayAdmin
		r.MayWrite = r.MayWrite || r.MayVerify
		if !ValidPrincipal(r.Principal) {
			return nil, fmt.Errorf("invalid principal %q: spell it human:<name>, process:<name>, or %q",
				r.Principal, AnyPrincipal)
		}
		key := r.Prefix + "\x00" + r.Principal
		if seen[key] {
			return nil, fmt.Errorf("duplicate rule for principal %q under %q", r.Principal, r.Prefix)
		}
		seen[key] = true
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Prefix != out[j].Prefix {
			return out[i].Prefix < out[j].Prefix
		}
		return out[i].Principal < out[j].Principal
	})
	return out, nil
}

// AccessPolicyVersion is the version of a whole policy: the hash of its
// grants, in a canonical order, hex-encoded. A caller echoes it in
// If-Match to replace the policy only if it still says what they read
// (design docs 0030, 0109).
//
// What is hashed is the grants and nothing else. granted_at and
// granted_by move every time the policy is written, including a write
// that changes no grant, and a version that moved then would invalidate
// a precondition somebody is holding against a policy that still means
// exactly what they read — the shape etagOf already refused for
// concepts, where verifying or attaching a file leaves a held
// precondition valid because only content moves the hash.
//
// The order is imposed here rather than taken from the read. The rules
// arrive sorted from both sides — ValidateAccessRules sorts in Go, the
// store's query in SQL — and those two orders are not the same
// function: a database collation decides the second, so two deployments
// could hash one policy two ways and neither would be wrong. A version
// is a promise about a set, so the set is put in one order first.
//
// An empty policy has a version like any other, and that is the point:
// the first grant on a deployment that has none is exactly the write
// two automated callers can race, and a precondition needs something to
// name for the state they both read.
func AccessPolicyVersion(rules []AccessRule) string {
	sorted := make([]AccessRule, len(rules))
	copy(sorted, rules)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Prefix != sorted[j].Prefix {
			return sorted[i].Prefix < sorted[j].Prefix
		}
		return sorted[i].Principal < sorted[j].Principal
	})
	h := sha256.New()
	for _, r := range sorted {
		write := "r"
		switch {
		case r.MayAdmin:
			// A third spelling rather than a wider one: a rule that
			// grants no administration hashes exactly as it did before
			// this field existed, so no stored policy's version moved
			// when it was added.
			write = "rwa"
		case r.MayVerify:
			// What a writing rule granted before may_verify existed, so
			// it keeps the spelling it had and the narrower level takes
			// the new one: the upgrade moves no stored policy's version.
			write = "rw"
		case r.MayWrite:
			write = "w"
		}
		fmt.Fprintf(h, "%s\x00%s\x00%s\n", r.Prefix, r.Principal, write)
	}
	return hex.EncodeToString(h.Sum(nil))
}
