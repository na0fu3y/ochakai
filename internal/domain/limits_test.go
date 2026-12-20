package domain

import "testing"

// The boundaries of what an address may be (docs/spec/addressing.md):
// a segment of at most 128 bytes, an id or bundle path of at most 512.
// OKF sets no limit (SPEC §2 makes an id a path and stops there); these
// are ochakai's, and a limit is only a limit if its edge is where it says.
func TestPathLimitsSitWhereTheSpecSays(t *testing.T) {
	a := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = 'a'
		}
		return string(b)
	}
	// pathOf builds a path of exactly n bytes from segments of at most
	// 100 bytes, every one of them valid.
	pathOf := func(n int, suffix string) string {
		n -= len(suffix)
		p := ""
		for n > 0 {
			if p != "" {
				p += "/"
				n--
			}
			k := min(n, 100)
			if n-k == 1 { // never leave a lone byte for "/" with nothing after it
				k--
			}
			p += a(k)
			n -= k
		}
		return p + suffix
	}

	for _, tc := range []struct {
		name string
		got  bool
		want bool
	}{
		{"a 128-byte segment", ValidID(a(128)), true},
		{"a 129-byte segment", ValidID(a(129)), false},
		{"a 512-byte id", ValidID(pathOf(512, "")), true},
		{"a 513-byte id of valid segments", ValidID(pathOf(513, "")), false},
		{"a 512-byte prefix", ValidIDPrefix(pathOf(512, "")), true},
		{"a 513-byte prefix of valid segments", ValidIDPrefix(pathOf(513, "")), false},
		{"a 512-byte bundle path", ValidBundlePath(pathOf(512, ".csv")), true},
		{"a 513-byte bundle path of valid segments", ValidBundlePath(pathOf(513, ".csv")), false},
		{"an empty bundle path", ValidBundlePath(""), false},
		{"a 128-byte file name", ValidFileName(a(124) + ".csv"), true},
		{"a 129-byte file name", ValidFileName(a(125) + ".csv"), false},
		{"a 128-byte producer", ValidProducer(a(126) + "/1"), true},
		{"a 129-byte producer", ValidProducer(a(127) + "/1"), false},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: valid = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	if n := len(pathOf(513, "")); n != 513 {
		t.Fatalf("pathOf built %d bytes", n)
	}

	// docs/spec/files.md: a file of at most 5 MiB, and not an empty one.
	if err := ValidateFile("data.csv", MaxFileSize); err != nil {
		t.Errorf("a file of exactly MaxFileSize is refused: %v", err)
	}
	if err := ValidateFile("data.csv", MaxFileSize+1); err == nil {
		t.Error("a file one byte over MaxFileSize is accepted")
	}
	if err := ValidateFile("data.csv", 1); err != nil {
		t.Errorf("a one-byte file is refused: %v", err)
	}
}

// A title absent, the name is the id's last segment (SPEC §4.1 lets a
// consumer make one from the filename), and a one-segment id is its own.
func TestDisplayTitleOfAnIDWithALeadingSlash(t *testing.T) {
	if got := DisplayTitle("", "/x"); got != "x" {
		t.Errorf("DisplayTitle(\"\", \"/x\") = %q, want %q", got, "x")
	}
}

// The types guide folds its bullets at a width; a word that exactly fills
// the line stays on it, one more column carries it over.
func TestWrapItemFoldsAtTheWidth(t *testing.T) {
	for _, tc := range []struct {
		in    string
		width int
		want  string
	}{
		{"aaa bbb ccc", 7, "aaa bbb\n  ccc"},
		{"aaa bbb ccc", 6, "aaa\n  bbb\n  ccc"},
		{"aaa bb c", 8, "aaa bb c"},
		{"aaa bbbbbbbbbb c", 8, "aaa\n  bbbbbbbbbb\n  c"},
		{"a b c d", 5, "a b c\n  d"},
		{"a — b", 5, "a — b"}, // the dash is one column, not three bytes
	} {
		if got := wrapItem(tc.in, tc.width); got != tc.want {
			t.Errorf("wrapItem(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
	}
}
