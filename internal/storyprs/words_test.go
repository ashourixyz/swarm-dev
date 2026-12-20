package storyprs

import (
	"slices"
	"testing"
)

// If Words kept a bracket or a quote, took a comma or a blank as part of a URL, or gave an empty word,
// review --head would compare a URL no PR has: red. If it folded a URL's case or dropped a leading zero, as
// Match's canon does, the URL would not be the one the story lists: red.
func TestWords(t *testing.T) {
	const one, two = "https://github.com/o/r/pull/1", "https://github.com/o/r/pull/2"
	for _, c := range []struct {
		name, value string
		want        []string
	}{
		{"one URL", one, []string{one}},
		{"brackets", "[" + one + "]", []string{one}},
		{"comma", one + "," + two, []string{one, two}},
		{"double quotes", `"` + one + `"`, []string{one}},
		{"single quotes", "'" + one + "'", []string{one}},
		{"space", one + " " + two, []string{one, two}},
		{"tab", one + "\t" + two, []string{one, two}},
		{"newline", one + "\n" + two + "\n", []string{one, two}},
		{"YAML list in its order", `["` + two + `", '` + one + `']`, []string{two, one}},
		{"mixed case", "https://GitHub.com/O/r/pull/1", []string{"https://GitHub.com/O/r/pull/1"}},
		{"leading zeroes", "https://github.com/o/r/pull/007", []string{"https://github.com/o/r/pull/007"}},
		{"a byte that is not UTF-8", one + "\xff", []string{one + "\xff"}},
		{"empty", "", nil},
		{"empty list", "[]", nil},
		{"separators alone", " ,\t, ", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Words(c.value); !slices.Equal(got, c.want) {
				t.Errorf("Words(%q) = %q, want %q", c.value, got, c.want)
			}
		})
	}
}
