package watch

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/stalls"
)

// NameStory is one story file as Names reads it: its slug, its kind: (as fm gives it, trimmed) and
// the words of its repo: lines (RepoWords).
type NameStory struct {
	Slug  string
	Kind  string
	Repos []string
}

// NameRule is how Names builds one repo list.
type NameRule struct {
	// Own is the project's own name when the project is a git repo, else "". It comes first, and is
	// never checked for a clone: the project is its own clone.
	Own string
	// AgentOnly leaves out each story an agent does not build (a lead story's): a scoped watch (--epic
	// or --backlog) watches only the repos its agents open PRs in.
	AgentOnly bool
	// Cloned, when set, says whether a repo name has a clone; Names leaves out each name it says has
	// none. Nil keeps every name.
	Cloned func(name string) bool
}

// Skipped is a repo Names left out for having no clone, and the first story (in the order given)
// that names it.
type Skipped struct {
	Name, Slug string
}

// RepoWords returns the repo names in a story file's text, as watch_scope's
// `sed -n 's/^repo: *//p' | read -r -a` took them: from each line that starts with "repo:", what
// follows it, split on spaces, tabs and newlines. A carriage return stays part of a word, as it did.
func RepoWords(text string) []string {
	var words []string
	for _, line := range strings.Split(text, "\n") {
		rest, ok := strings.CutPrefix(line, "repo:")
		if !ok {
			continue
		}
		words = append(words, strings.FieldsFunc(rest, func(r rune) bool { return r == ' ' || r == '\t' })...)
	}
	return words
}

// Names returns a watch's repo list, as the board names each repo: r.Own when it is set, then each
// repo the stories name, sorted and each once (as sort -u gave them, in byte order), leaving out the
// stories of a kind no agent builds when r.AgentOnly is set. With r.Cloned set, a name other than
// r.Own that it says has no clone is left out too, and returned in skipped. A story repo equal to
// r.Own stays in the list after it, as watch_repos already resolves each owner/name once.
func Names(r NameRule, stories []NameStory) (names []string, skipped []Skipped) {
	first := map[string]string{}
	var repos []string
	for _, s := range stories {
		if r.AgentOnly && !slices.Contains(stalls.AgentKinds, s.Kind) {
			continue
		}
		for _, name := range s.Repos {
			if _, ok := first[name]; !ok {
				first[name] = s.Slug
				repos = append(repos, name)
			}
		}
	}
	slices.Sort(repos)
	if r.Own != "" {
		names = append(names, r.Own)
	}
	for _, name := range repos {
		if r.Cloned != nil && name != r.Own && !r.Cloned(name) {
			skipped = append(skipped, Skipped{Name: name, Slug: first[name]})
			continue
		}
		names = append(names, name)
	}
	return names, skipped
}
