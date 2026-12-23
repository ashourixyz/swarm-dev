package ladder

import "testing"

// The cases are recorded from bash's top_rung (bin/lib/lifecycle.sh) through `swarm.sh _top-rung`. If
// TopRung holds a build with a rung above it, misses one at or above the top (fable on sonnet,opus),
// holds one with the ladder off, or ranks a model the ladder lacks, a row goes red.
func TestTopRung(t *testing.T) {
	for _, c := range []struct {
		name, model, escalate, min string
		want                       bool
	}{
		{"below the top", "sonnet", "sonnet,opus", "sonnet", false},
		{"at the top", "opus", "sonnet,opus", "sonnet", true},
		{"above the top: fable on sonnet,opus", "fable", "sonnet,opus", "sonnet", true},
		{"below the first rung", "haiku", "sonnet,opus", "sonnet", false},
		{"every rung above is below min_model", "sonnet", "sonnet,opus", "fable", true},
		{"the ladder empty", "opus", "", "sonnet", false},
		{"the ladder empty, below its top", "sonnet", "", "sonnet", false},
		{"an unranked model", "gpt-9", "sonnet,opus", "sonnet", false},
		{"no model", "", "sonnet,opus", "sonnet", false},
	} {
		if got := TopRung(c.model, c.escalate, c.min); got != c.want {
			t.Errorf("%s: TopRung(%q, %q, %q) = %v; want %v", c.name, c.model, c.escalate, c.min, got, c.want)
		}
	}
}
