package store

import (
	"slices"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
)

// TestMoveRewritesPathFieldsIntegration pins that a move repairs the
// paths a frontmatter names (OKF SPEC §6.2) the way it repairs body
// links: a Metric citing the moved computation in sources, and the
// computation's own executor pointing at a file in its namespace, both
// follow — edited in place, so a comment beside the value survives.
func TestMoveRewritesPathFieldsIntegration(t *testing.T) {
	// The store takes the live-attachment lock and cleans its root up:
	// the executor's script is a file.
	s, ctx, run := newObjectPathStore(t)
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	comp, metric, dst := run+"/computations/revenue", run+"/metrics/revenue", run+"/finance/revenue"
	unrelated := run + "/metrics/revenue-note"

	put := func(id, doc string) {
		t.Helper()
		d, _, err := okf.Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		k := d.Knowledge
		k.ID, k.Doc, k.CreatedBy = id, doc, actor
		k.Status = k.Lifecycle()
		k.Links = domain.LinksFromBody(id, k.Body)
		if err := s.Create(ctx, &k, false); err != nil {
			t.Fatal(err)
		}
	}
	// The executor's script is a file in the computation's namespace: it
	// is what the move carries, and so what a path naming it follows.
	if _, _, err := s.PutFile(ctx, comp+"/run.py", "text/x-python", []byte("print(1)\n"), actor); err != nil {
		t.Fatal(err)
	}
	put(comp, "---\ntype: Attested Computation\nruntime: bigquery\n"+
		"executor: {resource: /"+comp+"/run.py}\n"+
		"attester:\n  resource: ./attesters/eq.py\n---\n\nSELECT 1\n")
	put(metric, "---\ntype: Metric\nsources:\n  - id: def\n"+
		"    resource: /"+comp+".md   # the sanctioned computation\n"+
		"  - resource: all queries in BigQuery project acme\n---\n\nNo link in the body.\n")
	// Spells "revenue" and carries sources, so the query reads it as a
	// candidate; nothing in it points at the move.
	put(unrelated, "---\ntype: Insight\nsources:\n  - resource: https://example.com/revenue\n---\n\nrevenue\n")

	// Scoped to what the move truly rewrites: the unrelated candidate
	// sits outside it and must not refuse the move.
	within := []string{run + "/computations", run + "/metrics/revenue", run + "/finance"}
	if _, err := s.Move(ctx, comp, dst, actor, within); err != nil {
		t.Fatal(err)
	}

	m, err := s.Get(ctx, metric)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Sources[0].Resource; got != "/"+dst+".md" {
		t.Errorf("sources[0].resource = %q, want /%s.md", got, dst)
	}
	if !strings.Contains(m.Doc, "resource: /"+dst+".md   # the sanctioned computation") {
		t.Errorf("the citation was not rewritten in place:\n%s", m.Doc)
	}
	if !strings.Contains(m.Doc, "resource: all queries in BigQuery project acme") {
		t.Errorf("a scope descriptor was rewritten:\n%s", m.Doc)
	}
	revs, err := s.ListRevisions(ctx, metric, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) == 0 || revs[0].Change != "update" {
		t.Errorf("the repair left no update revision: %+v", revs)
	}

	c, err := s.Get(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	if c.Executor == nil || c.Executor.Resource != "/"+dst+"/run.py" {
		t.Errorf("executor = %+v, want the namespace file at its new path", c.Executor)
	}
	if c.Attester == nil || c.Attester.Resource != "/"+run+"/computations/attesters/eq.py" {
		t.Errorf("attester = %+v, want the relative path made absolute against the old directory", c.Attester)
	}
	if !strings.Contains(c.Doc, "executor: {resource: /"+dst+"/run.py}") {
		t.Errorf("the flow mapping was not kept:\n%s", c.Doc)
	}

	u, err := s.Get(ctx, unrelated)
	if err != nil {
		t.Fatal(err)
	}
	if u.Sources[0].Resource != "https://example.com/revenue" {
		t.Errorf("an unrelated candidate was changed: %+v", u.Sources)
	}

	// A directory move carries the same repair.
	if _, err := s.MovePrefix(ctx, run+"/finance", run+"/money", actor, nil); err != nil {
		t.Fatal(err)
	}
	if m, err = s.Get(ctx, metric); err != nil {
		t.Fatal(err)
	}
	if got := m.Sources[0].Resource; got != "/"+run+"/money/revenue.md" {
		t.Errorf("after the directory move, sources[0].resource = %q", got)
	}
	if c, err = s.Get(ctx, run+"/money/revenue"); err != nil {
		t.Fatal(err)
	}
	if c.Executor == nil || c.Executor.Resource != "/"+run+"/money/revenue/run.py" {
		t.Errorf("after the directory move, executor = %+v", c.Executor)
	}
}

// TestMovePathFieldsFollowWhatMovedIntegration pins that a one-concept
// move rewrites a path field by what really moved, not by the namespace
// it moved from: a file under the concept's namespace goes with it and
// every value naming it follows, but a concept under the namespace has
// its own address and stays (design doc 0075 §5), so a value naming it
// is left naming it — the reading body links already have (decision
// 0165). Relative and percent-encoded values are read as the URI
// references they are.
func TestMovePathFieldsFollowWhatMovedIntegration(t *testing.T) {
	s, ctx, run := newObjectPathStore(t)
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	// The moved concept's last segment holds a space, so the values that
	// name it or its files are spelled percent-encoded.
	oldID, newID := run+"/a/net sales", run+"/b/income"
	child := oldID + "/child"
	enc := domain.EncodeTarget

	put := func(id, doc string) {
		t.Helper()
		d, _, err := okf.Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		k := d.Knowledge
		k.ID, k.Doc, k.CreatedBy = id, doc, actor
		k.Status = k.Lifecycle()
		k.Links = domain.DeriveLinks(&k)
		if err := s.Create(ctx, &k, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{oldID + "/q.sql", oldID + "/my check.py"} {
		if _, _, err := s.PutFile(ctx, f, "text/plain", []byte("x\n"), actor); err != nil {
			t.Fatal(err)
		}
	}
	// A concept of its own under the namespace; it names a moved file by
	// its bare name, which spells nothing of the moved concept.
	put(child, "---\ntype: Insight\ncomputation: q.sql\n---\n\nchild\n")
	put(oldID, "---\ntype: Attested Computation\nruntime: bigquery\n"+
		"computation: net%20sales/q.sql\n"+
		"resource: net%20sales/child.md\n"+
		"executor: {resource: ./net%20sales/my%20check.py}\n---\n\nSELECT 1\n")
	referrer := run + "/metrics/revenue"
	put(referrer, "---\ntype: Metric\n"+
		"resource: /"+enc(child)+".md\n"+
		"computation: /"+enc(oldID)+"/q.sql\n"+
		"sources:\n"+
		"  - resource: ../a/net%20sales/my%20check.py\n"+
		"  - resource: ../a/net%20sales.md\n"+
		"  - resource: ../a/net%20sales/child.md\n---\n\nNo link in the body.\n")

	if _, err := s.Move(ctx, oldID, newID, actor, nil); err != nil {
		t.Fatal(err)
	}

	r, err := s.Get(ctx, referrer)
	if err != nil {
		t.Fatal(err)
	}
	if r.Resource != "/"+enc(child)+".md" {
		t.Errorf("resource naming the concept under the namespace = %q, want it left alone", r.Resource)
	}
	if want := "/" + newID + "/q.sql"; r.Computation != want {
		t.Errorf("computation = %q, want %q", r.Computation, want)
	}
	want := []string{"/" + newID + "/my%20check.py", "/" + newID + ".md", "../a/net%20sales/child.md"}
	for i, w := range want {
		if i >= len(r.Sources) || r.Sources[i].Resource != w {
			t.Errorf("sources = %+v, want resources %v", r.Sources, want)
			break
		}
	}
	// The concept under the namespace is still linked from the referrer,
	// at the address it still has.
	if !slices.ContainsFunc(r.Links, func(l domain.Link) bool { return l.Target == child }) {
		t.Errorf("links = %v, want an edge to %s", r.Links, child)
	}

	// The concept that stayed under the namespace named the file by its
	// bare name; it follows the file, absolute.
	c, err := s.Get(ctx, child)
	if err != nil {
		t.Fatal(err)
	}
	if want := "/" + newID + "/q.sql"; c.Computation != want {
		t.Errorf("the child's computation = %q, want %q", c.Computation, want)
	}

	// The moved concept changed directory: its relative values naming
	// its files follow them, and the one naming the concept that stayed
	// comes back absolute, still naming it.
	m, err := s.Get(ctx, newID)
	if err != nil {
		t.Fatal(err)
	}
	if want := "/" + newID + "/q.sql"; m.Computation != want {
		t.Errorf("own computation = %q, want %q", m.Computation, want)
	}
	if want := "/" + enc(child) + ".md"; m.Resource != want {
		t.Errorf("own resource = %q, want %q", m.Resource, want)
	}
	if want := "/" + newID + "/my%20check.py"; m.Executor == nil || m.Executor.Resource != want {
		t.Errorf("own executor = %+v, want %q", m.Executor, want)
	}

	// A directory move carries everything under the prefix, so there a
	// value naming a concept under it follows too.
	if _, err := s.MovePrefix(ctx, run+"/a", run+"/z", actor, nil); err != nil {
		t.Fatal(err)
	}
	if r, err = s.Get(ctx, referrer); err != nil {
		t.Fatal(err)
	}
	if want := "/" + run + "/z/net%20sales/child.md"; r.Resource != want {
		t.Errorf("after the directory move, resource = %q, want %q", r.Resource, want)
	}
}
