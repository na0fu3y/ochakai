-- OKF v0.3 widened what a concept's edges are, and what a stale_after
-- that does not parse means.
--
-- The bundle graph has two kinds of edge (SPEC §6.4): a link in the body,
-- and a path field (resource, sources[].resource, computation,
-- executor.resource, attester.resource, superseded_by) that resolves to a
-- concept. A link is also more than an inline [text](target) — a
-- reference-style link is one (§6.1) — and a target is a URI reference,
-- so my%20concept.md names the concept "my concept" (§6). The links
-- column was derived under the narrower reading, so every concept's is
-- derived again.
--
-- And a stale_after that is not an instant used to be dropped on the way
-- in, which read as no expiry at all. SPEC §5.5 says such a value is
-- never fresh, so the column is read again from the stored document.
--
-- The work is Go (backfillEdges): the parser that decides what a link and
-- a path are has to be the one that already does. This file only lists
-- the concepts it has to visit. Nothing a concept says changes, so no
-- hash, timestamp or revision moves.
CREATE TABLE IF NOT EXISTS edge_backfill (
    id text PRIMARY KEY
);

INSERT INTO edge_backfill (id)
SELECT id FROM object WHERE id IS NOT NULL
ON CONFLICT (id) DO NOTHING;
