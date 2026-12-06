package merge

import (
	"slices"
	"strings"
	"testing"
)

// Every want below is what the Python helper's like, max and rebased gave on python3 (tag v0.34.0's
// bin/lib/dropped_lines). An edit pairs a removed line with the added line it is most like, so a ratio
// one bit off can pair another line and clear or keep another dropped line.

// If droppedLike compared more than droppedLikeBytes bytes, read an empty pair as 0, took the longest
// common subsequence in place of difflib's longest blocks, or broke a tie of blocks another way, a want
// here would not match.
func TestDroppedLike(t *testing.T) {
	rows := []struct {
		a, b string
		want float64
	}{
		{"", "", 1.0},
		{"abc", "", 0.0},
		{"the helper reads the file", "the helper reads each file", 0.9019607843137255},
		{"abxcd", "abcd", 0.8888888888888888},
		{"qabxcdef", "abycdf", 0.7142857142857143},
		{"aaaa", "aa", 0.6666666666666666},
		{"xyzabc", "abcxyz", 0.5},
		{strings.Repeat("a", 161) + "b", strings.Repeat("a", 161) + "c", 1.0}, // only the first 160 bytes count
		{"abbcaba", "bbab", 0.36363636363636365},                              // the last of two tied blocks gives 0.545
		{"for t in a_test b_test; do echo floor; done", "for t in a_test b_test main_test; do echo floor; done", 0.8958333333333334},
	}
	for _, r := range rows {
		if got := droppedLike([]byte(r.a), []byte(r.b)); got != r.want {
			t.Errorf("droppedLike(%q, %q) = %v, want %v", r.a, r.b, got, r.want)
		}
	}
}

// If droppedMostLike took the last of a tie, as a sort would, the removed line an edit pairs with
// would change with the hunk's order.
func TestDroppedMostLike(t *testing.T) {
	for _, cut := range [][]string{{"alpha zeta", "alpha beta"}, {"alpha beta", "alpha zeta"}} {
		lines := [][]byte{[]byte(cut[0]), []byte(cut[1])}
		if got := string(droppedMostLike(lines, []byte("alpha delta"))); got != cut[0] {
			t.Errorf("droppedMostLike(%q, \"alpha delta\") = %q, want the first of the tie, %q", cut, got, cut[0])
		}
	}
}

// If droppedRebased took the shared ends from text in place of old and new, gave one line for an empty
// cut, or made the edit where text does not start and end as old does, a want here would not match.
func TestDroppedRebased(t *testing.T) {
	rows := []struct {
		old, new, text string
		want           []string
	}{
		{"list a b", "list a b c", "list a b z", []string{"list a b c z", "list a b z c"}},
		{"a cat sat", "a dog sat", "a cat cat sat", []string{"a dog cat sat", "a cat dog sat"}},
		{"x one y", "x two y", "q one y", nil},
		{"keep", "keep", "keep", []string{"keep", "keep"}},
		{"ab", "aXb", "ab", []string{"aXb", "aXb"}},
	}
	for _, r := range rows {
		var got []string
		for _, line := range droppedRebased([]byte(r.old), []byte(r.new), []byte(r.text)) {
			got = append(got, string(line))
		}
		if !slices.Equal(got, r.want) {
			t.Errorf("droppedRebased(%q, %q, %q) = %q, want %q", r.old, r.new, r.text, got, r.want)
		}
	}
}
