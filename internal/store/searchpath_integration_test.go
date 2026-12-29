package store

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// TestFunctionsRunWithAnEmptySearchPath runs everything the migrations
// define the way a restore runs it: with an empty search_path, as
// somebody other than the role the tables were made for.
//
// pg_dump sets that path at the top of every dump, so a function that
// finds another by an unqualified name works in the database it was
// written for and nowhere the dump is taken. From migration 0036 to 0064
// that was ochakai_search_tsv, which object.search_tsv is generated
// from: restoring a dump failed at CREATE TABLE object, and psql, which
// carries on after an error, exited 0 over a database holding none of
// the concepts.
//
// This is not pg_dump itself, because pg_dump refuses a server newer
// than it is and the machine running the tests need not have one. It is
// the condition pg_dump creates.
func TestFunctionsRunWithAnEmptySearchPath(t *testing.T) {
	ctx := context.Background()

	// Installed through "$user", PostgreSQL's default first entry, into a
	// schema that is not public. A function that carries the path it was
	// created under rather than the schema it is in still passes when the
	// role that made it asks; the queries below are asked by another.
	u, err := url.Parse(testdb.Private(t, "searchpath"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("options", `-csearch_path="$user",public`)
	u.RawQuery = q.Encode()
	s, err := New(ctx, u.String(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if _, err := s.pool.Exec(ctx, `CREATE SCHEMA AUTHORIZATION CURRENT_USER`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}

	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	if err := s.Create(ctx, &domain.Knowledge{
		Type: domain.TypeMetrics, ID: "metrics/revenue", Title: "売上高", Status: domain.StatusDraft,
		Body: "ＢｉｇＱｕｅｒｙ の order_items を月ごとに足す。", CreatedBy: actor,
	}, false); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`INSERT INTO object (path, type, title, created_by_kind, created_by_name)
		 VALUES ('metrics/revenue/内訳.csv', '', '', 'human', 'test')`,
		`INSERT INTO blob (sha256, media_type, size) VALUES ('x', 'text/csv', 1)`,
	} {
		if _, err := s.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}

	var schema, generated string
	if err := s.pool.QueryRow(ctx, `
		SELECT current_schema(), pg_get_expr(d.adbin, d.adrelid)
		FROM pg_attrdef d JOIN pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum
		WHERE d.adrelid = 'object'::regclass AND a.attname = 'search_tsv'`).Scan(&schema, &generated); err != nil {
		t.Fatal(err)
	}
	if schema == "public" {
		t.Fatal("the migrations ran in public, so nothing here would notice a function that only looks there")
	}
	home := pgx.Identifier{schema}.Sanitize()
	// The somebody else. A role PostgreSQL ships, because one created here
	// would belong to the whole server and outlive this database.
	if _, err := s.pool.Exec(ctx, strings.ReplaceAll(`
		GRANT ALL ON SCHEMA HOME TO pg_read_all_data;
		GRANT ALL ON ALL TABLES IN SCHEMA HOME TO pg_read_all_data`, "HOME", home)); err != nil {
		t.Fatal(err)
	}

	// restoring runs fn under the conditions of a restore and leaves
	// nothing behind.
	restoring := func(t *testing.T, fn func(tx pgx.Tx)) {
		t.Helper()
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck // rollback is the cleanup
		for _, set := range []string{`SET LOCAL ROLE pg_read_all_data`, `SET LOCAL search_path = ''`} {
			if _, err := tx.Exec(ctx, set); err != nil {
				t.Fatal(err)
			}
		}
		fn(tx)
	}

	// What reaches each function, HOME being the schema. A trigger
	// function is reached by the write that fires it.
	reach := map[string]string{
		`ochakai_cjk_class()`:                             `SELECT HOME.ochakai_cjk_class()`,
		`ochakai_cjk_bigrams(text)`:                       `SELECT HOME.ochakai_cjk_bigrams('売上高 revenue')`,
		`ochakai_identifiers(text)`:                       `SELECT HOME.ochakai_identifiers('a order_items b')`,
		`ochakai_synonym_text(jsonb)`:                     `SELECT HOME.ochakai_synonym_text('{"synonyms": ["売上"]}')`,
		`ochakai_search_tsv(text)`:                        `SELECT HOME.ochakai_search_tsv('売上高 order_items')`,
		`ochakai_search_text(text,text,text,text[],text)`: `SELECT HOME.ochakai_search_text('metrics/revenue', '', '', '{}', '')`,
		`ochakai_knowledge_search_text()`:                 `UPDATE HOME.object SET title = title WHERE id IS NOT NULL`,
		`ochakai_file_search_text()`:                      `UPDATE HOME.object SET path = path WHERE id IS NULL`,
		`ochakai_attachment_search_text()`: `
			INSERT INTO HOME.attachment (knowledge_id, name, sha256, created_by_kind, created_by_name)
			VALUES ('metrics/revenue', '内訳.csv', 'x', 'human', 'test')`,
	}
	// Everything the migrations define, so that a function added later is
	// either listed above or fails here. Extensions bring their own.
	rows, err := s.pool.Query(ctx, `
		SELECT p.oid::regprocedure::text FROM pg_proc p
		WHERE p.pronamespace = current_schema()::regnamespace
		  AND NOT EXISTS (SELECT 1 FROM pg_depend d
		                  WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	functions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(functions) < len(reach) {
		t.Errorf("the database has %d functions and this test reaches %d: %v", len(functions), len(reach), functions)
	}

	const indexed = `SELECT search_text, search_tsv::text FROM HOME.object WHERE id IS NOT NULL`
	var text, tsv string
	if err := s.pool.QueryRow(ctx, strings.ReplaceAll(indexed, "HOME", home)).Scan(&text, &tsv); err != nil {
		t.Fatal(err)
	}
	for _, f := range functions {
		t.Run(f, func(t *testing.T) {
			sql, ok := reach[f]
			if !ok {
				t.Fatal("no statement here reaches this function; add one")
			}
			restoring(t, func(tx pgx.Tx) {
				tag, err := tx.Exec(ctx, strings.ReplaceAll(sql, "HOME", home))
				if err != nil {
					t.Fatalf("a restore, or a load into a restored database, would fail here: %v\n"+
						"a function that names something of ochakai's carries the schema it is in; see migration 0065", err)
				}
				if tag.RowsAffected() == 0 {
					t.Fatal("the statement touched no row, so it reached nothing")
				}
				var gotText, gotTSV string
				if err := tx.QueryRow(ctx, strings.ReplaceAll(indexed, "HOME", home)).Scan(&gotText, &gotTSV); err != nil {
					t.Fatal(err)
				}
				if gotText != text || gotTSV != tsv {
					t.Errorf("the concept is indexed differently under an empty search_path:\n got %q %q\nwant %q %q",
						gotText, gotTSV, text, tsv)
				}
			})
		})
	}

	// The table itself, as the dump creates and then fills it.
	t.Run("the generated column", func(t *testing.T) {
		restoring(t, func(tx pgx.Tx) {
			// What pg_dump would print: under an empty path the
			// expression comes back with its function qualified.
			var expr string
			if err := tx.QueryRow(ctx, `
				SELECT pg_get_expr(adbin, adrelid) FROM pg_attrdef
				WHERE adrelid = $1::regclass AND pg_get_expr(adbin, adrelid) LIKE '%search_tsv%'`,
				home+".object").Scan(&expr); err != nil {
				t.Fatal(err)
			}
			if expr == generated {
				t.Fatalf("%q does not name the function's schema, so this is not what a dump holds", expr)
			}
			if _, err := tx.Exec(ctx, strings.ReplaceAll(`CREATE TABLE HOME.restored (
				search_text text, search_tsv tsvector GENERATED ALWAYS AS (`+expr+`) STORED)`, "HOME", home)); err != nil {
				t.Fatalf("restoring a dump would fail at CREATE TABLE object: %v", err)
			}
			if _, err := tx.Exec(ctx, strings.ReplaceAll(
				`INSERT INTO HOME.restored (search_text) SELECT search_text FROM HOME.object WHERE id IS NOT NULL`, "HOME", home)); err != nil {
				t.Fatalf("restoring a dump would fail at the rows of object: %v", err)
			}
			var got string
			if err := tx.QueryRow(ctx, strings.ReplaceAll(`SELECT search_tsv::text FROM HOME.restored`, "HOME", home)).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != tsv {
				t.Errorf("the restored row is indexed as %q, want %q", got, tsv)
			}
		})
	})
}
