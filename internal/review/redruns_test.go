package review

import "testing"

// If RedRunBranch stops taking story/<slug>-red, its numbered or dashed forms, or starts taking a
// branch that only starts with it (story/<slug>-reddish), another story's red run or the story's own
// branch, a passed story's review closes the wrong PRs or leaves its red runs open: this goes red.
func TestRedRunBranch(t *testing.T) {
	for branch, want := range map[string]bool{
		"story/s1-red":       true,
		"story/s1-red2":      true,
		"story/s1-red-proof": true,
		"story/s1-red-":      false,
		"story/s1-reddish":   false,
		"story/s1":           false,
		"story/s2-red":       false,
		"story/xs1-red":      false,
		"s1-red":             false,
	} {
		if got := RedRunBranch("s1", branch); got != want {
			t.Errorf("RedRunBranch(s1, %q) = %v, want %v", branch, got, want)
		}
	}
}
