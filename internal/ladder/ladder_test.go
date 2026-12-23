package ladder

import (
	"path/filepath"
	"testing"
)

// The cases are recorded from bash's model_rank (bin/swarm.sh) and ladder_next (bin/lib/lifecycle.sh)
// over LADDER_MODELS. If Rank ranks a model the ladder lacks, or ranks one of its models out of order,
// a row goes red.
func TestRank(t *testing.T) {
	for _, c := range []struct {
		model string
		want  int
		ok    bool
	}{
		{"haiku", 0, true},
		{"sonnet", 1, true},
		{"opus", 2, true},
		{"fable", 3, true},
		{"gpt", -1, false},
		{"", -1, false},
	} {
		if got, ok := Rank(c.model); ok != c.ok || (ok && got != c.want) {
			t.Errorf("Rank(%q) = %d, %v; want %d, %v", c.model, got, ok, c.want, c.ok)
		}
	}
}

// If Next ignores min_model, steps down or sideways, or finds a rung for a model off the ladder or a
// build at the ladder's top (fable on sonnet,opus), a row goes red.
func TestNext(t *testing.T) {
	for _, c := range []struct {
		name, model, escalate, min, want string
		ok                               bool
	}{
		{"the next rung up", "sonnet", "sonnet,opus,fable", "haiku", "opus", true},
		{"a build below the first rung steps to it", "haiku", "sonnet,opus,fable", "sonnet", "sonnet", true},
		{"a rung below min_model is skipped", "haiku", "sonnet,opus,fable", "opus", "opus", true},
		{"every rung above is below min_model", "haiku", "haiku,opus", "fable", "", false},
		{"fable on sonnet,opus", "fable", "sonnet,opus", "sonnet", "", false},
		{"fable at the top", "fable", "sonnet,opus,fable", "sonnet", "", false},
		{"opus at the top of sonnet,opus", "opus", "sonnet,opus", "sonnet", "", false},
		{"a model off the ladder", "gpt", "sonnet,opus,fable", "sonnet", "", false},
		{"an empty ladder", "sonnet", "", "sonnet", "", false},
	} {
		if got, ok := Next(c.model, c.escalate, c.min); got != c.want || ok != c.ok {
			t.Errorf("%s: Next(%q, %q, %q) = %q, %v; want %q, %v", c.name, c.model, c.escalate, c.min, got, ok, c.want, c.ok)
		}
	}
}

// If LockDir names a path other than bash's step_lock dir, .swarm/locks/step-up-<slug>, this goes red.
func TestLockDir(t *testing.T) {
	if got, want := LockDir("/p", "s1"), filepath.Join("/p", ".swarm", "locks", "step-up-s1"); got != want {
		t.Errorf("LockDir = %q; want %q", got, want)
	}
}
