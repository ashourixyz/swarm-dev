package frontmatter

import (
	"reflect"
	"testing"
)

// If PRWords kept a bracket or a quote, finish would ask gh about "[https://...]" and refuse an epic
// whose PRs all merged: red. If it split on one separator only, a list in the other form would be one word: red.
func TestPRWordsSplitsEveryFormPRWordsDoes(t *testing.T) {
	for in, want := range map[string][]string{
		"[https://github.com/o/r/pull/1]":                       {"https://github.com/o/r/pull/1"},
		`["https://github.com/o/r/pull/1", 'https://x/pull/2']`: {"https://github.com/o/r/pull/1", "https://x/pull/2"},
		"a b,c": {"a", "b", "c"},
		"[]":    nil,
		"":      nil,
		" , ":   nil,
	} {
		if got := PRWords(in); !reflect.DeepEqual(got, want) && (len(got) != 0 || len(want) != 0) {
			t.Errorf("PRWords(%q) = %q, want %q", in, got, want)
		}
	}
}
