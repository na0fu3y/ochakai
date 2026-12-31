package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/store"
)

// A turn's opening question is cut to this, like a miss's query: it is the
// heading a conversation is listed under. A turn kept from outside is
// refused over it instead (KeepAgentTurn).
const maxTurnText = 1000

// The other two bounds on a turn kept from outside (design doc 0144 §2).
const (
	maxTurnRead = 100
	maxTurnSQL  = 16 << 10
)

// maxJobField bounds each name in a job; BigQuery's longest, the job id,
// is 1,024 characters.
const maxJobField = 1024

// RecordAgentTurn keeps one turn the deployment's own agent answered and
// returns its id and its conversation's (decision 0176): t.Conversation
// continued, or a new one when that is "". Like a usage event it is best
// effort: a turn that could not be kept is logged, and the answer still
// goes out — an id of "" says there is nothing to judge, and a
// conversation of "" that there is none to continue.
//
// The producer is this build, whatever the caller sent: the turn says
// which agent answered, and here that is ochakai's (design doc 0144 §3).
func (s *Service) RecordAgentTurn(ctx context.Context, t store.NewAgentTurn) (id, conversation string) {
	t.Actor = httpauth.Actor(ctx)
	t.Actor.Producer = s.agentProducer()
	t.Asked, t.Latest = cutText(t.Asked, maxTurnText), withoutResult(t.Latest)
	if t.Continues = t.Conversation != ""; !t.Continues {
		t.Conversation = rand.Text()
	}
	id, err := s.Store.RecordAgentTurn(ctx, t)
	switch {
	case err == nil:
		return id, t.Conversation
	case errors.Is(err, store.ErrNotFound):
		// The person deleted the conversation while this was being
		// answered. Nothing of it is kept, and that is not a failure.
		return "", ""
	}
	if s.Log != nil {
		s.Log.Warn("agent turn not kept", "error", err)
	}
	if t.Continues {
		return "", t.Conversation
	}
	return "", ""
}

// CheckConversation refuses a conversation the caller does not have, as
// one that is not there: somebody else's, one they deleted, one that never
// was. It is asked before the model is, so nothing is spent on an answer
// that has no place to go.
func (s *Service) CheckConversation(ctx context.Context, conversation string) error {
	ok, err := s.Store.HoldsConversation(ctx, domain.PrincipalOf(httpauth.Actor(ctx)), conversation)
	if err != nil {
		return err
	}
	if !ok {
		return store.ErrNotFound
	}
	return nil
}

// CheckTurnJob says whether a job is one a turn can keep. ochakai never
// looks it up: it holds no BigQuery permission to do that with.
func CheckTurnJob(j *store.TurnJob) error {
	if j == nil {
		return nil
	}
	if j.Project == "" || j.ID == "" || j.At.IsZero() {
		return Invalidf("job needs project, id and at: the BigQuery job the result came from, and when it ran")
	}
	for _, v := range []string{j.Project, j.Location, j.ID} {
		if len(v) > maxJobField {
			return Invalidf("a name in job exceeds %d bytes", maxJobField)
		}
	}
	return nil
}

// DeleteAgentTurn deletes a turn of the caller's and the rest of its
// conversation. What came of them stays: a verdict's outcome reports and
// the drafts written are the base's, not the conversation's.
//
// A read-only deployment allows it. It keeps the conversation there too,
// and what a person can leave behind they can take back.
func (s *Service) DeleteAgentTurn(ctx context.Context, id string) error {
	return s.Store.DeleteAgentTurn(ctx, domain.PrincipalOf(httpauth.Actor(ctx)), id)
}

// withoutResult is a message without the rows it carries. Where a person
// ran a proposed query, their next message is the query and its result, in
// the words of the web UI's asMessage; a turn keeps the query and never
// the result (docs/spec/architecture.md).
func withoutResult(text string) string {
	const fence = "\n```"
	if !strings.HasPrefix(text, "実行 SQL(") {
		return text
	}
	if i := strings.Index(text, fence+"\n\n結果("); i >= 0 {
		return text[:i+len(fence)]
	}
	return text
}

// AgentActor is who a draft the deployment's own agent writes is by
// (design doc 0142 §3): the agent, on behalf of the person who asked,
// using this build. It cannot be mistaken for something the person wrote,
// and a listing narrowed to created_by=process:ochakai finds every one.
func (s *Service) AgentActor(ctx context.Context) domain.Actor {
	return domain.Actor{
		Kind:     domain.ActorProcess,
		Name:     "ochakai",
		Via:      domain.PrincipalOf(httpauth.Actor(ctx)),
		Producer: s.agentProducer(),
	}
}

// agentProducer is the SPEC §7 producer the deployment's own agent's
// turns carry.
func (s *Service) agentProducer() string {
	v := "dev"
	if s.Config != nil && s.Config.Version != "" {
		v = s.Config.Version
	}
	return "ochakai/" + v
}

// TurnIn is a turn some other agent answered, as its application sends
// it (design doc 0144 §2): the question, what was read to answer it, and
// the query proposed, if any. Never the answer or a query's result.
type TurnIn struct {
	Asked string   `json:"asked"`
	Read  []string `json:"read"`
	SQL   string   `json:"sql"`
}

// KeepAgentTurn keeps a turn an agent other than the deployment's own
// answered, as the calling actor's, and returns it (design doc 0144).
// Unlike RecordAgentTurn it is a request rather than a side effect, so
// what it cannot keep whole it refuses rather than cuts, and every
// concept it names must be one the caller can read — a turn that read
// what is not there has nobody to report against when it is judged.
func (s *Service) KeepAgentTurn(ctx context.Context, in TurnIn) (*store.AgentTurn, error) {
	if err := s.readOnly(); err != nil {
		return nil, err
	}
	switch {
	case strings.TrimSpace(in.Asked) == "":
		return nil, Invalidf("asked is required: the question the answer was to")
	case len(in.Asked) > maxTurnText:
		return nil, Invalidf("asked exceeds %d bytes", maxTurnText)
	case in.Read == nil:
		return nil, Invalidf("read is required: the concepts the answer read, [] for none")
	case len(in.Read) > maxTurnRead:
		return nil, Invalidf("read names %d concepts; at most %d", len(in.Read), maxTurnRead)
	case len(in.SQL) > maxTurnSQL:
		return nil, Invalidf("sql exceeds %d bytes", maxTurnSQL)
	}
	read := make([]string, 0, len(in.Read))
	for _, id := range in.Read {
		if id = domain.Normalize(id); !slices.Contains(read, id) {
			read = append(read, id)
		}
	}
	sc, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	found, err := s.Store.GetManyDocs(ctx, read)
	if err != nil {
		return nil, err
	}
	for _, id := range read {
		// Missing and out of scope are one answer: outside a grant the
		// address holds nothing (design doc 0109 §4).
		if found[id] == nil || !sc.MayRead(id) {
			return nil, Invalidf("read names %q, which is not a concept you can read", id)
		}
	}
	id, err := s.Store.RecordAgentTurn(ctx, store.NewAgentTurn{
		Actor: httpauth.Actor(ctx), Asked: in.Asked, Latest: in.Asked, Read: read, SQL: in.SQL})
	if err != nil {
		return nil, err
	}
	return s.Store.AgentTurn(ctx, id)
}

// Judgment is the person's verdict on one answer.
type Judgment struct {
	Verdict string   `json:"verdict"` // good or bad
	Note    string   `json:"note"`
	Blame   []string `json:"blame"` // bad only: the concepts that misled it
}

// JudgeResult is the judged turn and the outcome reports it became.
type JudgeResult struct {
	Turn     *store.AgentTurn `json:"turn"`
	Reported []string         `json:"reported"`
}

// JudgeAgentTurn records the verdict of the person who asked, once, and
// turns it into their own outcome reports (design doc 0142 §3): good is
// "worked" for every concept the answer read, bad is "failed" only for
// the ones the person blamed. A verdict is not a verification and moves
// no tier.
func (s *Service) JudgeAgentTurn(ctx context.Context, id string, j Judgment) (*JudgeResult, error) {
	if err := s.readOnly(); err != nil {
		return nil, err
	}
	t, err := s.Store.AgentTurn(ctx, id)
	if err != nil {
		return nil, err
	}
	// Only the person who asked judges the answer. Anybody else is told
	// the turn is not there, the way a read outside a grant is (0109).
	if t.Actor != domain.PrincipalOf(httpauth.Actor(ctx)) {
		return nil, store.ErrNotFound
	}
	switch j.Verdict {
	case "good":
		if len(j.Blame) > 0 {
			return nil, Invalidf("blame goes with a bad verdict: a good answer blames nothing")
		}
	case "bad":
		for _, b := range j.Blame {
			if !slices.Contains(t.Read, b) {
				return nil, Invalidf("blame names %q, which this answer did not read", b)
			}
		}
	default:
		return nil, Invalidf("verdict is %q; it is good or bad", j.Verdict)
	}
	if utf8.RuneCountInString(j.Note) > maxOutcomeNote {
		return nil, Invalidf("note exceeds %d characters", maxOutcomeNote)
	}
	fresh, err := s.Store.JudgeAgentTurn(ctx, id, j.Verdict, j.Note, j.Blame)
	if err != nil {
		return nil, err
	}
	if !fresh {
		return nil, Invalidf("this answer has already been judged")
	}
	outcome, targets := domain.EventWorked, t.Read
	if j.Verdict == "bad" {
		outcome, targets = domain.EventFailed, j.Blame
	}
	res := &JudgeResult{Reported: []string{}}
	for _, cid := range targets {
		// A concept deleted or moved since the answer read it has nothing
		// to report against; the verdict stands without it.
		if _, err := s.ReportOutcome(ctx, cid, outcome, j.Note); err != nil {
			if errors.Is(err, store.ErrNotFound) || errors.Is(err, ErrForbidden) {
				continue
			}
			return nil, err
		}
		res.Reported = append(res.Reported, cid)
	}
	if res.Turn, err = s.Store.AgentTurn(ctx, id); err != nil {
		return nil, err
	}
	return res, nil
}

// AgentTurns lists turns for the agent's own reading: what the caller
// asked themselves (see AgentTurnPage). It reads what was asked and how it
// was judged, so the answers and the length of a message are left out: one
// long conversation would otherwise take the whole result.
func (s *Service) AgentTurns(ctx context.Context, verdict string, limit int) ([]store.AgentTurn, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	page, err := s.AgentTurnPage(ctx, verdict, limit, "")
	if err != nil {
		return nil, err
	}
	for i := range page.Turns {
		page.Turns[i].Answer = ""
		page.Turns[i].Latest = cutText(page.Turns[i].Latest, maxTurnText)
	}
	return page.Turns, nil
}

// TurnPage is one page of turns, and the cursor to the next when there
// may be one.
type TurnPage struct {
	Turns  []store.AgentTurn `json:"turns"`
	Cursor string            `json:"cursor,omitempty"`
}

// AgentTurnPage lists turns newest first under the same scope as
// AgentTurns — the REST face of what the agent reads (design doc 0144
// §4). Unlike the agent's tool it says when a value is not one it takes.
func (s *Service) AgentTurnPage(ctx context.Context, verdict string, limit int, cursor string) (*TurnPage, error) {
	if verdict != "" && verdict != "good" && verdict != "bad" {
		return nil, Invalidf("verdict is %q; it is good or bad", verdict)
	}
	if limit == 0 {
		limit = 30
	}
	if limit < 0 || limit > 100 {
		return nil, Invalidf("limit is %d; it is 1 to 100", limit)
	}
	// A turn is the asker's, whether or not the deployment has an access
	// policy. It holds what a person typed and the query they were
	// proposed, and it has no concept to be scoped by, so the policy's
	// default of no boundary is not an answer for it: on a deployment with
	// no rules every caller holds the whole bundle (RequireAdmin passes),
	// and that is a fact about the knowledge, not about who asked what. An
	// administrator reads their own, like everybody (decision 0174).
	f := store.AgentTurnFilter{Actor: domain.PrincipalOf(httpauth.Actor(ctx)), Verdict: verdict, Limit: limit}
	if cursor != "" {
		after, err := decodeTurnCursor(cursor)
		if err != nil {
			return nil, err
		}
		f.After = after
	}
	turns, err := s.Store.AgentTurns(ctx, f)
	if err != nil {
		return nil, err
	}
	page := &TurnPage{Turns: turns}
	if page.Turns == nil {
		page.Turns = []store.AgentTurn{}
	}
	if len(turns) == limit {
		last := turns[len(turns)-1]
		page.Cursor = base64.RawURLEncoding.EncodeToString(
			[]byte(last.At.UTC().Format(time.RFC3339Nano) + "|" + last.ID))
	}
	return page, nil
}

func decodeTurnCursor(enc string) (*store.AgentTurnKey, error) {
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return nil, malformedCursor()
	}
	at, id, ok := strings.Cut(string(raw), "|")
	if !ok || id == "" {
		return nil, malformedCursor()
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, malformedCursor()
	}
	return &store.AgentTurnKey{At: t, ID: id}, nil
}

func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

// ApplyAgentRevision writes one revision the deployment's own agent
// proposed in a turn, at the asking person's say-so (design doc 0149).
//
// What is written is the document the turn kept, never one the caller
// sends: the record says the agent wrote it (process:ochakai via the
// person), and that has to be true of every byte. Only the person who
// asked may apply it, as only they may judge the answer. The draft must
// still be a draft nobody has ruled on, and still be what the agent read
// — the kept content hash is the write's precondition, so a draft edited
// or applied since is a 412 rather than an overwrite.
func (s *Service) ApplyAgentRevision(ctx context.Context, turnID, conceptID string) (*domain.Knowledge, error) {
	if err := s.readOnly(); err != nil {
		return nil, err
	}
	t, err := s.Store.AgentTurn(ctx, turnID)
	if err != nil {
		return nil, err
	}
	if t.Actor != domain.PrincipalOf(httpauth.Actor(ctx)) {
		return nil, store.ErrNotFound
	}
	id := domain.Normalize(conceptID)
	var rev *store.TurnRevision
	for i := range t.Revisions {
		if t.Revisions[i].ID == id {
			rev = &t.Revisions[i]
		}
	}
	if rev == nil {
		return nil, store.ErrNotFound
	}
	k, err := s.RevisableDraft(ctx, id, rev.Document)
	if err != nil {
		return nil, err
	}
	updated, _, err := s.Update(ctx, k, s.AgentActor(ctx), &rev.Base)
	return updated, err
}

// ErrAgentWritesNoSkill refuses the deployment's own agent a Skill, new or
// revised. A Skill is instructions that agents follow, so one an agent
// writes is an agent instructing the next one; a person writes those.
var ErrAgentWritesNoSkill = Invalidf("the agent does not write a %s: it is the procedure agents follow, and a person writes it; say in the answer what it should say",
	domain.TypeSkills)

// RevisableDraft parses document as the next version of the draft at id
// and says whether the agent may propose it: the draft is the caller's to
// write, nobody has ruled on it, it is still a draft, the document keeps it
// one (design doc 0149), and neither of the two is a Skill. It returns the knowledge to write.
func (s *Service) RevisableDraft(ctx context.Context, id, document string) (*domain.Knowledge, error) {
	if err := s.readOnly(); err != nil {
		return nil, err
	}
	// Not RefuseIfCurated: its refusal is written for an MCP agent
	// (report_outcome, put_concept, no If-Match), and this path answers
	// the person applying over REST as well as the deployment's agent.
	if err := s.mayWrite(ctx, id); err != nil {
		return nil, err
	}
	cur, err := s.Store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Curated() {
		return nil, Invalidf("%s was ruled on (%s): only a draft nobody has ruled on is revised this way; write a new draft that links it instead", id, cur.Ruling())
	}
	if cur.Status != domain.StatusDraft {
		return nil, Invalidf("%s is %s, not a draft: only a draft nobody has ruled on is revised this way; write a new draft that links it instead", id, cur.Status)
	}
	d, _, err := okf.Parse([]byte(document))
	if err != nil {
		return nil, err
	}
	k := d.Knowledge
	k.ID = id
	switch k.Status {
	case "", domain.StatusDraft:
		k.Status = domain.StatusDraft
	default:
		return nil, Invalidf("the document says status: %s; a revision keeps the draft a draft", k.Status)
	}
	if cur.Type == domain.TypeSkills || k.Type == domain.TypeSkills {
		return nil, ErrAgentWritesNoSkill
	}
	return &k, nil
}
