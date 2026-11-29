package store

import (
	"slices"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// A body's link to a .md path names whatever sits there (OKF SPEC §6.1,
// decision 0165). Since decision 0162 that can be a markdown file, and
// such a file is the linking concept's the way a linked image is: it is
// among the concept's files, wherever it lives. The link stays among the
// concept's links too, because the body cannot tell the two apart and a
// concept may be put there once the file is gone.
func TestIntegrationALinkedMarkdownFileIsAttributed(t *testing.T) {
	s, ctx, root := newObjectPathStore(t)
	actor := domain.Actor{Kind: "human", Name: "test"}
	id := root + "/metrics/revenue"
	k := &domain.Knowledge{
		Type: domain.TypeMetrics, ID: id, Title: "revenue", Status: domain.StatusDraft,
		Body:      "Read [the guide](/" + root + "/docs/README.md) and [a concept](../glossary/net.md).",
		CreatedBy: actor, UpdatedBy: actor,
	}
	k.Links = domain.DeriveLinks(k) // the service's half of a write
	if err := s.Create(ctx, k, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PutFile(ctx, root+"/docs/README.md", "text/markdown", []byte("# guide\n"), actor); err != nil {
		t.Fatal(err)
	}
	atts, err := s.ListAttachments(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if paths := filePaths(atts); !slices.Equal(paths, []string{root + "/docs/README.md"}) {
		t.Errorf("files = %v, want the markdown file the body links, and no concept", paths)
	}
	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Links, func(l domain.Link) bool { return l.Target == root+"/docs/README" }) {
		t.Errorf("links = %v, want the .md target still among them", got.Links)
	}
	// The file's going takes it off the concept's files; nothing else
	// has to be told.
	if err := s.DeleteFile(ctx, root+"/docs/README.md", actor); err != nil {
		t.Fatal(err)
	}
	if atts, err = s.ListAttachments(ctx, id); err != nil || len(atts) != 0 {
		t.Errorf("after the delete: files %v, err %v", filePaths(atts), err)
	}
}

// A move carries the markdown files in a concept's namespace, and every
// body that linked one — the moved concept's own and anybody else's —
// names where it went. A concept under the namespace does not move
// (design doc 0075 §5), so a link to it is not rewritten as if it had;
// the moved concept's relative links, files and concepts alike, come back
// absolute because its directory changed.
func TestIntegrationMoveRewritesLinksToTheFilesItCarries(t *testing.T) {
	s, ctx, root := newObjectPathStore(t)
	actor := domain.Actor{Kind: "human", Name: "test"}
	oldID, newID := root+"/a/revenue", root+"/b/income"
	for _, k := range []*domain.Knowledge{
		{Type: domain.TypeMetrics, ID: oldID, Title: "revenue", Status: domain.StatusDraft,
			Body: "[guide](revenue/README.md) ![c](revenue/chart.png) [sub](revenue/sub.md) [seed](../seeds/x.csv)"},
		{Type: domain.TypeMetrics, ID: oldID + "/sub", Title: "sub", Status: domain.StatusDraft, Body: "b"},
		{Type: domain.TypeInsights, ID: root + "/other", Title: "other", Status: domain.StatusDraft,
			Body: "See [the guide](a/revenue/README.md#use) and [the chart](/" + root + "/a/revenue/chart.png)."},
	} {
		k.CreatedBy, k.UpdatedBy = actor, actor
		k.Links = domain.DeriveLinks(k)
		if err := s.Create(ctx, k, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{oldID + "/README.md", oldID + "/chart.png"} {
		if _, _, err := s.PutFile(ctx, p, "application/octet-stream", []byte("x"), actor); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Move(ctx, oldID, newID, actor, nil); err != nil {
		t.Fatal(err)
	}
	moved, err := s.Get(ctx, newID)
	if err != nil {
		t.Fatal(err)
	}
	want := "[guide](/" + newID + "/README.md) ![c](/" + newID + "/chart.png) [sub](/" + oldID + "/sub.md) [seed](/" + root + "/seeds/x.csv)"
	if moved.Body != want {
		t.Errorf("moved body =\n%q\nwant\n%q", moved.Body, want)
	}
	other, err := s.Get(ctx, root+"/other")
	if err != nil {
		t.Fatal(err)
	}
	want = "See [the guide](/" + newID + "/README.md#use) and [the chart](/" + newID + "/chart.png)."
	if other.Body != want {
		t.Errorf("referrer body =\n%q\nwant\n%q", other.Body, want)
	}
	atts, err := s.ListAttachments(ctx, root+"/other")
	if err != nil {
		t.Fatal(err)
	}
	if paths := filePaths(atts); !slices.Equal(paths, []string{newID + "/README.md", newID + "/chart.png"}) {
		t.Errorf("referrer's files = %v, want both at their new paths", paths)
	}
	// The concept under the old namespace stayed, and the column naming
	// it was not dragged along with the files.
	if _, err := s.Get(ctx, oldID+"/sub"); err != nil {
		t.Errorf("the concept under the namespace: %v", err)
	}
	var files []string
	if err := s.pool.QueryRow(ctx, `SELECT ARRAY(SELECT jsonb_array_elements_text(files)) FROM object WHERE id=$1`,
		newID).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(files, oldID+"/sub.md") || slices.Contains(files, newID+"/sub.md") {
		t.Errorf("moved concept's files column = %v", files)
	}
}

// A directory of nothing but a markdown file is still something a body
// points at: moving it repairs the link, and the concept that made it
// records the repair as its own update.
func TestIntegrationMovePrefixRewritesLinksToMarkdownFiles(t *testing.T) {
	s, ctx, root := newObjectPathStore(t)
	actor := domain.Actor{Kind: "human", Name: "test"}
	id := root + "/x"
	k := &domain.Knowledge{
		Type: domain.TypeInsights, ID: id, Title: "x", Status: domain.StatusDraft,
		Body:      "Per [the runbook][rb].\n\n[rb]: docs/run%20book.md",
		CreatedBy: actor, UpdatedBy: actor,
	}
	if err := s.Create(ctx, k, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PutFile(ctx, root+"/docs/run book.md", "text/markdown", []byte("steps\n"), actor); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MovePrefix(ctx, root+"/docs", root+"/manual", actor, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Per [the runbook][rb].\n\n[rb]: /" + root + "/manual/run%20book.md"; got.Body != want {
		t.Errorf("body =\n%q\nwant\n%q", got.Body, want)
	}
	if !strings.Contains(got.Doc, "/manual/run%20book.md") {
		t.Errorf("the stored document was not rewritten:\n%s", got.Doc)
	}
	atts, err := s.ListAttachments(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if paths := filePaths(atts); !slices.Equal(paths, []string{root + "/manual/run book.md"}) {
		t.Errorf("files = %v", paths)
	}
	revs, err := s.ListRevisions(ctx, id, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) == 0 || revs[0].Change != "update" {
		t.Errorf("the referrer's newest revision = %+v, want the repair as an update", revs)
	}
}

// Concepts stored before a body's .md targets were in the files column
// get them at start-up (migration 0061), without a new version.
func TestIntegrationFilesBackfillAddsMarkdownTargets(t *testing.T) {
	s, ctx, root := newObjectPathStore(t)
	actor := domain.Actor{Kind: "human", Name: "test"}
	id := root + "/y"
	k := &domain.Knowledge{
		Type: domain.TypeInsights, ID: id, Title: "y", Status: domain.StatusDraft,
		Body: "[notes](y/notes/NOTES.md)", CreatedBy: actor, UpdatedBy: actor,
	}
	if err := s.Create(ctx, k, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PutFile(ctx, id+"/notes/NOTES.md", "text/markdown", []byte("n\n"), actor); err != nil {
		t.Fatal(err)
	}
	// As an older release left it.
	if _, err := s.pool.Exec(ctx, `UPDATE object SET files='[]' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if atts, _ := s.ListAttachments(ctx, id); len(atts) != 0 {
		t.Fatalf("precondition: files = %v", filePaths(atts))
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO edge_backfill (id) VALUES ($1) ON CONFLICT DO NOTHING`, id); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillEdges(ctx); err != nil {
		t.Fatal(err)
	}
	atts, err := s.ListAttachments(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if paths := filePaths(atts); !slices.Equal(paths, []string{id + "/notes/NOTES.md"}) {
		t.Errorf("files after the backfill = %v", paths)
	}
	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.ContentHash != k.ContentHash {
		t.Errorf("the backfill moved the content hash")
	}
}

func filePaths(atts []domain.File) []string {
	out := make([]string, len(atts))
	for i, a := range atts {
		out[i] = a.Path
	}
	slices.Sort(out) // the store orders by the database's collation
	return out
}
