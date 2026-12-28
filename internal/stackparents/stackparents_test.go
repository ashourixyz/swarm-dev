package stackparents

import (
	"reflect"
	"testing"
)

const (
	own = "https://github.com/o/r/pull/9"
	p1  = "https://github.com/o/r/pull/1"
	p2  = "https://github.com/o/r/pull/2"
)

// If Parents stops reading the words after "Merge after", stops cutting the backticks and full stop a
// brief's line puts round a URL, splits on spaces but not commas, keeps a word that is not a PR URL,
// lists a parent twice or names the PR itself, a row goes red, and findings would count a parent's
// tests as the PR's own, or skip the PR's own.
func TestParents(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{"no line names a parent", "Built it.\nFAIL TestX", nil},
		{"one parent in backticks", "Merge after `" + p1 + "`.", []string{p1}},
		{"two parents, comma-separated, after other text", "Stacked. Merge after " + p1 + "," + p2 + " please", []string{p1, p2}},
		{"a word that is not a PR URL is skipped", "Merge after the parent: " + p2 + "/files and " + p1, []string{p1}},
		{"a parent named twice is listed once", "Merge after " + p1 + "\nMerge after (" + p1 + ") and " + p2, []string{p1, p2}},
		{"the PR's own URL is no parent", "Merge after " + own + " " + p1, []string{p1}},
		{"a URL before the marker is not a parent", p2 + " Merge after " + p1, []string{p1}},
	} {
		if got := Parents(c.body, own); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Parents(%q) = %q, want %q", c.name, c.body, got, c.want)
		}
	}
}

// If Words drops a word that is not a PR URL, keeps one before the marker, joins two that a comma parts,
// or leaves a backtick or full stop on one, this goes red, and a parent's merge misses a stacked story.
func TestWords(t *testing.T) {
	body := "Does it.\r\nSo, Merge after (`" + p1 + "`,x). Merge after\nMerge after\nMerge after " + p2 + ".\r\n"
	if got, want := Words(body), []string{p1, "x", "Merge", "after", p2}; !reflect.DeepEqual(got, want) {
		t.Errorf("Words(%q) = %q, want %q", body, got, want)
	}
}
