package guard

import (
	"strings"
	"testing"
)

// If StoryMerge stops refusing a story branch the record does not name, stops reading a pull's
// refspec, or starts refusing the base or a branch that is no story's, a row goes red.
func TestStoryMerge(t *testing.T) {
	allowed := []string{"story/p", "story/x"} // .swarm/stack/x's line, and x's own branch
	for _, c := range []struct {
		words   []string
		allowed []string
		want    string
	}{
		{[]string{"merge", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "origin/story/p"}, allowed, ""},
		{[]string{"merge", "origin/story/y"}, []string{"story/y"}, ""},
		{[]string{"pull", "origin", "story/y"}, allowed, "story/y"},
		{[]string{"pull", "--ff-only", "origin", "story/x"}, allowed, ""},
		{[]string{"merge", "origin/main"}, allowed, ""},
		{[]string{"merge", "origin/main"}, nil, ""},
		{[]string{"merge", "origin/feature/one"}, nil, ""},
		{[]string{"merge", "--no-edit", "main"}, nil, ""},
		{[]string{"pull"}, nil, ""},
		{[]string{"merge", "--abort"}, nil, ""},
		{[]string{"merge", "story/y"}, allowed, "story/y"},
		{[]string{"merge", "refs/remotes/origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "refs/heads/story/y"}, allowed, "story/y"},
		{[]string{"merge", "remotes/origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "origin/story/y~1"}, allowed, "story/y"},
		{[]string{"merge", "origin/story/y^"}, allowed, "story/y"},
		{[]string{"merge", "story/y@{u}"}, allowed, "story/y"},
		{[]string{"pull", "origin", "+story/y:story/y"}, allowed, "story/y"},
		{[]string{"pull", "origin", "main:story/y"}, allowed, "story/y"},
		{[]string{"merge", "origin/main", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-m", "story/y", "origin/main"}, allowed, ""},
		{[]string{"merge", "-qm", "story/y", "origin/main"}, allowed, ""},
		{[]string{"merge", "--message", "story/y", "origin/main"}, allowed, ""},
		{[]string{"merge", "--message=story/y", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-mstory/y", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-STim", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-S", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-qS", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-Sm", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-ms", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-qs", "ours", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "-qs", "story/y", "origin/main"}, allowed, ""},
		{[]string{"pull", "-rmerges", "origin", "story/y"}, allowed, "story/y"},
		{[]string{"merge", "--", "origin/story/y"}, allowed, "story/y"},
		{[]string{"merge", "origin/story/y"}, []string{"origin/story/y"}, ""},
		{[]string{"merge", "origin/story/y"}, []string{"y", "main", ""}, "story/y"},
		{[]string{"rebase", "origin/story/y"}, nil, ""},
		{[]string{"merge", "https://github.com/o/story/y"}, nil, ""},
		{nil, nil, ""},
	} {
		if got := StoryMerge(c.words, c.allowed); got != c.want {
			t.Errorf("StoryMerge(%q, %q) = %q, want %q", c.words, c.allowed, got, c.want)
		}
	}
}

// If OwnSlug gives a slug for a branch that is not exactly story/<slug>, the hook reads another
// story's record, or a path outside .swarm/stack/, and this goes red.
func TestOwnSlug(t *testing.T) {
	for branch, want := range map[string]string{
		"story/x": "x", "story/stack-merge-guard": "stack-merge-guard",
		"main": "", "story/": "", "story/a/b": "", "story/..": "", "story/X": "", "origin/story/x": "", "": "",
	} {
		if got := OwnSlug(branch); got != want {
			t.Errorf("OwnSlug(%q) = %q, want %q", branch, got, want)
		}
	}
}

// If the refusal stops naming the branch, the Stacked line, the restack nudge or depends_on, a builder refused
// cannot tell what would let the merge through, and this goes red.
func TestStoryMergeRefusal(t *testing.T) {
	got := StoryMergeRefusal("story/y", "story/x")
	for _, s := range []string{"story/y is another story's branch", "a Stacked line in swarm.sh status", "a restack nudge", "for story/x", "depends_on on the base"} {
		if !strings.Contains(got, s) {
			t.Errorf("StoryMergeRefusal lacks %q:\n%s", s, got)
		}
	}
	if strings.HasSuffix(got, ".") || strings.Contains(got, "\n") {
		t.Errorf("StoryMergeRefusal must be one line with no closing stop, which the hook adds: %q", got)
	}
}
