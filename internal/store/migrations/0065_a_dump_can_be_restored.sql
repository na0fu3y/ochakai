-- A dump of this database can be restored.
--
-- pg_dump writes `search_path = ''` at the top of what it produces, so
-- that every name in the dump means the schema it came from. The names
-- pg_dump writes are qualified; the ones inside a function body are text
-- it copies. ochakai_search_tsv calls ochakai_cjk_class unqualified, and
-- object.search_tsv is generated from it (0036) — so CREATE TABLE object
-- planned that expression, found no such function under an empty path,
-- and failed. Everything after it that names the table failed too, and
-- what a restore produced was a database without a single concept in it.
--
-- The trigger functions have the same gap at a different moment. A full
-- restore creates triggers after the rows, so it never reaches them;
-- loading only the data into a database already migrated fires them on
-- every row.
--
-- So each function that names something else of ochakai's carries the
-- schema it is found in. That is read from where the functions are,
-- because it need not be public, and it is not SET ... FROM CURRENT:
-- the usual path is `"$user", public`, and "$user" is whoever restores
-- the dump, not whoever the tables were made for.
--
-- A SET clause keeps a function from being inlined. None of these could
-- be before: each one's body has a FROM, a subquery, or is plpgsql.
-- ochakai_cjk_class, ochakai_identifiers and ochakai_synonym_text name
-- nothing but PostgreSQL's own, and are left alone.
--
-- Only the catalog changes. The bodies are the ones that computed what
-- is stored, so there is nothing to compute again and no row is written.
--
-- **CREATE OR REPLACE FUNCTION drops the clause.** A later migration
-- that replaces one of these ends with this block again;
-- TestFunctionsRunWithAnEmptySearchPath fails when it does not.
DO $$
DECLARE
    home text := (
        SELECT n.nspname
        FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
        WHERE p.oid = 'ochakai_cjk_class()'::regprocedure);
    fn regprocedure;
BEGIN
    FOREACH fn IN ARRAY ARRAY[
        'ochakai_cjk_bigrams(text)'::regprocedure,
        'ochakai_search_tsv(text)',
        'ochakai_search_text(text, text, text, text[], text)',
        'ochakai_knowledge_search_text()',
        'ochakai_file_search_text()',
        'ochakai_attachment_search_text()'
    ] LOOP
        EXECUTE format('ALTER FUNCTION %s SET search_path = %I', fn, home);
    END LOOP;
END $$;
