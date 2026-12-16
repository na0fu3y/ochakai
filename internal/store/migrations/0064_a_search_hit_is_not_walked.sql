-- The recent counts the two usage feeds rank by (sort=usage, sort=failed)
-- and GET /usage/{id} reports read fetched and failed events from the
-- raw rows, and the outcome notes read worked and failed. None of them
-- reads a search hit — yet nearly every row is one: a search records a
-- hit for each id it returns, against at most one fetch. Walking
-- knowledge_event_target (knowledge_id, at) visited every one of those
-- rows and the heap page each sat on, so the feeds slowed down with
-- search traffic rather than with the queue they list (issue 1070: a
-- base at ~1,700 searches a day took close to a minute cold).
--
-- An index over the rows that are not search hits, covering event so
-- the counts are read off it. The queries name the events they count
-- (event IN (...)), which is what lets the planner prove they imply
-- this predicate; a query that only filtered on event in an aggregate
-- would never reach it.
--
-- Not CONCURRENTLY: the runner applies each file in a transaction,
-- which refuses it. Writes to knowledge_event wait for the build and
-- reads do not; the usage flush keeps buffering in memory meanwhile, as
-- it does across any stall.
CREATE INDEX IF NOT EXISTS knowledge_event_target_no_hits
    ON knowledge_event (knowledge_id, at) INCLUDE (event)
    WHERE event <> 'search_hit';
