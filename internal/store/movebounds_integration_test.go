package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// A move with a bound refuses whole when a referrer it would rewrite sits
// outside what the caller may write (docs/spec/identity.md, `move`; design
// doc 0129 §2), and moves nothing.
func TestMoveRefusesAReferrerOutsideTheBoundIntegration(t *testing.T) {
	ctx, s := movePrefixStore(t)
	run := testdb.Unique(t, "stit-movebound-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	src, dst := run+"/mine/metric", run+"/mine/renamed"
	watcher := run + "/theirs/watcher"
	mkPrefixConcept(t, ctx, s, actor, src, "本文。")
	mkPrefixConcept(t, ctx, s, actor, watcher, "外から [m](/"+src+".md) を指す。")

	if _, err := s.Move(ctx, src, dst, actor, []string{run + "/mine"}); !errors.Is(err, ErrOutsideScope) {
		t.Fatalf("a move whose referrer is outside the bound = %v, want ErrOutsideScope", err)
	}
	if _, err := s.Get(ctx, src); err != nil {
		t.Errorf("the refused move moved the concept: %v", err)
	}
	if w, err := s.Get(ctx, watcher); err != nil {
		t.Fatal(err)
	} else if !strings.Contains(w.Body, "/"+src+".md") {
		t.Errorf("the refused move rewrote the referrer outside the bound: %q", w.Body)
	}

	// The moved entry's own repair is not a referrer: its relative link
	// comes back absolute because its directory changed, and the right to
	// write it is the right to write the destination, which the service
	// checks before the store is asked. A bound naming the two places the
	// rewrite touches is enough.
	other := run + "/mine/a/rel"
	mkPrefixConcept(t, ctx, s, actor, other, "隣の [w](../../theirs/watcher.md) を指す。")
	moved, err := s.Move(ctx, other, run+"/mine/b/c/rel", actor, []string{run + "/mine/a"})
	if err != nil {
		t.Fatalf("a move whose only rewrite is the entry's own links: %v", err)
	}
	if want := "/" + watcher + ".md"; !strings.Contains(moved.Body, want) {
		t.Errorf("the moved entry's relative link was not made absolute: %q, want %s", moved.Body, want)
	}
}

// A directory move with a bound refuses a destination outside it — the
// rewrite would write the moved concepts there — and moves nothing.
func TestMovePrefixRefusesADestinationOutsideTheBoundIntegration(t *testing.T) {
	ctx, s := movePrefixStore(t)
	run := testdb.Unique(t, "stit-moveprefix-bound-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	old := run + "/old"
	mkPrefixConcept(t, ctx, s, actor, old+"/a", "本文。")

	if _, err := s.MovePrefix(ctx, old, run+"/elsewhere", actor, []string{old}); !errors.Is(err, ErrOutsideScope) {
		t.Fatalf("a destination outside the bound = %v, want ErrOutsideScope", err)
	}
	if _, err := s.Get(ctx, old+"/a"); err != nil {
		t.Errorf("the refused move moved something: %v", err)
	}
	if _, err := s.MovePrefix(ctx, old, run+"/elsewhere", actor, []string{old, run + "/elsewhere"}); err != nil {
		t.Errorf("the same move inside the bound: %v", err)
	}
}

// A directory move that changes how deep the concepts sit leaves every
// link resolving where it did (docs/spec/addressing.md): a moved concept's
// relative link out of the directory is resolved against where it was and
// comes back absolute, and a referrer outside the directory, which did
// not move, has only its link into the directory rewritten — its other
// relative links keep the form its author wrote.
func TestMovePrefixDeeperKeepsLinksResolvingIntegration(t *testing.T) {
	ctx, s := movePrefixStore(t)
	run := testdb.Unique(t, "stit-moveprefix-deeper-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	old, dst := run+"/old", run+"/deep/er/new"
	mkPrefixConcept(t, ctx, s, actor, run+"/shared", "共有。")
	mkPrefixConcept(t, ctx, s, actor, old+"/a", "外の [s](../shared.md) と隣の [b](./b.md)。")
	mkPrefixConcept(t, ctx, s, actor, old+"/b", "本文。")
	mkPrefixConcept(t, ctx, s, actor, run+"/outside", "中の [a](./old/a.md) と隣の [s](./shared.md)。")

	if _, err := s.MovePrefix(ctx, old, dst, actor, nil); err != nil {
		t.Fatal(err)
	}
	a, err := s.Get(ctx, dst+"/a")
	if err != nil {
		t.Fatal(err)
	}
	if want := "](/" + run + "/shared.md)"; !strings.Contains(a.Body, want) {
		t.Errorf("a moved concept's link out of the directory = %q, want it absolute (%s)", a.Body, want)
	}
	if want := "](/" + dst + "/b.md)"; !strings.Contains(a.Body, want) {
		t.Errorf("a moved concept's link to its moved sibling = %q, want %s", a.Body, want)
	}
	out, err := s.Get(ctx, run+"/outside")
	if err != nil {
		t.Fatal(err)
	}
	if want := "](/" + dst + "/a.md)"; !strings.Contains(out.Body, want) {
		t.Errorf("the outside referrer's link into the directory = %q, want %s", out.Body, want)
	}
	if want := "](./shared.md)"; !strings.Contains(out.Body, want) {
		t.Errorf("the outside referrer's own relative link was rewritten: %q, want %s kept", out.Body, want)
	}
	for _, k := range []*domain.Knowledge{a, out} {
		for _, l := range k.Links {
			if strings.HasPrefix(l.Target, old+"/") {
				t.Errorf("%s still links into the old directory: %+v", k.ID, l)
			}
		}
	}
}

// A model reference is rewritten in the stored document itself, not only
// in the column: the document is what an export writes and what the ETag
// hashes, so a move that changed attrs.model and left `model:` naming the
// old id would serve a document that disagrees with its own row — and
// rewriting it in place keeps the author's comment and key order, as the
// path fields do (docs/spec/addressing.md).
func TestMoveRewritesTheModelInPlaceIntegration(t *testing.T) {
	ctx, s := movePrefixStore(t)
	run := testdb.Unique(t, "stit-movemodel-")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}
	src, dst, user := run+"/models/sales", run+"/models/revenue", run+"/metrics/total"
	mkPrefixConcept(t, ctx, s, actor, src, "モデル。")
	doc := "---\ntype: Metric\n# the semantic model this metric is defined in\nmodel: " + src + "\ntitle: 合計\n---\n\n本文。\n"
	d, _, err := okf.Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	k := d.Knowledge
	k.ID, k.Doc, k.CreatedBy = user, doc, actor
	k.Status = k.Lifecycle()
	if err := s.Create(ctx, &k, false); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Move(ctx, src, dst, actor, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attrs["model"] != dst {
		t.Errorf("attrs.model = %v, want %s", got.Attrs["model"], dst)
	}
	want := "# the semantic model this metric is defined in\nmodel: " + dst + "\ntitle: 合計\n"
	if !strings.Contains(got.Doc, want) {
		t.Errorf("the model was not rewritten in place; the document is\n%s\nwant it to contain\n%s", got.Doc, want)
	}
}
