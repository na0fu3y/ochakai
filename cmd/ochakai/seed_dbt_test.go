package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
)

func dbtFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "dbt-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// dbtBundle is what seed prints for a manifest, parsed back: each concept
// by its id.
func dbtBundle(t *testing.T, data []byte, prefix string) map[string]domain.Knowledge {
	t.Helper()
	m, err := readDBTManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	p, err := projectDBT(m, prefix)
	if err != nil {
		t.Fatal(err)
	}
	buf := &bytes.Buffer{}
	if err := writeDBTBundle(buf, p); err != nil {
		t.Fatal(err)
	}
	out := map[string]domain.Knowledge{}
	for name, doc := range bundleOf(t, buf.Bytes()) {
		d, notes, err := okf.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s: seed wrote a document the parser refuses: %v\n%s", name, err, doc)
		}
		if len(notes) > 0 {
			t.Errorf("%s: the parser read it with notes %v — seed should write what it means", name, notes)
		}
		k := d.Knowledge
		k.ID = strings.TrimSuffix(name, ".md")
		k.Links = domain.DeriveLinks(&k)
		out[k.ID] = k
	}
	return out
}

// The manifest is told from a schema listing by its shape, so neither
// input needs a flag and a listing reads exactly as it did.
func TestIsDBTManifest(t *testing.T) {
	for name, tc := range map[string]struct {
		in   string
		want bool
	}{
		"manifest":            {string(dbtFixture(t)), true},
		"array of rows":       {`[{"table_schema":"s","table_name":"t","column_name":"c"}]`, false},
		"one row per line":    {"{\"table_schema\":\"s\",\"table_name\":\"t\"}\n{\"table_schema\":\"s\",\"table_name\":\"u\"}", false},
		"catalog.json":        {`{"metadata":{"dbt_schema_version":"https://schemas.getdbt.com/dbt/catalog/v1.json"},"nodes":{}}`, false},
		"run_results.json":    {`{"metadata":{"dbt_schema_version":"https://schemas.getdbt.com/dbt/run-results/v6.json"}}`, false},
		"empty":               {"", false},
		"not json":            {"{oops", false},
		"metadata, no schema": {`{"metadata":{}}`, false},
	} {
		if got := isDBTManifest([]byte(tc.in)); got != tc.want {
			t.Errorf("%s: isDBTManifest = %v, want %v", name, got, tc.want)
		}
	}
}

// A table carries what the dbt project says about it — the description
// a person wrote, the columns in the order they wrote them, the tests
// on each — at the address a schema listing would give the same table.
func TestSeedFromDBTCarriesWhatTheProjectSays(t *testing.T) {
	concepts := dbtBundle(t, dbtFixture(t), "tables")

	var ids []string
	for id := range concepts {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	want := []string{
		"metrics/average_order_value", "metrics/order_count", "metrics/revenue",
		"tables/marts/orders", "tables/shop_db/orders_v2",
		"tables/staging/country_codes", "tables/staging/stg_orders",
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("concepts = %v, want %v (the ephemeral model has no table, and tests are not tables)", ids, want)
	}

	orders := concepts["tables/marts/orders"]
	if orders.Type != domain.TypeTables || orders.Lifecycle() != "draft" {
		t.Errorf("orders is type %q status %q, want a BigQuery Table draft", orders.Type, orders.Lifecycle())
	}
	if orders.Resource != "bigquery://acme-analytics.marts.orders" {
		t.Errorf("resource = %q", orders.Resource)
	}
	if orders.Description != "One row per order, after returns are netted out." {
		t.Errorf("description = %q, want the first paragraph of dbt's", orders.Description)
	}
	if !strings.Contains(orders.Body, "fully returned still has a row") {
		t.Errorf("the rest of dbt's description is not in the body:\n%s", orders.Body)
	}
	if strings.Count(orders.Body, "after returns are netted out") != 0 {
		t.Errorf("the body repeats the description:\n%s", orders.Body)
	}
	for _, line := range []string{
		"| `order_id` | string | Primary key. | `not_null`, `unique` |",
		"| `customer_id` |  | Null for a guest checkout. | `relationships: ref('customers').customer_id` |",
		"| `status` | string | Where the order is \\| its latest state. | `accepted_values: placed, shipped, completed, returned` |",
		// Tested and never documented: the test is still something
		// somebody said about the column.
		"| `ordered_at` |  |  | `not_null` |",
	} {
		if !strings.Contains(orders.Body, line) {
			t.Errorf("orders lacks the row\n%s\nin\n%s", line, orders.Body)
		}
	}
	if i, j := strings.Index(orders.Body, "| `order_id`"), strings.Index(orders.Body, "| `amount`"); i < 0 || j < i {
		t.Errorf("columns are not in the order dbt wrote them:\n%s", orders.Body)
	}
	if !strings.Contains(orders.Body, "Tests on the whole table: `dbt_utils.expression_is_true`") {
		t.Errorf("a test on the whole model is missing:\n%s", orders.Body)
	}

	// The source's description is about the system it reads, not the
	// table: it is quoted, and the table's own description stays empty.
	src := concepts["tables/shop_db/orders_v2"]
	if src.Description != "" || !strings.Contains(src.Body, "replicated nightly") {
		t.Errorf("source: description %q, body\n%s", src.Description, src.Body)
	}
	if src.Resource != "bigquery://acme-raw.shop_db.orders_v2" {
		t.Errorf("a source is addressed by its identifier in its own project; resource = %q", src.Resource)
	}
}

// Lineage and a metric's inputs are links, so once imported they are
// edges of the bundle graph: the table a metric reads names the metric in
// linked_from, which is where an agent fetching the table meets it.
func TestSeedFromDBTLinksWhatIsBuiltFromWhat(t *testing.T) {
	concepts := dbtBundle(t, dbtFixture(t), "tables")
	for _, tc := range []struct{ from, to string }{
		{"tables/marts/orders", "tables/staging/stg_orders"},
		{"tables/staging/stg_orders", "tables/shop_db/orders_v2"},
		{"metrics/revenue", "tables/marts/orders"},
		{"metrics/average_order_value", "metrics/revenue"},
		{"metrics/average_order_value", "metrics/order_count"},
	} {
		k := concepts[tc.from]
		if !slices.ContainsFunc(k.Links, func(l domain.Link) bool { return l.Target == tc.to }) {
			t.Errorf("%s does not link to %s; links %v", tc.from, tc.to, k.Links)
		}
	}
	rev := concepts["metrics/revenue"]
	if rev.Type != domain.TypeMetrics || rev.Title != "Revenue" || rev.Description != "Net order revenue." {
		t.Errorf("revenue: type %q title %q description %q", rev.Type, rev.Title, rev.Description)
	}
	for _, want := range []string{"`SUM(amount)`", "{{ Dimension('order__status') }} != 'returned'"} {
		if !strings.Contains(rev.Body, want) {
			t.Errorf("revenue's body lacks %s:\n%s", want, rev.Body)
		}
	}
}

// A summary that leaves out part of a definition is worse than the
// definition: a metric whose type_params hold something the list does
// not show — a cumulative window — carries them verbatim.
func TestSeedFromDBTKeepsWhatTheListDoesNotSay(t *testing.T) {
	data := dbtFixture(t)
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["metrics"].(map[string]any)["metric.jaffle_shop.revenue_7d"] = map[string]any{
		"name": "revenue_7d", "unique_id": "metric.jaffle_shop.revenue_7d", "type": "cumulative",
		"type_params": map[string]any{
			"measure":                map[string]any{"name": "order_total"},
			"cumulative_type_params": map[string]any{"window": map[string]any{"count": 7, "granularity": "day"}},
		},
	}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	concepts := dbtBundle(t, data, "tables")
	if body := concepts["metrics/revenue_7d"].Body; !strings.Contains(body, `"granularity": "day"`) {
		t.Errorf("the window is not in the cumulative metric's body:\n%s", body)
	}
	if body := concepts["metrics/revenue"].Body; strings.Contains(body, "```json") {
		t.Errorf("a simple metric repeats its definition as JSON:\n%s", body)
	}
}

// Two projects can each have a dataset and table of one name. Only those
// are qualified by their project — the rest keep the address a schema
// listing gives them.
func TestSeedFromDBTQualifiesOnlyWhatCollides(t *testing.T) {
	m := &dbtManifest{Nodes: map[string]dbtNode{
		"model.a.orders":  {UniqueID: "model.a.orders", ResourceType: "model", Name: "orders", Database: "proj-a", Schema: "shop"},
		"model.b.orders":  {UniqueID: "model.b.orders", ResourceType: "model", Name: "orders", Database: "proj-b", Schema: "shop"},
		"model.a.payment": {UniqueID: "model.a.payment", ResourceType: "model", Name: "payment", Database: "proj-a", Schema: "shop"},
	}}
	p, err := projectDBT(m, "tables")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range p.relations {
		ids = append(ids, r.id)
	}
	want := []string{"tables/proj-a/shop/orders", "tables/proj-b/shop/orders", "tables/shop/payment"}
	if !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
	if len(p.qualified) != 2 {
		t.Errorf("qualified = %v, want both orders named", p.qualified)
	}
}

// --prefix moves the metrics with the tables: they sit beside each other
// wherever the tables go.
func TestSeedFromDBTPutsMetricsBesideTheTables(t *testing.T) {
	concepts := dbtBundle(t, dbtFixture(t), "warehouse/tables")
	for _, id := range []string{"warehouse/tables/marts/orders", "warehouse/metrics/revenue"} {
		if _, ok := concepts[id]; !ok {
			t.Errorf("no concept at %s", id)
		}
	}
	if !slices.ContainsFunc(concepts["warehouse/metrics/revenue"].Links,
		func(l domain.Link) bool { return l.Target == "warehouse/tables/marts/orders" }) {
		t.Errorf("revenue's link does not follow the prefix: %v", concepts["warehouse/metrics/revenue"].Links)
	}
}

func TestSeedFromDBTRefusesAProject(t *testing.T) {
	in := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(in, dbtFixture(t), 0o644); err != nil {
		t.Fatal(err)
	}
	err := cmdSeed(context.Background(), []string{in, "--project", "other"})
	if err == nil || !strings.Contains(err.Error(), "--project") {
		t.Errorf("seed took --project for a manifest that names its own: %v", err)
	}
}

func TestSeedFromDBTRefusesAnEmptyProject(t *testing.T) {
	_, err := projectDBT(&dbtManifest{}, "tables")
	if err == nil || !strings.Contains(err.Error(), "dbt parse") {
		t.Errorf("an empty manifest: %v", err)
	}
}

// What seed prints for a manifest is what import writes, through the
// same command a person pipes it into.
func TestSeedFromDBTPipesIntoImport(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(in, dbtFixture(t), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "seeded.tar.gz")
	out, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = out
	err = cmdSeed(context.Background(), []string{in})
	os.Stdout = orig
	out.Close()
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// import sends its writes side by side.
	var (
		mu      sync.Mutex
		written []string
	)
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/v1/bundle/{path...}", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		d, _, err := okf.Parse(body)
		if err != nil {
			t.Errorf("import sent a document the parser refused: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		k := d.Knowledge
		k.ID = strings.TrimSuffix(r.PathValue("path"), ".md")
		mu.Lock()
		written = append(written, k.ID)
		mu.Unlock()
		if k.Lifecycle() != "draft" {
			t.Errorf("imported %s as %q, want a draft", k.ID, k.Lifecycle())
		}
		_ = json.NewEncoder(w).Encode(k)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if err := cmdImport(context.Background(), []string{archive, "--url", srv.URL}); err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(written) != 7 {
		t.Errorf("wrote %v, want four tables and three metrics", written)
	}
}

// manifestWith is a minimal v12 manifest holding the given nodes,
// sources, metrics and semantic models, as JSON objects keyed by
// unique_id.
func manifestWith(t *testing.T, parts map[string]map[string]any) []byte {
	t.Helper()
	m := map[string]any{
		"metadata": map[string]any{"dbt_schema_version": "https://schemas.getdbt.com/dbt/manifest/v12.json", "adapter_type": "bigquery"},
	}
	for _, key := range []string{"nodes", "sources", "metrics", "semantic_models"} {
		m[key] = map[string]any{}
		if p, ok := parts[key]; ok {
			m[key] = p
		}
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// model is a table model in project p, dataset an.
func model(uid, name string, extra map[string]any) map[string]any {
	n := map[string]any{"unique_id": uid, "resource_type": "model", "name": name, "database": "p", "schema": "an",
		"config": map[string]any{"materialized": "table"}, "columns": map[string]any{}}
	maps.Copy(n, extra)
	return n
}

func dataTest(uid, attached string, column any, name string, kwargs map[string]any) map[string]any {
	return map[string]any{"unique_id": uid, "resource_type": "test", "attached_node": attached, "column_name": column,
		"test_metadata": map[string]any{"name": name, "kwargs": kwargs}}
}

// A filter or an alias on a metric's measure changes what the number
// is: revenue from food orders is not revenue. Neither may drop out of
// the summary, which stands in for the definition.
func TestSeedFromDBTKeepsAMeasuresFilter(t *testing.T) {
	data := manifestWith(t, map[string]map[string]any{
		"nodes": {"model.p.orders": model("model.p.orders", "orders", nil)},
		"semantic_models": {"semantic_model.p.orders": map[string]any{"name": "orders",
			"depends_on": map[string]any{"nodes": []string{"model.p.orders"}},
			"measures":   []any{map[string]any{"name": "rev", "agg": "sum", "expr": "amount"}}}},
		"metrics": {"metric.p.food_revenue": map[string]any{"name": "food_revenue", "unique_id": "metric.p.food_revenue", "type": "simple",
			"type_params": map[string]any{"measure": map[string]any{"name": "rev", "alias": "food",
				"filter": map[string]any{"where_filters": []any{map[string]any{"where_sql_template": "{{ Dimension('o__is_food') }} = true"}}}}}}},
	})
	body := dbtBundle(t, data, "tables")["metrics/food_revenue"].Body
	for _, want := range []string{"as `food`", "filtered by `{{ Dimension('o__is_food') }} = true`", "`SUM(amount)`"} {
		if !strings.Contains(body, want) {
			t.Errorf("food_revenue's body lacks %s:\n%s", want, body)
		}
	}
}

// What a manifest holds is somebody's text, and a backtick or a pipe in
// it must not reshape the table it lands in.
func TestSeedFromDBTKeepsTheTableShapeWhateverTheText(t *testing.T) {
	data := manifestWith(t, map[string]map[string]any{
		"nodes": {
			"model.p.orders": model("model.p.orders", "orders", nil),
			"test.p.u":       dataTest("test.p.u", "model.p.orders", "(country || '-' || id)", "unique", nil),
			"test.p.av": dataTest("test.p.av", "model.p.orders", "status", "accepted_values",
				map[string]any{"values": []any{"a`b", "c", nil, 1.5}}),
			"model.p.bare": model("model.p.bare", "bare", nil),
			"test.p.combo": dataTest("test.p.combo", "model.p.bare", nil, "unique_combination_of_columns", nil),
		},
	})
	concepts := dbtBundle(t, data, "tables")
	orders := concepts["tables/an/orders"].Body
	for line := range strings.SplitSeq(orders, "\n") {
		if !strings.HasPrefix(line, "| `") && !strings.HasPrefix(line, "| ``") {
			continue
		}
		// Five unescaped pipes are four cells.
		if n := strings.Count(line, "|") - strings.Count(line, `\|`); n != 5 {
			t.Errorf("a row has %d cell borders, want 5:\n%s", n, line)
		}
	}
	if !strings.Contains(orders, "``accepted_values: a`b, c, null, 1.5``") {
		t.Errorf("the accepted values are not one code span, or null reads otherwise:\n%s", orders)
	}
	bare := concepts["tables/an/bare"].Body
	if strings.Contains(bare, "| Column |") {
		t.Errorf("a table with no column to show draws an empty table:\n%s", bare)
	}
	if !strings.Contains(bare, "Tests on the whole table: `unique_combination_of_columns`") {
		t.Errorf("the table's own test is missing:\n%s", bare)
	}
}

// index and log name generated files in an OKF bundle, so a table or a
// metric called that has no address here. It is skipped by name, and
// the rest of the manifest still seeds.
func TestSeedFromDBTSkipsAReservedName(t *testing.T) {
	data := manifestWith(t, map[string]map[string]any{
		"nodes": {
			"model.p.log":    model("model.p.log", "log", nil),
			"model.p.orders": model("model.p.orders", "orders", map[string]any{"depends_on": map[string]any{"nodes": []string{"model.p.log"}}}),
		},
		"metrics": {"metric.p.index": map[string]any{"name": "index", "unique_id": "metric.p.index", "type": "simple"}},
	})
	m, err := readDBTManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	p, err := projectDBT(m, "tables")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.relations) != 1 || p.relations[0].id != "tables/an/orders" || len(p.metrics) != 0 {
		t.Errorf("relations %v, metrics %d: want orders alone", p.relations, len(p.metrics))
	}
	if len(p.skipped) != 2 {
		t.Errorf("skipped = %v, want the table and the metric named", p.skipped)
	}
	if body := dbtBundle(t, data, "tables")["tables/an/orders"].Body; strings.Contains(body, "Built from") {
		t.Errorf("orders links a table that was not written:\n%s", body)
	}
}

// A source over a table this project builds is that table: one concept,
// which says it is also read as the source, and lineage through the
// source reaches it.
func TestSeedFromDBTFoldsASourceOverABuiltTable(t *testing.T) {
	data := manifestWith(t, map[string]map[string]any{
		"nodes": {
			"model.p.orders": model("model.p.orders", "orders", nil),
			"model.p.report": model("model.p.report", "report", map[string]any{"depends_on": map[string]any{"nodes": []string{"source.p.mart.orders"}}}),
		},
		"sources": {"source.p.mart.orders": map[string]any{"unique_id": "source.p.mart.orders", "resource_type": "source",
			"name": "orders", "source_name": "mart", "database": "p", "schema": "an", "columns": map[string]any{}}},
	})
	concepts := dbtBundle(t, data, "tables")
	if len(concepts) != 2 {
		t.Fatalf("concepts = %d, want the model and the report", len(concepts))
	}
	if body := concepts["tables/an/orders"].Body; !strings.Contains(body, "Also declared as the source `mart.orders`") {
		t.Errorf("orders does not say it is also a source:\n%s", body)
	}
	if !slices.ContainsFunc(concepts["tables/an/report"].Links, func(l domain.Link) bool { return l.Target == "tables/an/orders" }) {
		t.Errorf("lineage through the source does not reach the table: %v", concepts["tables/an/report"].Links)
	}
}

// An ephemeral model is inlined into its child, so the child is built
// from what the ephemeral one reads.
func TestSeedFromDBTSeesThroughAnEphemeralModel(t *testing.T) {
	data := manifestWith(t, map[string]map[string]any{
		"nodes": {
			"model.p.raw": model("model.p.raw", "raw", nil),
			"model.p.eph": model("model.p.eph", "eph", map[string]any{
				"config":     map[string]any{"materialized": "ephemeral"},
				"depends_on": map[string]any{"nodes": []string{"model.p.raw"}}}),
			"model.p.out": model("model.p.out", "out", map[string]any{"depends_on": map[string]any{"nodes": []string{"model.p.eph"}}}),
		},
	})
	out := dbtBundle(t, data, "tables")["tables/an/out"]
	if !slices.ContainsFunc(out.Links, func(l domain.Link) bool { return l.Target == "tables/an/raw" }) {
		t.Errorf("out is not built from raw through the ephemeral model: %v\n%s", out.Links, out.Body)
	}
}

// A manifest older than v10 spells tests and metrics in ways this does
// not read; it is refused rather than seeded with them silently missing.
func TestSeedFromDBTRefusesAnOldManifest(t *testing.T) {
	data := []byte(`{"metadata":{"dbt_schema_version":"https://schemas.getdbt.com/dbt/manifest/v9.json"},"nodes":{"model.p.a":{"unique_id":"model.p.a","resource_type":"model","name":"a","schema":"s"}}}`)
	m, err := readDBTManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := projectDBT(m, "tables"); err == nil || !strings.Contains(err.Error(), "v9") {
		t.Errorf("a v9 manifest: %v", err)
	}
}

func TestDBTSummaryReadsCRLF(t *testing.T) {
	summary, rest := dbtSummary("First paragraph.\r\n\r\nSecond one.")
	if summary != "First paragraph." || rest != "Second one." {
		t.Errorf("summary %q, rest %q", summary, rest)
	}
}

func TestSeedFromDBTShowsAPercentilesParameters(t *testing.T) {
	data := manifestWith(t, map[string]map[string]any{
		"nodes": {"model.p.orders": model("model.p.orders", "orders", nil)},
		"semantic_models": {"semantic_model.p.orders": map[string]any{"name": "orders",
			"depends_on": map[string]any{"nodes": []string{"model.p.orders"}},
			"measures": []any{map[string]any{"name": "p90", "agg": "percentile", "expr": "amount",
				"agg_params": map[string]any{"percentile": 0.9, "use_discrete_percentile": false}}}}},
		"metrics": {"metric.p.p90": map[string]any{"name": "p90_amount", "unique_id": "metric.p.p90", "type": "simple",
			"type_params": map[string]any{"measure": map[string]any{"name": "p90"}}}},
	})
	if body := dbtBundle(t, data, "tables")["metrics/p90_amount"].Body; !strings.Contains(body, "with `{\"percentile\":0.9}`") {
		t.Errorf("the percentile is not shown:\n%s", body)
	}
}

func TestIsDBTManifestAfterAByteOrderMark(t *testing.T) {
	in := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(in, append([]byte("\xef\xbb\xbf"), dbtFixture(t)...), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	devnull, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	os.Stdout = devnull
	err := cmdSeed(context.Background(), []string{in})
	os.Stdout = orig
	if err != nil {
		t.Errorf("a manifest saved with a byte-order mark: %v", err)
	}
}

// Whatever a manifest holds, seed either refuses it or prints a bundle
// import reads as written: every document parses with no note, sits at
// an address ochakai can hold, and is a draft.
func FuzzSeedFromDBT(f *testing.F) {
	f.Add(string(dbtFixtureBytes()))
	f.Add(`{"metadata":{"dbt_schema_version":"https://schemas.getdbt.com/dbt/manifest/v12.json"},"nodes":{"model.p.a":{"unique_id":"model.p.a","resource_type":"model","name":"a|b` + "`" + `c","schema":"s","columns":{"x|y":{"description":"` + "``" + `"}}}}}`)
	f.Fuzz(func(t *testing.T, raw string) {
		if !isDBTManifest([]byte(raw)) {
			return
		}
		m, err := readDBTManifest([]byte(raw))
		if err != nil {
			return
		}
		p, err := projectDBT(m, "tables")
		if err != nil {
			return
		}
		buf := &bytes.Buffer{}
		if err := writeDBTBundle(buf, p); err != nil {
			return
		}
		for name, doc := range bundleOf(t, buf.Bytes()) {
			id := strings.TrimSuffix(name, ".md")
			if !domain.ValidID(id) {
				t.Errorf("%s is not an address ochakai can hold", id)
			}
			d, notes, err := okf.Parse([]byte(doc))
			if err != nil {
				t.Fatalf("%s does not parse: %v\n%s", name, err, doc)
			}
			if len(notes) > 0 {
				t.Errorf("%s reads with notes %v\n%s", name, notes, doc)
			}
			if d.Lifecycle() != "draft" {
				t.Errorf("%s is %q, not a draft", name, d.Lifecycle())
			}
		}
	})
}

// dbtFixtureBytes is the fixture for a seed corpus, read without a T.
func dbtFixtureBytes() []byte {
	data, _ := os.ReadFile(filepath.Join("testdata", "dbt-manifest.json"))
	return data
}
