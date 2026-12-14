package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
)

// A team that runs dbt has already written most of what a projected
// schema leaves empty: what each model is for, what each column means,
// which columns may never be null and which values a status may take, and
// how its metrics are defined. INFORMATION_SCHEMA carries none of that,
// so seeding from it hands that team a review queue of blank descriptions
// to retype from their own YAML.
//
// dbt writes all of it to target/manifest.json on every `dbt parse`,
// `dbt compile` or `dbt build`. seed reads that file the way it reads a
// schema listing — a file the operator's own tool produced, with nothing
// connected and no credential read — and projects it into the same kind
// of drafts. What is stored, served and exported stays OKF: the manifest
// is material for drafts, not a second format beside OKF (docs/surface.md
// P3, ROADMAP *Next*).
//
// The descriptions dbt holds were written by a person, which is the
// difference from a schema projection and the reason they are carried:
// the empty description in seedDocument is empty because nobody wrote
// one, and here somebody did. Every concept is still a draft. A sentence
// in a YAML file is somebody's claim; whether it is true is what the
// review queue is for.

// dbtManifest is the part of dbt's manifest.json the projection reads.
// Everything else — macros, docs, exposures, selectors, the parent and
// child maps — is ignored, which also keeps a manifest of a few hundred
// megabytes from being held twice.
type dbtManifest struct {
	Metadata struct {
		SchemaVersion string `json:"dbt_schema_version"`
		AdapterType   string `json:"adapter_type"`
		ProjectName   string `json:"project_name"`
	} `json:"metadata"`
	Nodes          map[string]dbtNode          `json:"nodes"`
	Sources        map[string]dbtNode          `json:"sources"`
	Metrics        map[string]dbtMetric        `json:"metrics"`
	SemanticModels map[string]dbtSemanticModel `json:"semantic_models"`
}

// dbtNode is a model, seed, snapshot, source or test.
type dbtNode struct {
	UniqueID     string `json:"unique_id"`
	ResourceType string `json:"resource_type"`
	PackageName  string `json:"package_name"`
	Name         string `json:"name"`
	Alias        string `json:"alias"`
	Identifier   string `json:"identifier"` // a source's table name in the warehouse
	SourceName   string `json:"source_name"`
	// SourceDescription is what a source's YAML says about the whole
	// system it reads, which many source tables have and nothing else.
	SourceDescription string     `json:"source_description"`
	Database          string     `json:"database"`
	Schema            string     `json:"schema"`
	Description       string     `json:"description"`
	OriginalFilePath  string     `json:"original_file_path"`
	Columns           dbtColumns `json:"columns"`
	Config            struct {
		Materialized string `json:"materialized"`
		Enabled      *bool  `json:"enabled"`
	} `json:"config"`
	DependsOn struct {
		Nodes []string `json:"nodes"`
	} `json:"depends_on"`
	// A test's subject: the node it is attached to, and the column when
	// it tests one.
	AttachedNode string `json:"attached_node"`
	ColumnName   string `json:"column_name"`
	TestMetadata *struct {
		Name      string         `json:"name"`
		Namespace string         `json:"namespace"`
		Kwargs    map[string]any `json:"kwargs"`
	} `json:"test_metadata"`
}

type dbtColumn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	DataType    string `json:"data_type"`
}

// dbtColumns keeps the columns in the order dbt wrote them, which is the
// order of the YAML somebody arranged. A Go map would shuffle them on
// every run, and a projection that reorders a table's rows each time it
// is regenerated is a diff nobody can review.
type dbtColumns []dbtColumn

func (c *dbtColumns) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return nil
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("columns: want an object, got %v", tok)
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var col dbtColumn
		if err := dec.Decode(&col); err != nil {
			return err
		}
		if col.Name == "" {
			col.Name, _ = key.(string)
		}
		*c = append(*c, col)
	}
	return nil
}

type dbtMetric struct {
	UniqueID    string          `json:"unique_id"`
	Name        string          `json:"name"`
	Label       string          `json:"label"`
	Description string          `json:"description"`
	Type        string          `json:"type"`
	TypeParams  json.RawMessage `json:"type_params"`
	Filter      json.RawMessage `json:"filter"`
}

type dbtSemanticModel struct {
	Name         string `json:"name"`
	NodeRelation struct {
		Alias      string `json:"alias"`
		SchemaName string `json:"schema_name"`
		Database   string `json:"database"`
	} `json:"node_relation"`
	DependsOn struct {
		Nodes []string `json:"nodes"`
	} `json:"depends_on"`
	Measures []struct {
		Name string `json:"name"`
		Agg  string `json:"agg"`
		Expr string `json:"expr"`
	} `json:"measures"`
}

// isDBTManifest tells dbt's manifest from a schema listing by what only
// the manifest has: an object whose metadata names a dbt manifest
// schema. A listing is an array, or one row object per line, and no row
// of INFORMATION_SCHEMA.COLUMNS has a metadata key — so the input says
// which it is, and no flag has to.
func isDBTManifest(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var probe struct {
		Metadata struct {
			SchemaVersion string `json:"dbt_schema_version"`
		} `json:"metadata"`
	}
	// One object per line is the other shape that starts with a brace;
	// decoding only the first value reads the manifest whole and a
	// listing's first row, which has no metadata.
	if err := json.NewDecoder(bytes.NewReader(trimmed)).Decode(&probe); err != nil {
		return false
	}
	return strings.Contains(probe.Metadata.SchemaVersion, "/manifest/")
}

// seedFromDBT is seed for a dbt manifest: the same bundle on stdout, and
// the same one-line summary on stderr.
func seedFromDBT(data []byte, project, prefix string) error {
	if project != "" {
		return fmt.Errorf("--project is for a schema listing: a dbt manifest names each table's project itself")
	}
	m, err := readDBTManifest(data)
	if err != nil {
		return err
	}
	p, err := projectDBT(m, prefix)
	if err != nil {
		return err
	}
	for _, s := range p.skipped {
		fmt.Fprintln(os.Stderr, "skipped", s)
	}
	for _, s := range p.qualified {
		fmt.Fprintln(os.Stderr, "note:", s, "shares its dataset and name with a table in another project, so its address names its project")
	}
	if err := writeDBTBundle(os.Stdout, p); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "seeded %d tables and %d metrics from dbt as drafts; pipe into `ochakai import -` to write them\n",
		len(p.relations), len(p.metrics))
	return nil
}

func readDBTManifest(data []byte) (*dbtManifest, error) {
	var m dbtManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("reading dbt's manifest.json: %w", err)
	}
	return &m, nil
}

// dbtRelation is one table the manifest names: a model, seed or snapshot
// that dbt builds, or a source it reads.
type dbtRelation struct {
	node     dbtNode
	database string
	schema   string
	name     string // the table's name in the warehouse
	id       string
	// tests are the data tests attached to each column, by column name;
	// the empty name holds the ones on the relation as a whole.
	tests map[string][]string
}

// dbtProjection is everything a manifest projects into, keyed so the two
// halves can link to each other.
type dbtProjection struct {
	adapter   string
	relations []*dbtRelation
	byNode    map[string]*dbtRelation // unique_id → relation
	metrics   []dbtMetric
	metricIDs map[string]string // metric name → concept id
	measures  map[string]dbtMeasure
	skipped   []string
	// qualified are the relations whose address names their project,
	// because another relation has the same dataset and table name.
	qualified []string
}

type dbtMeasure struct {
	agg, expr string
	relation  *dbtRelation
}

// projectDBT lays the manifest out as concepts. Tables are addressed the
// way a schema listing addresses them — prefix, dataset, table — so the
// same table seeded from INFORMATION_SCHEMA and from dbt lands at one
// address, and the second seed is a revision of the first rather than a
// duplicate beside it.
//
// Metrics go in a metrics directory beside the tables' one — tables →
// metrics, warehouse/tables → warehouse/metrics — because a metric is not
// a table and is read beside them, not inside them.
func projectDBT(m *dbtManifest, prefix string) (*dbtProjection, error) {
	p := &dbtProjection{
		adapter:   m.Metadata.AdapterType,
		byNode:    map[string]*dbtRelation{},
		metricIDs: map[string]string{},
		measures:  map[string]dbtMeasure{},
	}
	add := func(n dbtNode, name string) {
		r := &dbtRelation{node: n, database: n.Database, schema: n.Schema, name: name, tests: map[string][]string{}}
		p.relations = append(p.relations, r)
		p.byNode[n.UniqueID] = r
	}
	for _, n := range m.Nodes {
		switch n.ResourceType {
		case "model", "seed", "snapshot":
		default:
			continue
		}
		if n.Config.Enabled != nil && !*n.Config.Enabled {
			continue
		}
		// An ephemeral model is a CTE inlined into the models that use
		// it: there is no table to address, and nothing to query.
		if n.Config.Materialized == "ephemeral" {
			p.skipped = append(p.skipped, n.UniqueID+" (ephemeral: no table in the warehouse)")
			continue
		}
		add(n, firstOf(n.Alias, n.Name))
	}
	for _, n := range m.Sources {
		add(n, firstOf(n.Identifier, n.Name))
	}
	if len(p.relations) == 0 {
		return nil, fmt.Errorf("the manifest names no model, seed, snapshot or source: has `dbt parse` run in this project?")
	}
	// The manifest is maps: put the relations in one order before
	// anything below reads them in order, so the same manifest gives the
	// same notes and the same error every time.
	sort.Slice(p.relations, func(i, j int) bool { return p.relations[i].node.UniqueID < p.relations[j].node.UniqueID })

	// Two relations in different projects can share a dataset and a
	// table name; only those are qualified by their project, so the
	// common shape — sources in a raw project, models in an analytics
	// one — keeps the addresses a schema listing would give.
	idOf := func(r *dbtRelation, qualified bool) string {
		t := seedTable{schema: r.schema, name: r.name}
		if qualified {
			t.schema = path.Join(r.database, r.schema)
		}
		return seedID(t, prefix)
	}
	claims := map[string]int{}
	for _, r := range p.relations {
		claims[idOf(r, false)]++
	}
	byID := map[string]string{}
	for _, r := range p.relations {
		r.id = idOf(r, false)
		if claims[r.id] > 1 {
			p.qualified = append(p.qualified, r.node.UniqueID)
			r.id = idOf(r, true)
		}
		if other, ok := byID[r.id]; ok {
			return nil, fmt.Errorf("%s and %s are both the table %s: two relations cannot share one concept", other, r.node.UniqueID, r.id)
		}
		byID[r.id] = r.node.UniqueID
	}
	sort.Slice(p.relations, func(i, j int) bool { return p.relations[i].id < p.relations[j].id })

	for _, n := range m.Nodes {
		if n.ResourceType != "test" || n.TestMetadata == nil {
			continue
		}
		r, ok := p.byNode[n.AttachedNode]
		if !ok {
			continue
		}
		r.tests[n.ColumnName] = append(r.tests[n.ColumnName], dbtTestText(n))
	}
	for _, r := range p.relations {
		for _, tests := range r.tests {
			sort.Strings(tests)
		}
	}

	for _, sm := range m.SemanticModels {
		var r *dbtRelation
		for _, dep := range sm.DependsOn.Nodes {
			if r = p.byNode[dep]; r != nil {
				break
			}
		}
		for _, ms := range sm.Measures {
			p.measures[ms.Name] = dbtMeasure{agg: ms.Agg, expr: firstOf(ms.Expr, ms.Name), relation: r}
		}
	}
	metricsDir := path.Join(path.Dir(strings.Trim(prefix, "/")), "metrics")
	for _, mt := range m.Metrics {
		if mt.Name == "" {
			continue
		}
		id := path.Join(metricsDir, domain.Normalize(mt.Name))
		if other, ok := byID[id]; ok {
			return nil, fmt.Errorf("%s and %s would both be written at %s", other, mt.UniqueID, id)
		}
		byID[id] = mt.UniqueID
		p.metricIDs[mt.Name] = id
		p.metrics = append(p.metrics, mt)
	}
	sort.Slice(p.metrics, func(i, j int) bool { return p.metrics[i].Name < p.metrics[j].Name })
	return p, nil
}

// firstOf is the first of its arguments that is not empty.
func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// dbtTestText is a data test as a reader of the column needs it: its
// name, and for the two generic tests whose arguments are the point — the
// values a column may hold, the key it must find — those arguments.
func dbtTestText(n dbtNode) string {
	tm := n.TestMetadata
	name := tm.Name
	if tm.Namespace != "" {
		name = tm.Namespace + "." + name
	}
	switch tm.Name {
	case "accepted_values":
		if vals, ok := tm.Kwargs["values"].([]any); ok {
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = fmt.Sprint(v)
			}
			return name + ": " + strings.Join(parts, ", ")
		}
	case "relationships":
		to, _ := tm.Kwargs["to"].(string)
		field, _ := tm.Kwargs["field"].(string)
		if to != "" && field != "" {
			return name + ": " + to + "." + field
		}
	}
	return name
}

// writeDBTBundle prints the projection as an OKF bundle.
func writeDBTBundle(w io.Writer, p *dbtProjection) error {
	tw := okf.NewTarGzWriter(w, time.Time{})
	for _, r := range p.relations {
		doc, err := okf.Canonical(dbtTableConcept(p, r))
		if err != nil {
			return fmt.Errorf("%s: %w", r.node.UniqueID, err)
		}
		if err := tw.Add(domain.ConceptPath(r.id), doc); err != nil {
			return err
		}
	}
	for _, mt := range p.metrics {
		doc, err := okf.Canonical(dbtMetricConcept(p, mt))
		if err != nil {
			return fmt.Errorf("%s: %w", mt.UniqueID, err)
		}
		if err := tw.Add(domain.ConceptPath(p.metricIDs[mt.Name]), doc); err != nil {
			return err
		}
	}
	return tw.Close()
}

// dbtSummary splits what dbt holds into the description a concept's
// frontmatter carries — the first paragraph, on one line — and the rest,
// which goes in the body, so nothing is cut that a reader cannot find.
func dbtSummary(desc string) (summary, rest string) {
	first, rest, _ := strings.Cut(strings.TrimSpace(desc), "\n\n")
	return strings.Join(strings.Fields(first), " "), strings.TrimSpace(rest)
}

// conceptLink is a bundle-absolute markdown link to a concept the same
// projection writes, so lineage and a metric's inputs become edges of
// the bundle graph (linked_from) when the bundle is imported.
func conceptLink(text, id string) string {
	return "[" + strings.ReplaceAll(text, "]", "\\]") + "](/" + domain.EncodeTarget(domain.ConceptPath(id)) + ")"
}

func dbtTableConcept(p *dbtProjection, r *dbtRelation) *domain.Knowledge {
	n := r.node
	summary, rest := dbtSummary(n.Description)
	k := &domain.Knowledge{
		Type:        domain.TypeTables,
		ID:          r.id,
		Title:       r.schema + "." + r.name,
		Description: summary,
		Status:      domain.StatusDraft,
	}
	if p.adapter == "bigquery" && r.database != "" {
		k.Resource = "bigquery://" + r.database + "." + r.schema + "." + r.name
	}
	b := &strings.Builder{}
	switch n.ResourceType {
	case "source":
		fmt.Fprintf(b, "Projected from dbt's manifest: source `%s.%s`", n.SourceName, n.Name)
	default:
		fmt.Fprintf(b, "Projected from dbt's manifest: %s `%s`", n.ResourceType, n.Name)
		if n.Config.Materialized != "" && n.ResourceType == "model" {
			fmt.Fprintf(b, ", materialized as %s", n.Config.Materialized)
		}
	}
	if n.PackageName != "" {
		fmt.Fprintf(b, ", in package `%s`", n.PackageName)
	}
	if n.OriginalFilePath != "" {
		fmt.Fprintf(b, " (`%s`)", n.OriginalFilePath)
	}
	b.WriteString(".\nThe descriptions and tests here are what the dbt project says, and\n" +
		"**nobody has confirmed them in ochakai yet**. dbt lists only the columns\n" +
		"its YAML documents, so the table may have more.\n")
	if rest != "" {
		fmt.Fprintf(b, "\n%s\n", rest)
	}
	// The source's own description is about the system, not this table,
	// so it is quoted as that rather than made the table's description.
	if src := strings.TrimSpace(n.SourceDescription); src != "" {
		fmt.Fprintf(b, "\nThe source `%s`, as its YAML describes it: %s\n", n.SourceName, strings.Join(strings.Fields(src), " "))
	}

	var parents []string
	for _, dep := range n.DependsOn.Nodes {
		if pr, ok := p.byNode[dep]; ok {
			parents = append(parents, conceptLink(pr.schema+"."+pr.name, pr.id))
		}
	}
	if len(parents) > 0 {
		fmt.Fprintf(b, "\nBuilt from %s.\n", strings.Join(parents, ", "))
	}
	if tests := r.tests[""]; len(tests) > 0 {
		fmt.Fprintf(b, "\nTests on the whole table: %s.\n", "`"+strings.Join(tests, "`, `")+"`")
	}

	if len(n.Columns) > 0 || len(r.tests) > 0 {
		b.WriteString("\n| Column | Type | Description | Tests |\n|---|---|---|---|\n")
		seen := map[string]bool{}
		row := func(name, dataType, desc string) {
			seen[name] = true
			tests := ""
			if ts := r.tests[name]; len(ts) > 0 {
				tests = "`" + strings.Join(ts, "`, `") + "`"
			}
			fmt.Fprintf(b, "| `%s` | %s | %s | %s |\n", name, cell(dataType), cell(desc), cell(tests))
		}
		for _, c := range n.Columns {
			row(c.Name, c.DataType, c.Description)
		}
		// A column can be tested without being documented: the test is
		// still something somebody said about it.
		var untested []string
		for col := range r.tests {
			if col != "" && !seen[col] {
				untested = append(untested, col)
			}
		}
		sort.Strings(untested)
		for _, col := range untested {
			row(col, "", "")
		}
	}
	k.Body = b.String()
	return k
}

// cell is a value made safe for one cell of a markdown table.
func cell(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(s, "|", "\\|")
}

func dbtMetricConcept(p *dbtProjection, mt dbtMetric) *domain.Knowledge {
	summary, rest := dbtSummary(mt.Description)
	k := &domain.Knowledge{
		Type:        domain.TypeMetrics,
		ID:          p.metricIDs[mt.Name],
		Title:       firstOf(mt.Label, mt.Name),
		Description: summary,
		Status:      domain.StatusDraft,
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "Projected from dbt's semantic layer: metric `%s`", mt.Name)
	if mt.Type != "" {
		fmt.Fprintf(b, " (%s)", mt.Type)
	}
	b.WriteString(".\nThe definition is MetricFlow's, and so is the SQL it compiles to —\n" +
		"ochakai does not compile it. **Nobody has confirmed it in ochakai yet**;\n" +
		"a query a person has checked belongs in an Attested Computation that\n" +
		"links here.\n")
	if rest != "" {
		fmt.Fprintf(b, "\n%s\n", rest)
	}

	var tp struct {
		Measure     *dbtInput  `json:"measure"`
		Numerator   *dbtInput  `json:"numerator"`
		Denominator *dbtInput  `json:"denominator"`
		Expr        string     `json:"expr"`
		Metrics     []dbtInput `json:"metrics"`
	}
	_ = json.Unmarshal(mt.TypeParams, &tp) // an unknown shape still gets its raw definition below
	var lines []string
	if tp.Measure != nil {
		lines = append(lines, "Measure: "+p.measureText(tp.Measure.Name))
	}
	if tp.Numerator != nil {
		lines = append(lines, "Numerator: "+p.metricText(*tp.Numerator))
	}
	if tp.Denominator != nil {
		lines = append(lines, "Denominator: "+p.metricText(*tp.Denominator))
	}
	if tp.Expr != "" {
		lines = append(lines, "Expression: `"+tp.Expr+"`")
	}
	for _, in := range tp.Metrics {
		lines = append(lines, "Input: "+p.metricText(in))
	}
	if where := dbtWhere(mt.Filter); where != "" {
		lines = append(lines, "Filter: `"+where+"`")
	}
	if len(lines) > 0 {
		b.WriteString("\n- " + strings.Join(lines, "\n- ") + "\n")
	}
	if def := dbtDefinition(mt); def != "" && !dbtListed(mt.TypeParams) {
		b.WriteString("\nThe definition as the manifest holds it:\n\n```json\n" + def + "\n```\n")
	}
	k.Body = b.String()
	return k
}

// dbtInput is a metric's reference to a measure or another metric.
type dbtInput struct {
	Name   string          `json:"name"`
	Alias  string          `json:"alias"`
	Filter json.RawMessage `json:"filter"`
}

func (p *dbtProjection) measureText(name string) string {
	ms, ok := p.measures[name]
	if !ok {
		return "`" + name + "`"
	}
	s := fmt.Sprintf("`%s` — `%s(%s)`", name, strings.ToUpper(ms.agg), ms.expr)
	if ms.relation != nil {
		s += " on " + conceptLink(ms.relation.schema+"."+ms.relation.name, ms.relation.id)
	}
	return s
}

func (p *dbtProjection) metricText(in dbtInput) string {
	s := "`" + in.Name + "`"
	if id, ok := p.metricIDs[in.Name]; ok {
		s = conceptLink(in.Name, id)
	} else if _, ok := p.measures[in.Name]; ok {
		s = p.measureText(in.Name)
	}
	if in.Alias != "" {
		s += " as `" + in.Alias + "`"
	}
	if where := dbtWhere(in.Filter); where != "" {
		s += ", filtered by `" + where + "`"
	}
	return s
}

// dbtWhere is a filter's where clauses, joined: MetricFlow keeps them as
// Jinja templates, which is how they are shown — the reader who needs the
// SQL asks MetricFlow for it.
func dbtWhere(raw json.RawMessage) string {
	var f struct {
		WhereFilters []struct {
			Template string `json:"where_sql_template"`
		} `json:"where_filters"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil {
		return ""
	}
	var parts []string
	for _, w := range f.WhereFilters {
		if t := strings.TrimSpace(w.Template); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " AND ")
}

// dbtListed reports whether the list above says everything type_params
// holds — a measure, a ratio's two halves, a derived metric's expression
// and inputs. A cumulative window, a conversion's entity, an input's
// offset are not listed, and a metric that has one gets its definition
// verbatim instead of a summary that quietly leaves it out.
func dbtListed(raw json.RawMessage) bool {
	var tp map[string]any
	if json.Unmarshal(raw, &tp) != nil {
		return false
	}
	listed := map[string]bool{"measure": true, "numerator": true, "denominator": true,
		"expr": true, "metrics": true, "input_measures": true}
	inputKeys := map[string]bool{"name": true, "alias": true, "filter": true}
	for key, v := range tp {
		if v = pruneEmpty(v); v == nil {
			continue
		}
		if !listed[key] {
			return false
		}
		inputs, ok := v.([]any)
		if !ok {
			inputs = []any{v}
		}
		for _, in := range inputs {
			if m, ok := in.(map[string]any); ok {
				for k := range m {
					if !inputKeys[k] {
						return false
					}
				}
			}
		}
	}
	return true
}

// dbtDefinition is the metric's type, type_params and filter as the
// manifest holds them, with the null and empty keys dbt writes for every
// parameter a metric of this type does not use taken out: they are most
// of the object and say nothing.
func dbtDefinition(mt dbtMetric) string {
	def := map[string]any{"type": mt.Type}
	for key, raw := range map[string]json.RawMessage{"type_params": mt.TypeParams, "filter": mt.Filter} {
		var v any
		if len(raw) > 0 && json.Unmarshal(raw, &v) == nil {
			if v = pruneEmpty(v); v != nil {
				def[key] = v
			}
		}
	}
	out, err := json.MarshalIndent(def, "", "  ")
	if err != nil {
		return ""
	}
	return string(out)
}

func pruneEmpty(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			if x = pruneEmpty(x); x == nil {
				delete(t, k)
			} else {
				t[k] = x
			}
		}
		if len(t) == 0 {
			return nil
		}
		return t
	case []any:
		var out []any
		for _, x := range t {
			if x = pruneEmpty(x); x != nil {
				out = append(out, x)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case string:
		if t == "" {
			return nil
		}
	case bool:
		if !t {
			return nil
		}
	}
	return v
}
