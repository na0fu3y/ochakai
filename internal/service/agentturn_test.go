package service

import "testing"

// A turn keeps the query a person ran and never what came back.
func TestATurnKeepsNoResult(t *testing.T) {
	for in, want := range map[string]string{
		"実行 SQL(1 KB 読み取り)\n\n```sql\nSELECT 1\n```\n\n結果(全 1 行):\n\n```\nx\n1\n```": "実行 SQL(1 KB 読み取り)\n\n```sql\nSELECT 1\n```",
		"実行できませんでした\n\n```sql\nSELECT 1\n```\n\nエラー: no table":                       "実行できませんでした\n\n```sql\nSELECT 1\n```\n\nエラー: no table",
		"この表を見てください\n```\na\n```\n\n結果(全 1 行)はどう読みますか?":                              "この表を見てください\n```\na\n```\n\n結果(全 1 行)はどう読みますか?",
		"売上は?": "売上は?",
	} {
		if got := withoutResult(in); got != want {
			t.Errorf("withoutResult(%q) = %q, want %q", in, got, want)
		}
	}
}
