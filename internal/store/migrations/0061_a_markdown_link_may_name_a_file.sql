-- A body's link to a .md path may name a markdown file rather than a
-- concept (decision 0162 keeps a .md without a type as a file at its own
-- path), and only what sits at the path says which (OKF SPEC §6.1). The
-- files column, which attributes a file to the concept whose body names
-- it, used to leave every .md target out; it now holds them too, and the
-- read decides — a file object at the path is attributed, a concept
-- there is the edge's target (decision 0165).
--
-- The column is derived from the body by the Go link reader, so this
-- file only lists the concepts to visit again, in the table migration
-- 0058 made for the same walk (backfillEdges). Nothing a concept says
-- changes, so no hash, timestamp or revision moves.
CREATE TABLE IF NOT EXISTS edge_backfill (
    id text PRIMARY KEY
);

INSERT INTO edge_backfill (id)
SELECT id FROM object WHERE id IS NOT NULL
ON CONFLICT (id) DO NOTHING;
