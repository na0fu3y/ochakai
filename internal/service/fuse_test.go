package service

import (
	"testing"
	"time"

	"github.com/na0fu3y/ochakai/internal/domain"
)

// The fused score is the reciprocal of the rank offset by rrfK: one list's
// first place is 1/(rrfK+1) and its second 1/(rrfK+2). verifiedBoost is
// stated in the same unit (one rank position), so the offset is what both
// numbers mean.
func TestRRFFuseScoresTheRankOffsetByK(t *testing.T) {
	out := rrfFuse("q", []domain.SearchHit{hit("first", domain.StatusDraft), hit("second", domain.StatusDraft)})
	if len(out) != 2 {
		t.Fatalf("want 2 hits, got %d", len(out))
	}
	for i, want := range []float64{1.0 / (rrfK + 1), 1.0 / (rrfK + 2)} {
		if out[i].Score != want {
			t.Errorf("rank %d scored %g, want %g", i, out[i].Score, want)
		}
	}
}

// What RRF and the store's score leave tied, confirmation decides — a
// concept somebody confirmed at any time before one nobody ever did, the
// more recent confirmation before the older — and the id closes the
// order, ascending, so the same question always gets the same page.
//
// Every hit here places first in a list of its own, carries no lexical
// score and no standing tier (a lapsed confirmation keeps VerifiedAt but
// earns no boost), so only the tie-breaks tell them apart. The ids run
// against the answer.
func TestRRFFuseTieBreaksOnConfirmationThenID(t *testing.T) {
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := old.Add(24 * time.Hour)
	at := func(id string, v *time.Time) domain.SearchHit {
		h := hit(id, domain.StatusStable)
		h.VerifiedAt = v
		return h
	}
	lists := [][]domain.SearchHit{
		{at("a-never", nil)},
		{at("b-never", nil)},
		{at("c-old", &old)},
		{at("d-recent", &recent)},
	}
	// Each order of the lists gives the same answer: the sort is total.
	for _, perm := range [][]int{{0, 1, 2, 3}, {3, 2, 1, 0}, {1, 3, 0, 2}} {
		in := make([][]domain.SearchHit, len(perm))
		for i, p := range perm {
			in[i] = lists[p]
		}
		out := rrfFuse("q", in[0], in[1:]...)
		got := make([]string, len(out))
		for i, h := range out {
			got[i] = h.ID
		}
		want := []string{"d-recent", "c-old", "a-never", "b-never"}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("order %v: fused %v, want %v", perm, got, want)
				break
			}
		}
	}
}

// cutText keeps a string that fits whole — at exactly the bound too — and
// cuts one that does not on a character boundary, never inside one.
func TestCutTextAtTheBound(t *testing.T) {
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{
		{"abc", 3, "abc"},
		{"abc", 4, "abc"},
		{"abcd", 3, "abc"},
		{"売上", 6, "売上"},
		{"売上", 5, "売"},
		{"売上", 3, "売"},
		{"売上", 2, ""},
	} {
		if got := cutText(c.s, c.n); got != c.want {
			t.Errorf("cutText(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
	}
}
