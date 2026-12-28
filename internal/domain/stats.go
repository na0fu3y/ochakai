package domain

import "time"

// Stats is the instance's own view of the improvement loop: what the
// knowledge base is made of now, what moved through it lately, and what
// was asked for and not found (design doc 0051 §3.5).
//
// Every other measurement in ochakai is per entry — how often this one
// was searched, fetched, reported worked. Those are counters, and a loop
// needs a trend: whether the verified share is growing, whether failures
// are being answered, whether the questions arriving have answers. That
// is a question about the instance, not about any entry in it, and this
// is the only shape that can carry it.
//
// Two kinds of number live here, and the field comments say which is
// which: a *state* is how things stand right now (how many entries, how
// many are waiting for review), and a *flow* is what happened inside
// WindowDays (how many were created, verified, reported on, missed).
//
// The queue depths are 0049's, carried here rather than counted again:
// that record kept the place for these metrics as siblings of its own
// answer (§3.1), and a second count of the same queue is a second thing
// to be wrong.
type Stats struct {
	// At is when the server computed this — the answers are not a
	// snapshot of one instant, since each is its own query.
	At time.Time `json:"at"`
	// Scope is the subtrees the counts cover, absent when they cover the
	// whole bundle and an empty list when they cover nothing: a caller no
	// rule names. omitzero is what keeps those apart — omitempty drops
	// both, and nothing then reads as everything. It is what lets a partial answer be read as one:
	// design doc 0109 §3 pooled these numbers on the administrator
	// because a subset of them would be "a second meaning for numbers the
	// loop is measured by", and the second meaning came from the answer
	// not saying which one it carried, not from the subset existing —
	// `prefix` had always been able to produce it (design doc 0123).
	//
	// Two of the numbers below are the instance's however this is set,
	// because neither can be scoped: Misses have no id to scope by
	// (design doc 0069), which is why a scoped caller gets them withheld
	// rather than narrowed, and Dropped counts events the server lost
	// before it knew what they were about.
	Scope []string `json:"scope,omitzero"`
	// WindowDays is how far back the flow numbers reach.
	WindowDays int `json:"window_days"`

	// Version is the build answering — the tag it was built at, or "dev"
	// for a binary built in the tree. It travels here for design doc 0087 §4's
	// reason, applied to the question a reader asks before every other
	// one on this response: what a deployment is is answered on `stats`,
	// because the wire is frozen against a header of its own and a
	// property on a response-only schema is not (design doc 0082). The
	// server has always said it at `/`, in prose, to whoever opened the
	// bare URL; nothing that renders these numbers could read it there.
	//
	// One version, not two, because there are not two: the web UI ships
	// in the same image as the server and is deployed from it (design
	// doc 0130 §1), so what the page shows is the deployment's version
	// rather than the page's own. Absent from a server too old to carry
	// it, which is the only reading of absent here.
	Version string `json:"version,omitempty"`
	// Sandbox marks the disposable public deployment (design doc 0087):
	// anyone may write, nobody is identified, and the whole base is
	// restored on a schedule. It travels with the loop's own numbers
	// because that is what a client reads before deciding whether to
	// trust them — or whether to curate anything here at all. Absent
	// everywhere else, which is what a client that predates it reads.
	Sandbox bool `json:"sandbox,omitempty"`
	// InsecureDev marks a deployment running with authentication off
	// (OCHAKAI_MODE=dev). Design doc 0087's argument, applied to the mode
	// beside it: a deployment that does not say what it is takes what you
	// write. Here what it takes is different — nothing is erased, but
	// every caller is unauthenticated and the identity on a ruling is
	// whatever was asked for — so the sentence a reader needs is a
	// different one, and it travels the same way.
	//
	// `dev` says in its own documentation not to deploy it, which is
	// exactly why this is worth carrying: the deployments that need to be
	// told are the ones that did it anyway. Absent everywhere else.
	InsecureDev bool `json:"insecure_dev,omitempty"`
	// Files is whether this deployment can hold file bytes at all, and
	// — for a caller who could change that — the variable that turns it
	// on. A deployment without GCS stores markdown concepts only (design
	// doc 0075 §1), and every face that offers a file on one of those can
	// only refuse: the page offered an upload button that was always a
	// 501 (design doc 0131).
	//
	// A pointer, and the one field here that is: absent has to be read
	// as "this server does not answer for it" rather than as "off",
	// because unlike the two postures above, off is the answer a client
	// acts on. A `sandbox` that is absent is an ordinary deployment; a
	// `files` that is absent is a server too old to have been asked.
	Files *StatsFiles `json:"files,omitempty"`
	// Agent is whether this deployment has its own data agent (design
	// doc 0142), in the shape and for the reason Files is: a face that
	// offers the agent on a deployment without one is offering a 501.
	Agent *StatsAgent `json:"agent,omitempty"`

	Concepts StatsConcepts `json:"concepts"`
	// Queues is what design doc 0049's GET /api/v1/queues returns, under
	// the key it returns it under: how much each review queue is
	// holding, right now. It travels here as a sibling of the rest
	// because 0049 §3.1 kept the place for it, and it is counted by that
	// face's own query — the same three numbers, from one
	// implementation. They are scoped by the prefixes like the rest of
	// this: the sentence here used to say they were not, and the store
	// had already stopped agreeing with it.
	Queues   QueueCounts   `json:"queues"`
	Review   StatsReview   `json:"review"`
	Outcomes StatsOutcomes `json:"outcomes"`
	Misses   StatsMisses   `json:"misses"`
	// Embedding is how much of the base the vector half of search can
	// actually see. It is a state, not a flow.
	Embedding StatsEmbedding `json:"embedding"`
	// Dropped is what the loop observed and then lost inside the window
	// — the footnote every other number here depends on. Usage is
	// best-effort by decision (design doc 0029 §3.1): it buffers in
	// memory, refuses events past a cap rather than growing without
	// bound, and loses a batch whose write fails instead of keeping a
	// retry queue. That the loss showed only in a log line was the gap:
	// a curator reading how often a concept was fetched could not tell 4
	// from 40. Zero here is what makes the rest trustworthy.
	Dropped StatsDropped `json:"dropped"`
}

// StatsDropped counts the observations that never reached the database
// in the window. Unscoped by prefix, for the reason misses are: a
// dropped batch is a number, and the ids that were in it are gone.
type StatsDropped struct {
	// Events is search hits, fetches and outcome reports together —
	// refused by the buffer, or lost with a failed flush.
	Events int64 `json:"events"`
	// Misses is unanswered questions lost the same two ways.
	Misses int64 `json:"misses"`
}

// StatsEmbedding is what the vector half of search can see.
//
// A concept longer than the model's input window is embedded from its
// front and the rest is dropped (design doc 0089). Nothing about the
// result looks wrong: the concept still has a vector, still ranks, still
// comes back. It is simply unfindable by anything said in its second
// half — and the longer the document, the more of it is gone. That is
// the failure this counts, and it is counted rather than logged because
// a number a curator can read is the difference between a knowledge base
// that has this problem and one that merely might.
//
// The two numbers are read together. Truncated alone says how many; over
// Vectors it says whether this is one long runbook or the shape of the
// whole corpus, which are different problems with different answers —
// split the concept, or move the deployment to a model with a wider
// window.
type StatsEmbedding struct {
	// Enabled is false where no embedder is configured, which is the
	// reading Vectors: 0 would otherwise be ambiguous — a deployment
	// with no semantic search and one whose corpus is entirely
	// unembedded produce the same zero and want different actions.
	Enabled bool `json:"enabled"`
	// Vectors is how many live concepts hold a vector for the model in
	// use. Concepts minus this is what `ochakai reembed` has left to do.
	Vectors int64 `json:"vectors"`
	// Truncated is how many of those vectors saw only the front of their
	// concept.
	Truncated int64 `json:"truncated"`
}

// StatsFiles is whether a deployment can store files, and how it would
// be given the ability (design doc 0131).
//
// The pair is deliberate. Enabled is a fact about the deployment and
// every caller reads it, because every caller is the one being offered
// the button that would refuse. Variable is the operator's half — the
// name of the thing to set — and it travels only to a caller who holds
// the whole bundle, which is the same test the rest of the
// administrator's operations take (Service.RequireAdmin). A reader who
// cannot act on a sentence is not helped by being handed it.
type StatsFiles struct {
	// Enabled is whether file bytes have somewhere to live. False is a
	// deployment that stores markdown concepts only: reading, writing
	// and listing a file all answer 501 there, so a face that offers one
	// is offering a refusal.
	Enabled bool `json:"enabled"`
	// Variable is the environment variable that would enable it,
	// OCHAKAI_GCS_BUCKET. Absent when files are already enabled, and
	// absent for a caller who is not an administrator of this
	// deployment.
	Variable string `json:"variable,omitempty"`
}

// StatsAgent is whether a deployment has its own data agent, and how it
// would be given one — StatsFiles' pair, for the agent (design doc 0142).
type StatsAgent struct {
	// Enabled is whether POST /api/v1/agent answers. It is off by
	// default: the agent is something an operator turns on.
	Enabled bool `json:"enabled"`
	// Model is the generative model that answers, as the operator named
	// it — what a replay of the kept questions is stamped with, since a
	// change of model is the change a replay most often exists to measure
	// (design doc 0146). Absent when the agent is off.
	Model string `json:"model,omitempty"`
	// Variable is OCHAKAI_AGENT, the variable that would enable it.
	// Absent when the agent is already on, for a caller who is not an
	// administrator, and on a posture that refuses the agent.
	Variable string `json:"variable,omitempty"`
	// OAuthClientID is the Google OAuth web client the page signs a
	// person in with to read BigQuery as that person: a query the agent
	// proposed (design doc 0142 §4), or a dataset's schema to seed from
	// (design doc 0148). Present wherever the operator named one, agent
	// or no agent — the name is where it first appeared. A
	// public identifier: it is what a browser needs to ask Google for a
	// token, and nothing the server can act with.
	OAuthClientID string `json:"oauth_client_id,omitempty"`
	// BigQueryProject is the project the page bills such a query to,
	// where the operator named one; absent, the person names their own.
	BigQueryProject string `json:"bigquery_project,omitempty"`
	// Turns is flow: how many turns were kept in the window — the
	// deployment's own agent's and any other agent's (design doc 0144 §5)
	// — and how the people who asked judged them (design doc 0142 §6).
	// Absent for a caller who reads part of the bundle — a turn is whoever asked it, and like a miss it has no
	// concept to be scoped by.
	Turns *StatsAgentTurns `json:"turns,omitempty"`
}

// StatsAgentTurns counts the turns kept in the stats window.
type StatsAgentTurns struct {
	Count int64 `json:"count"`
	Good  int64 `json:"good"`
	Bad   int64 `json:"bad"`
}

// StatsConcepts is what the base is made of (state), plus how much of it
// is new (flow). Deleted concepts are in none of it.
type StatsConcepts struct {
	Total int64 `json:"total"`
	// Status and Trust carry every value of their vocabulary, zero
	// included, so a reader never has to tell "none" from "not
	// reported". They are maps rather than fields because the
	// vocabularies have one home (Statuses, Trusts) and a struct here
	// would be a second one. Status also carries any value OKF does not
	// define under its own spelling, since such a value is kept as
	// written (decision 0163) and the counts must add up to Total.
	Status map[string]int64 `json:"status"`
	Trust  map[string]int64 `json:"trust"`
	// Created is how many of the live entries were created in the window.
	Created int64 `json:"created"`
}

// StatsReview is the human side of the loop as a flow: what review did
// inside the window. How much is waiting for it is Queues, which is a
// state and belongs to design doc 0049.
type StatsReview struct {
	// Verifications is how many verifications were recorded in the
	// window — the ledger's own rows (design doc 0043 §3.2), so
	// re-verifying an entry counts each time, and an entry verified
	// twice counts twice. This is the number that answers "how much
	// moved through review last week", which a queue depth cannot: a
	// queue says how much is left, never how much went through.
	Verifications int64 `json:"verifications"`
	// Weekly is that same flow as a shape: one bucket per week, oldest
	// first, so a curator can see whether reviewing is picking up or
	// falling off rather than only how much of it happened (design doc
	// 0095). Empty when the deployment has no verifications at all.
	//
	// Verifications and not queue depth, and the sentence above is the
	// reason: the ledger records every ruling with its time, so this is
	// recoverable for as long as the base exists, while **nothing
	// snapshots how deep a queue was last month**. A trend rebuilt from
	// revisions would be a number that looks right and is not.
	Weekly []ReviewWeek `json:"weekly,omitempty"`
}

// ReviewTrendWeeks is how many buckets Weekly carries. Eight is two
// months — long enough that a fortnight of silence is visible against
// the weeks around it, short enough to read at a glance. A constant
// rather than a parameter: it is the product's answer to "over what
// period does review have a rhythm", and one that differed per
// deployment would make the shape mean something different in each.
const ReviewTrendWeeks = 8

// ReviewWeek is one bucket of the review trend: the seven days opening
// at From, and what review did in them.
type ReviewWeek struct {
	// From is the bucket's first day, as a date. Buckets are seven days
	// counted back from today rather than calendar weeks, because a
	// calendar week would make the newest bucket a partial one whose
	// dip is the calendar rather than the curator.
	From          string `json:"from"`
	Verifications int64  `json:"verifications"`
}

// StatsOutcomes is what callers reported back in the window — the
// evidence half of the loop (report_outcome).
type StatsOutcomes struct {
	Worked int64 `json:"worked"`
	Failed int64 `json:"failed"`
	// ConceptsUsed is how many distinct concepts were handed over in the
	// window — delivered in full, not merely listed in a ranking.
	ConceptsUsed int64 `json:"concepts_used"`
	// ConceptsReported is how many of those came back with an outcome.
	//
	// This is the coverage of the loop's evidence edge, and without it
	// the two counts above cannot be read. report_outcome is the one
	// signal nobody is obliged to send: an agent that never calls it
	// leaves the re-verification feed empty, and an empty feed is what a
	// healthy knowledge base looks like too. The difference between
	// these two numbers is which of those a deployment is looking at.
	ConceptsReported int64 `json:"concepts_reported"`
}

// StatsMisses is what was asked for and not found in the window: the
// questions this knowledge base could not answer, which is the list of
// what to write next (design doc 0051 §2).
type StatsMisses struct {
	// Recording says whether this deployment keeps misses at all. False
	// makes Count and Queries meaningless rather than zero — a public
	// deployment does not keep what strangers typed (§3.4), and any
	// deployment can turn it off.
	Recording bool `json:"recording"`
	// Withheld says the caller reads part of the bundle and these are
	// the whole instance's, so they are not shown. A miss has no id
	// (design doc 0069), so there is nothing to narrow it by — and
	// showing it unnarrowed would tell one team what every other team
	// searched for. Like Recording, it makes Count and Queries
	// meaningless rather than zero; unlike Recording, it is about who
	// asked rather than what the deployment keeps (design doc 0123).
	Withheld bool `json:"withheld,omitempty"`
	// Count is every miss in the window, including the ones whose query
	// did not make the Queries list.
	Count int64 `json:"count"`
	// Queries is the most-asked of them, most first.
	Queries []MissedQuery `json:"queries"`
}

// MissedQuery is one question, as it was asked, and how often it came
// back empty.
type MissedQuery struct {
	Query  string    `json:"query"`
	Count  int64     `json:"count"`
	LastAt time.Time `json:"last_at"`
}
