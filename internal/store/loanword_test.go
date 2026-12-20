package store

import (
	"slices"
	"testing"
)

// A loanword of minLoanword characters or more is cut out of the run it
// sits in, wherever it sits — at the start, in the middle, or ending the
// run, where no character after it closes the stretch — and a shorter
// one stays part of the sentence (search.go says why five).
func TestLoanwordRuns(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want []string
	}{
		{[]string{"スクリーンショットの撮り直し"}, []string{"スクリーンショット", "の撮り直し"}},
		{[]string{"撮り直しスクリーンショット"}, []string{"撮り直し", "スクリーンショット"}},
		{[]string{"売上データセットの件数"}, []string{"売上", "データセット", "の件数"}},
		// Exactly minLoanword long.
		{[]string{"セッションの数"}, []string{"セッション", "の数"}},
		{[]string{"数のセッション"}, []string{"数の", "セッション"}},
		// One short of it.
		{[]string{"テーブルの数"}, []string{"テーブルの数"}},
		// The whole run, and a run in a script with spaces.
		{[]string{"パーティション"}, []string{"パーティション"}},
		{[]string{"revenue", "売上"}, []string{"revenue", "売上"}},
	} {
		if got := loanwordRuns(c.in); !slices.Equal(got, c.want) {
			t.Errorf("loanwordRuns(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A katakana fragment longer than one window is asked for as all of its
// windows and stands for that many; anything else is asked for as itself
// and stands for one.
func TestFragmentTermAndWindows(t *testing.T) {
	for _, c := range []struct {
		frag    string
		term    string
		windows int
	}{
		{"スクリーン", "スク クリ リー ーン", 4},
		{"データ", "デー ータ", 2},
		{"デー", "デー", 1},
		{"売上", "売上", 1},
		{"売上データ", "売上データ", 1},
		{"revenue", "revenue", 1},
	} {
		if got := fragmentTerm(c.frag); got != c.term {
			t.Errorf("fragmentTerm(%q) = %q, want %q", c.frag, got, c.term)
		}
		if got := fragmentWindows(c.frag); got != c.windows {
			t.Errorf("fragmentWindows(%q) = %d, want %d", c.frag, got, c.windows)
		}
	}
}
