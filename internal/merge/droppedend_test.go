package merge

import "testing"

// TestDroppedHoldEndAsDroppedHoldGlueGaveIt holds DroppedHoldEnd to bash's dropped_hold glue, word for
// word: a pass goes on, a refusal refuses with its text and no hold, a hold holds naming its what and
// the builder's step, and an unchecked hold names its why and the user's step, both with hold=dropped-lines.
// If a kind gave another refusal or hold kind, merge would let a PR past the dropped-lines check or name
// the wrong step: this goes red.
func TestDroppedHoldEndAsDroppedHoldGlueGaveIt(t *testing.T) {
	cases := []struct {
		name      string
		o         DroppedHoldOutcome
		why, hold string
	}{
		{"pass", DroppedHoldOutcome{Kind: DroppedHoldPass}, "", ""},
		{"refuse", DroppedHoldOutcome{Kind: DroppedHoldRefuse, Text: "the head moved: review the new head"}, "the head moved: review the new head", ""},
		{"held", DroppedHoldOutcome{Kind: DroppedHoldHeld, Text: "dropped base lines: 1, first f: x"},
			"held: s (dropped base lines: 1, first f: x); the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand", "dropped-lines"},
		{"unchecked", DroppedHoldOutcome{Kind: DroppedHoldUnchecked, Text: "gh failed"},
			"held: s (dropped base lines unchecked: gh failed); the user checks the merge by hand and merges it, or runs swarm.sh merge again", "dropped-lines"},
	}
	for _, c := range cases {
		why, hold := DroppedHoldEnd(c.o, "s")
		if why != c.why || hold != c.hold {
			t.Errorf("%s: DroppedHoldEnd = %q, %q; want %q, %q", c.name, why, hold, c.why, c.hold)
		}
	}
}
