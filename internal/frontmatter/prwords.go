package frontmatter

import "strings"

// PRWords is a prs: value's URLs, as bin/lib/lifecycle.sh's pr_words splits them: YAML's [ ] and quotes
// gone, then split on spaces and commas, empty words dropped. `[a, "b"]`, `a b` and `a,b` all give a and b;
// `[]` gives none.
func PRWords(v string) []string {
	v = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]"'`, r) {
			return -1
		}
		return r
	}, v)
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
}
