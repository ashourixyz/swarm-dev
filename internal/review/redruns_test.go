package review

import (
	"slices"
	"strings"
	"testing"
)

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

// If RedRunFailed gives failed checks while one is unfinished (pending, or in a bucket it does not know),
// or when none failed, or from an answer it cannot read, the early pass closes a red run that has not
// gone red: this goes red. So it does when it drops, repeats or reorders a failed check's name.
func TestRedRunFailed(t *testing.T) {
	for _, c := range []struct {
		name, data string
		failed     []string
		why        string
	}{
		{"red", `[{"name":"test","bucket":"fail"},{"name":"lint","bucket":"pass"},{"name":"build","bucket":"fail"},{"name":"test","bucket":"fail"},{"name":"docs","bucket":"skipping"},{"name":"old","bucket":"cancel"}]`,
			[]string{"build", "test"}, ""},
		{"still running", `[{"name":"test","bucket":"fail"},{"name":"lint","bucket":"pending"}]`, nil, "its checks have not finished"},
		{"unknown bucket", `[{"name":"test","bucket":"fail"},{"name":"lint","bucket":"new"}]`, nil, "its checks have not finished"},
		{"green", `[{"name":"test","bucket":"pass"}]`, nil, "none of its checks failed"},
		{"cancelled", `[{"name":"test","bucket":"cancel"}]`, nil, "none of its checks failed"},
		{"no checks", `[]`, nil, "none of its checks failed"},
		{"no JSON", `oops`, nil, "its checks could not be read: gh pr checks gave no JSON array of checks: "},
	} {
		failed, why := RedRunFailed([]byte(c.data))
		if !slices.Equal(failed, c.failed) || !strings.HasPrefix(why, c.why) || (c.why == "") != (why == "") {
			t.Errorf("%s: RedRunFailed gave %q, %q; want %q, %q", c.name, failed, why, c.failed, c.why)
		}
	}
}
