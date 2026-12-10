package review

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// A story is built in one worktree and opens its PR in one repo, and its review agent reviews only a
// PR of that worktree's repo. So a story whose touches name files in two repos would open a second PR
// that no review agent reviews: planning refuses it and asks for one story per repo.

// Repos is each repo a story names, in the order it first names it: its own repo (fm's repo:, or
// project, the project's own name, when it has none or names the project), then the repo of each
// touches entry (entries, as touchesrows.Entries gives them, where "" is the project's own repo).
func Repos(fm map[string]string, entries []touchesrows.Entry, project string) []string {
	name := func(r string) string {
		if r == "" {
			return project
		}
		return r
	}
	own := strings.TrimSpace(fm["repo"])
	if own == project {
		own = ""
	}
	out := []string{name(own)}
	for _, e := range entries {
		r := name(e.Repo)
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// SpanLine is planning's refusal of story slug, whose touches name repos (Repos' answer), or "" when
// they name one repo.
func SpanLine(slug string, repos []string) string {
	if len(repos) < 2 {
		return ""
	}
	return slug + " names " + strings.Join(repos[:len(repos)-1], ", ") + " and " + repos[len(repos)-1] +
		" in its repo: and touches, but a story builds in one repo and its review agent reviews only that repo's PR;" +
		" split it into one story per repo, each with its own repo: line"
}
