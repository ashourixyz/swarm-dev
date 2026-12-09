package watch

import (
	"slices"
	"testing"
)

// namesTestStories are an epic's stories: a lead story that edits only a board kept outside any repo,
// code stories in svc and api, a docs story in svc, a lead story that shares svc, and a story with no
// kind (an agent builds it).
var namesTestStories = []NameStory{
	{Slug: "lead-board", Kind: "lead", Repos: []string{"board"}},
	{Slug: "code-svc", Kind: "code", Repos: []string{"svc"}},
	{Slug: "lead-svc", Kind: "lead", Repos: []string{"svc"}},
	{Slug: "docs-svc", Kind: "docs", Repos: []string{"svc"}},
	{Slug: "code-api", Kind: "code", Repos: []string{"api"}},
	{Slug: "plain", Repos: []string{"web"}},
}

// If Names stops leaving out a lead story's repo under AgentOnly, a scoped watch resolves the board's
// folder and dies (issue 1692), and the agent case goes red. If it drops a repo a lead story shares with
// a code story, or a story with no kind, the same case does. If it lists a repo twice, puts the
// project's own name anywhere but first, or checks the project for a clone, the own case does. If it
// keeps a repo with no clone, or names the wrong story for it, the cloned case does.
func TestNamesLeavesOutLeadReposAndReposWithNoClone(t *testing.T) {
	cloned := map[string]bool{"svc": true, "api": true}
	for _, c := range []struct {
		name    string
		rule    NameRule
		want    []string
		skipped []Skipped
	}{
		{"every story", NameRule{}, []string{"api", "board", "svc", "web"}, nil},
		{"agent stories only", NameRule{AgentOnly: true}, []string{"api", "svc", "web"}, nil},
		{"the project's own name first, once from it and again from a story", NameRule{Own: "svc", AgentOnly: true,
			Cloned: func(name string) bool { return name != "svc" && cloned[name] }}, []string{"svc", "api", "svc"},
			[]Skipped{{Name: "web", Slug: "plain"}}},
		{"repos with no clone left out", NameRule{Cloned: func(name string) bool { return cloned[name] }},
			[]string{"api", "svc"}, []Skipped{{Name: "board", Slug: "lead-board"}, {Name: "web", Slug: "plain"}}},
	} {
		got, skipped := Names(c.rule, namesTestStories)
		if !slices.Equal(got, c.want) || !slices.Equal(skipped, c.skipped) {
			t.Errorf("%s: Names = %q, skipped %v; want %q, %v", c.name, got, skipped, c.want, c.skipped)
		}
	}
}

// If RepoWords reads a repo: line that does not start the line, drops a second repo: line, or stops
// splitting on tabs, watch's list no longer matches what watch_scope's sed and read -a gave, and this
// goes red. A carriage return stays in its word, as read -a kept it.
func TestRepoWordsReadsAsTheSedDid(t *testing.T) {
	text := "---\nkind: code\nrepo: svc\n---\n\n  repo: indented\nrepo:\tapi  web\nrepo: crlf\r\nnot repo: x\n"
	want := []string{"svc", "api", "web", "crlf\r"}
	if got := RepoWords(text); !slices.Equal(got, want) {
		t.Errorf("RepoWords = %q; want %q", got, want)
	}
}
