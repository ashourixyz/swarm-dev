package drive

import (
	"maps"
	"slices"
	"testing"
)

// If a done conductor reads as running, it is never collected; if the backlog conductor is held by a
// board PR that only looks like a finish PR (there is no finish of the backlog), or by another epic's
// finish PR, another story's PR or its own branch in a repo it is not in, it is never collected
// either. If a story PR of the epic, the PR its prs: names, its epic's finish PR or a status herdr
// gives that is not idle stops holding it, this goes red.
func TestCollectable(t *testing.T) {
	open := func(repo, head string) map[string]map[string]string {
		return map[string]map[string]string{repo: {head: "https://github.com/" + repo + "/pull/1"}}
	}
	story := func(slug, repo string, prs ...string) []StoryPRs {
		return []StoryPRs{{Slug: slug, Repo: repo, PRs: prs}}
	}
	cases := []struct {
		name string
		r    Reported
		want bool
	}{
		{"nothing open, herdr lists none", Reported{Epic: "e", Stories: story("s", "o/a")}, true},
		{"a done turn", Reported{Epic: "e", Status: "done"}, true},
		{"another epic's finish PR", Reported{Epic: "e", Board: "o/b", Open: open("o/b", FinishBranch+"f")}, true},
		{"the backlog's board/finish-backlog", Reported{Epic: Backlog, Board: "o/b", Open: open("o/b", FinishBranch+Backlog)}, true},
		{"another story's PR in its repo", Reported{Epic: "e", Stories: story("s", "o/a"), Open: open("o/a", StoryBranch+"t")}, true},
		{"its branch in another repo", Reported{Epic: "e", Stories: story("s", "o/a"), Open: open("o/b", StoryBranch+"s")}, true},
		{"a story PR of the epic", Reported{Epic: Backlog, Stories: story("s", "o/a"), Open: open("o/a", StoryBranch+"s")}, false},
		{"the PR its prs: names", Reported{Epic: "e", Stories: story("s", "o/a", "https://github.com/o/b/pull/1"), Open: open("o/b", "story/t")}, false},
		{"its epic's finish PR", Reported{Epic: "e", Board: "o/b", Open: open("o/b", FinishBranch+"e")}, false},
		{"an unknown status", Reported{Epic: "e", Status: "unknown"}, false},
	}
	for _, tc := range cases {
		if got := Collectable(tc.r); got != tc.want {
			t.Errorf("%s: Collectable %v; want %v", tc.name, got, tc.want)
		}
	}
}

// If a fork's PR on story/<slug> counts, a stranger's PR holds a conductor open; if the list's URLs or
// a bad list's error are lost, the tick holds on nothing or on a misread. Each goes red.
func TestOpenHeads(t *testing.T) {
	got, err := OpenHeads([]byte(`[{"url":"u1","headRefName":"story/s","isCrossRepository":false},` +
		`{"url":"u2","headRefName":"story/t","isCrossRepository":true},{"url":"u3","headRefName":"board/finish-e"}]`))
	want := map[string]string{"story/s": "u1", "board/finish-e": "u3"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("OpenHeads = %v, %v; want %v", got, err, want)
	}
	if _, err := OpenHeads([]byte("not json")); err == nil {
		t.Error("OpenHeads of a list that does not parse gave no error")
	}
}

// If a prs: value's YAML list or quotes stay in its words, no URL matches an open PR; if a PR URL's
// repo is misread, or a word that is no PR URL passes, the tick reads the wrong repo. Each goes red.
func TestPRWordsAndRepo(t *testing.T) {
	if got, want := PRWords(`[https://github.com/o/a/pull/1, "https://github.com/o/b/pull/2"]`),
		[]string{"https://github.com/o/a/pull/1", "https://github.com/o/b/pull/2"}; !slices.Equal(got, want) {
		t.Errorf("PRWords = %q; want %q", got, want)
	}
	if repo, ok := PRRepo("https://github.com/o/b/pull/2"); !ok || repo != "o/b" {
		t.Errorf("PRRepo = %q, %v; want o/b", repo, ok)
	}
	if _, ok := PRRepo("https://github.com/o/b/issues/2"); ok {
		t.Error("PRRepo took an issue's URL as a PR's")
	}
}
