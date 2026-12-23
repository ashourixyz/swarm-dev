package main

import "testing"

// If _ladder-next read other settings than escalate_ladder and min_model, printed on no rung left, or
// took other than one argument, a row goes red.
func TestLadderNextEntry(t *testing.T) {
	env := append(handoff("", ""), "SWARMDEV_CFG_escalate_ladder=sonnet,opus,fable", "SWARMDEV_CFG_min_model=opus")
	for _, c := range []struct {
		name, out string
		args      []string
		code      int
	}{
		{"a rung below min_model skipped", "opus\n", []string{"haiku"}, 0},
		{"the top rung", "", []string{"fable"}, 1},
		{"a model off the ladder", "", []string{"gpt"}, 1},
		{"no model", "", nil, exitUsage},
		{"two models", "", []string{"haiku", "opus"}, exitUsage},
	} {
		got := runFixture(t, env, "", append([]string{"_ladder-next"}, c.args...)...)
		if got.code != c.code || got.stdout != c.out || (c.code == exitUsage) != (got.stderr != "") {
			t.Errorf("_ladder-next, %s: code %d, stdout %q, stderr %q; want %d, %q", c.name, got.code, got.stdout, got.stderr, c.code, c.out)
		}
	}
}
