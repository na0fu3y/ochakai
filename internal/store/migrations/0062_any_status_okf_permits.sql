-- A status is the producer's string exactly as YAML yields it (decision
-- 0166): OKF sets no line, length or character limit on it, and neither
-- does ochakai any more. Migration 0059 restored the values it could
-- then hold — one line, up to 128 bytes, nothing to trim — and left two
-- kinds of row saying something their document does not: a value the
-- parser read as draft (more than one line, a control character, over
-- 128 bytes), and a quoted value whose surrounding space it trimmed.
--
-- The stored document kept what its producer wrote, and the frontmatter
-- index holds it exactly; read it back for every row whose column
-- disagrees. Only a string qualifies: a number is read as its text and
-- already indexed so, and an empty string is absence. The column has had
-- no check since 0059, and no index on it limits a value's length.
--
-- updated_at is deliberately untouched: it is the ETag version and
-- OKF's generated.at, and the document did not change.
UPDATE object
SET status = frontmatter->>'status'
WHERE id IS NOT NULL
  AND jsonb_typeof(frontmatter->'status') = 'string'
  AND frontmatter->>'status' <> ''
  AND status IS DISTINCT FROM frontmatter->>'status';
