-- A type is the producer's string exactly as YAML yields it (decision
-- 0167): OKF sets no line, length or character limit on it, and neither
-- does ochakai any more. Until now the write path trimmed it, so a quoted
-- type with surrounding space, and a block scalar's final line break,
-- were indexed without them while the stored document kept them.
--
-- Read the type back out of the frontmatter index for every row whose
-- column disagrees, in NFC as the write path still indexes it (design
-- doc 0022). Only a string that names a kind qualifies — one that is not
-- only whitespace — which is every row that is a concept: a document
-- without one was never stored as a concept. A type that was refused
-- before this (more than one line, over 128 bytes, a control character)
-- was kept as a renamed `.markdown` file and is not a row here; importing
-- the bundle again stores it as the concept it is. No check and no index
-- on the column limits a value's length.
--
-- updated_at is deliberately untouched: it is the ETag version and
-- OKF's generated.at, and the document did not change.
UPDATE object
SET type = normalize(frontmatter->>'type', NFC)
WHERE id IS NOT NULL
  AND jsonb_typeof(frontmatter->'type') = 'string'
  AND frontmatter->>'type' ~ '[^[:space:]]'
  AND type IS DISTINCT FROM normalize(frontmatter->>'type', NFC);
