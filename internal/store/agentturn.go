package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// AgentTurn is one answered turn. The agent that answered may be the
// deployment's own or any other that read the base (design doc 0144), and
// Via and Producer say which.
//
// One the deployment's own agent answered belongs to a Conversation and
// keeps the Answer's text; it stays until the person who asked deletes it
// (decision 0176). Any other is kept for the loop alone — its shape, not
// its contents — and goes at 180 days.
type AgentTurn struct {
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
	Actor    string    `json:"by"`
	Via      string    `json:"via,omitempty"`
	Producer string    `json:"producer,omitempty"`
	Asked    string    `json:"asked"`
	Latest   string    `json:"latest"`
	// Conversation is "" for a turn of none.
	Conversation string `json:"conversation,omitempty"`
	Answer       string `json:"answer,omitempty"`
	// Job is the query job whose result Latest was sent with.
	Job         *TurnJob `json:"job,omitempty"`
	Read        []string `json:"read"`
	ProposedSQL string   `json:"proposed_sql,omitempty"`
	Drafts      []string `json:"drafts,omitempty"`
	// Revisions are what the agent proposed to change in drafts nobody
	// has ruled on, for the person who asked to apply (design doc 0149).
	Revisions []TurnRevision `json:"revisions,omitempty"`
	Verdict   string         `json:"verdict,omitempty"`
	Note      string         `json:"note,omitempty"`
	Blamed    []string       `json:"blamed,omitempty"`
	JudgedAt  *time.Time     `json:"judged_at,omitempty"`
}

// TurnRevision is one change the agent proposed to a draft: the whole
// document it would become, and the content hash of the draft it was
// proposed against (design doc 0149).
type TurnRevision struct {
	ID       string `json:"id"`
	Document string `json:"document"`
	Base     string `json:"base"`
}

// TurnJob is where a query's result is read from, as the person who ran
// it: the BigQuery job, and when they ran it. The rows are never kept.
type TurnJob struct {
	Project  string    `json:"project"`
	Location string    `json:"location"`
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
}

// NewAgentTurn is a turn to keep. Drafts are the concepts it wrote and
// Revisions the changes it proposed, which only the deployment's own
// agent does; so is belonging to a Conversation.
type NewAgentTurn struct {
	Actor        domain.Actor
	Conversation string
	// Continues says the conversation already holds a turn, so that one
	// deleted while the answer was being written is not brought back.
	Continues     bool
	Asked, Latest string
	Answer        string
	Job           *TurnJob
	Read          []string
	SQL           string
	Drafts        []string
	Revisions     []TurnRevision
}

// RecordAgentTurn keeps one turn and returns its id, or ErrNotFound when
// it continues a conversation that is no longer there.
func (s *Store) RecordAgentTurn(ctx context.Context, t NewAgentTurn) (string, error) {
	if t.Read == nil {
		t.Read = []string{}
	}
	if t.Drafts == nil {
		t.Drafts = []string{}
	}
	if t.Revisions == nil {
		t.Revisions = []TurnRevision{}
	}
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if t.Continues {
			if err := lockConversation(ctx, tx, t.Conversation); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `
			INSERT INTO agent_turn (actor_kind, actor_name, actor_via, producer, asked, latest, read_ids, proposed_sql,
				drafts, revisions, conversation, answer, job)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
			WHERE NOT $14 OR EXISTS (SELECT 1 FROM agent_turn WHERE conversation = $11)
			RETURNING id::text`,
			t.Actor.Kind, t.Actor.Name, t.Actor.Via, t.Actor.Producer, t.Asked, t.Latest, t.Read, t.SQL,
			t.Drafts, t.Revisions, t.Conversation, t.Answer, t.Job, t.Continues).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	s.maybePruneEvents(ctx)
	return id, nil
}

// lockConversation orders the answer being kept against the deletion of
// its conversation, until the transaction ends: without it the insert can
// see a turn the delete is about to remove, and outlive it.
func lockConversation(ctx context.Context, tx pgx.Tx, conversation string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('agent_turn:' || $1, 0))`, conversation)
	return err
}

// HoldsConversation says whether actor ("kind:name") has a conversation
// of that id.
func (s *Store) HoldsConversation(ctx context.Context, actor, conversation string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT $2 <> '' AND EXISTS (SELECT 1 FROM agent_turn
		WHERE conversation = $2 AND actor_kind || ':' || actor_name = $1)`, actor, conversation).Scan(&ok)
	return ok, err
}

// DeleteAgentTurn deletes actor's turn and every other turn of its
// conversation, or returns ErrNotFound when actor has no such turn.
func (s *Store) DeleteAgentTurn(ctx context.Context, actor, id string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var conversation string
		err := tx.QueryRow(ctx, `SELECT conversation FROM agent_turn
			WHERE id::text = $1 AND actor_kind || ':' || actor_name = $2`, id, actor).Scan(&conversation)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if conversation == "" {
			_, err = tx.Exec(ctx, `DELETE FROM agent_turn WHERE id::text = $1`, id)
			return err
		}
		if err := lockConversation(ctx, tx, conversation); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM agent_turn WHERE conversation = $1`, conversation)
		return err
	})
}

const agentTurnColumns = `id::text, at, actor_kind || ':' || actor_name, actor_via, producer, asked, latest,
	conversation, answer, job, read_ids, proposed_sql, drafts, revisions, verdict, note, blamed, judged_at`

func scanAgentTurn(row pgx.Row) (*AgentTurn, error) {
	t := &AgentTurn{}
	err := row.Scan(&t.ID, &t.At, &t.Actor, &t.Via, &t.Producer, &t.Asked, &t.Latest,
		&t.Conversation, &t.Answer, &t.Job, &t.Read, &t.ProposedSQL, &t.Drafts, &t.Revisions, &t.Verdict, &t.Note, &t.Blamed, &t.JudgedAt)
	return t, err
}

// AgentTurn returns one turn, or ErrNotFound. An id that is not a uuid is
// a turn that does not exist rather than a malformed request.
func (s *Store) AgentTurn(ctx context.Context, id string) (*AgentTurn, error) {
	t, err := scanAgentTurn(s.pool.QueryRow(ctx,
		`SELECT `+agentTurnColumns+` FROM agent_turn WHERE id::text = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

// JudgeAgentTurn records the person's judgment, once. It reports whether
// the turn was still unjudged; a turn already judged is left alone.
func (s *Store) JudgeAgentTurn(ctx context.Context, id, verdict, note string, blamed []string) (bool, error) {
	if blamed == nil {
		blamed = []string{}
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE agent_turn SET verdict = $2, note = $3, blamed = $4, judged_at = now()
		WHERE id::text = $1 AND verdict = ''`, id, verdict, note, blamed)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// AgentTurnFilter narrows a listing of turns.
type AgentTurnFilter struct {
	// Actor, when set, is the only asker whose turns are listed
	// ("kind:name").
	Actor   string
	Verdict string // "", "good" or "bad"
	Limit   int
	// After, when set, is the last turn of the previous page: the listing
	// resumes strictly below it in (at, id) order.
	After *AgentTurnKey
}

// AgentTurnKey is a turn's place in the newest-first order.
type AgentTurnKey struct {
	At time.Time
	ID string
}

// AgentTurns lists turns newest first.
func (s *Store) AgentTurns(ctx context.Context, f AgentTurnFilter) ([]AgentTurn, error) {
	var afterAt *time.Time
	afterID := ""
	if f.After != nil {
		afterAt, afterID = &f.After.At, f.After.ID
	}
	rows, err := s.pool.Query(ctx, `SELECT `+agentTurnColumns+` FROM agent_turn
		WHERE ($1 = '' OR actor_kind || ':' || actor_name = $1)
		  AND ($2 = '' OR verdict = $2)
		  AND ($4::timestamptz IS NULL OR (at, id::text) < ($4, $5))
		ORDER BY at DESC, id::text DESC LIMIT $3`, f.Actor, f.Verdict, f.Limit, afterAt, afterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentTurn
	for rows.Next() {
		t, err := scanAgentTurn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// AgentTurnCounts is what the window saw: turns answered, and how the
// people who asked judged them.
func (s *Store) AgentTurnCounts(ctx context.Context, since time.Time) (turns, good, bad int64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE verdict = 'good'), count(*) FILTER (WHERE verdict = 'bad')
		FROM agent_turn WHERE at >= $1`, since).Scan(&turns, &good, &bad)
	return
}
