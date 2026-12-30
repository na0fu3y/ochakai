-- A turn holds no query result.
--
-- `latest` is the message a turn answered, cut to 1000 bytes. Where a
-- person ran the query the agent proposed, that message is the query and
-- its result, so a short query left the first rows in the table for the
-- 180 days a turn is kept — what the specification says is never kept.
-- The service leaves them out now; this takes them out of the turns kept
-- before it did, and leaves the query, which is what the page reads back.
UPDATE agent_turn
   SET latest = left(latest, strpos(latest, E'\n```\n\n結果(') + 3)
 WHERE latest LIKE '実行 SQL(%' AND strpos(latest, E'\n```\n\n結果(') > 0;
