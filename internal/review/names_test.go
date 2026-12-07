package review

import "testing"

// If NameSlug stops mapping a conductor's cut name back to its long epic, stops matching a short
// name as it did, matches a slug that is only a prefix of the name, or picks one of two slugs that
// share the cut, this goes red.
func TestNameSlug(t *testing.T) {
	const long = "claude-security-everywhere"
	const cut = "conduct-claude-security-everywhe" // conduct-<long>, cut at 32 characters
	cases := []struct {
		about, name, prefix string
		slugs               []string
		want                string
		ok                  bool
	}{
		{"a cut conductor name maps to its long epic", cut, "conduct-", []string{"other", long}, long, true},
		{"a short name maps as it did", "conduct-e1", "conduct-", []string{"e1", "e10"}, "e1", true},
		{"a short name is not a prefix match", "conduct-e1", "conduct-", []string{"e10"}, "", false},
		{"a builder's cut name maps to its story", "a-story-whose-slug-runs-past-thi", "",
			[]string{"a-story-whose-slug-runs-past-thirty-two"}, "a-story-whose-slug-runs-past-thirty-two", true},
		{"a slug that starts with a digit has agent_name's s", "s1-fix", "", []string{"1-fix"}, "1-fix", true},
		{"a review agent's cut name maps to its story", "review-a-story-whose-slug-runs-p", "review-",
			[]string{"a-story-whose-slug-runs-past-thirty-two"}, "a-story-whose-slug-runs-past-thirty-two", true},
		{"two slugs that share the cut give none", cut, "conduct-", []string{long, long + "-two"}, "", false},
		{"the same slug twice is one", cut, "conduct-", []string{long, long}, long, true},
		{"no slug gives none", cut, "conduct-", nil, "", false},
		{"an empty slug never matches the bare prefix", "conduct-", "conduct-", []string{""}, "", false},
		{"the name is read as agent_name reads it", "Conduct-E1", "conduct-", []string{"e1"}, "e1", true},
	}
	for _, c := range cases {
		got, ok := NameSlug(c.name, c.prefix, c.slugs)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: NameSlug(%q, %q, %q) = %q, %v; want %q, %v", c.about, c.name, c.prefix, c.slugs, got, ok,
				c.want, c.ok)
		}
	}
}
