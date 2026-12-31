-- A conversation with the deployment's own agent is kept (decision 0176).
--
-- A turn gets the conversation it belongs to, the answer's text, and the
-- BigQuery job whose result the message it answered carried. The rows of
-- that result are still never here: the job is where they are read from.
--
-- '' is a turn of no conversation: one kept before this, or one another
-- agent answered. Those stay measurement and go at 180 days; a turn of a
-- conversation stays until the person who asked deletes it.
ALTER TABLE agent_turn
    ADD COLUMN IF NOT EXISTS conversation text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS answer       text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS job          jsonb;

CREATE INDEX IF NOT EXISTS agent_turn_conversation_idx ON agent_turn (conversation);
