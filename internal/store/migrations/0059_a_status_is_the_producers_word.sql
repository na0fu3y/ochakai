-- A status is the value its producer wrote (decision 0163). OKF SPEC
-- §5.4 defines draft, stable and deprecated and keeps every other value:
-- "A value that is not in this list is not `stable`. Consumers that
-- filter to current knowledge exclude the concept. Consumers SHOULD show
-- the raw value." The check below held the column to the three, so an
-- import read any other value as draft and indexed that instead. The
-- write path now decides what a status may be (one line, up to 128
-- bytes, no control character), the same way it decides a type, and the
-- column holds it as written.
ALTER TABLE object DROP CONSTRAINT IF EXISTS knowledge_status_check;

-- The stored document always kept what its producer wrote; only the
-- index column said draft. Read the value back out of the frontmatter
-- index for the rows that were demoted, so a concept imported before
-- this release says what its document says without being written again.
-- Only a string that the write path would hold as it is qualifies — one
-- line within 128 bytes, no control character, nothing to trim — which
-- is what the parser would read today; anything else stays draft, as
-- the parser would still read it.
--
-- updated_at is deliberately untouched: it is the ETag version and
-- OKF's generated.at, and the document did not change.
UPDATE object
SET status = frontmatter->>'status'
WHERE id IS NOT NULL
  AND status = 'draft'
  AND jsonb_typeof(frontmatter->'status') = 'string'
  AND frontmatter->>'status' NOT IN ('draft', 'stable', 'deprecated', '')
  AND octet_length(frontmatter->>'status') <= 128
  AND frontmatter->>'status' !~ '[[:cntrl:]]'
  AND frontmatter->>'status' ~ '^\S(.*\S)?$';
