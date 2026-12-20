package frontmatter

import "strings"

// prWordsDropped removes what YAML puts around a prs: list and its items: [ ] and both quotes. A Replacer
// copies every other byte as it is, where strings.Map would turn one that is not UTF-8 into U+FFFD.
var prWordsDropped = strings.NewReplacer("[", "", "]", "", `"`, "", "'", "")

// PRWords is a prs: value's URLs, as bin/lib/lifecycle.sh's pr_words splits them: YAML's [ ] and quotes
// gone, then split on commas and blanks (spaces, tabs and newlines), empty words dropped. Each word is
// otherwise kept as written, its case and a number's leading zeroes too. `[a, "b"]`, `a b` and `a,b` all
// give a and b; `[]` gives none.
func PRWords(v string) []string {
	return strings.FieldsFunc(prWordsDropped.Replace(v), func(r rune) bool { return strings.ContainsRune(", \t\n", r) })
}
