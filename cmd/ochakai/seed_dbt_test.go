package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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
