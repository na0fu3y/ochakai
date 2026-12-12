-- ochakai's own frontmatter keys take the x-ochakai- prefix (decision
-- 0164): received becomes x-ochakai-received, status_note
-- x-ochakai-status-note, created_by x-ochakai-created-by, and via and
-- producer inside generated and verified entries x-ochakai-via and
-- x-ochakai-producer.
--
-- The new release reads none of the old names as its own, so a base's
-- own bytes have to move with it: a stored claim block left as
-- `received` would be read as a producer's key and the next export of
-- the concept would no longer round-trip. Revisions move too — their
-- documents are this instance's export form at the time, and
-- every one of those keys in them is this instance's.
--
-- The rewrite is Go (backfillPrefixedKeys), for the reason the link-form
-- backfill is: the key has to be renamed where it stands in text this
-- migration must not reformat, and the hash and the frontmatter index
-- re-derived from the result. All this file does is list the rows that
-- may need it. The pattern is loose on purpose — a body line that
-- happens to start with one of the words is listed, and the Go pass,
-- which reads only the frontmatter, leaves it alone.
CREATE TABLE IF NOT EXISTS prefixed_key_backfill (
    id text PRIMARY KEY
);

INSERT INTO prefixed_key_backfill (id)
SELECT id FROM object
 WHERE id IS NOT NULL AND doc ~ '\n *[''"]?(received|status_note|created_by)[''"]? *:'
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS prefixed_key_revision_backfill (
    path text NOT NULL,
    rev  int  NOT NULL,
    PRIMARY KEY (path, rev)
);

INSERT INTO prefixed_key_revision_backfill (path, rev)
SELECT path, rev FROM knowledge_revision
 WHERE doc ~ '\n *[''"]?(received|status_note|created_by|via|producer)[''"]? *:'
ON CONFLICT (path, rev) DO NOTHING;
