package leadblock

import (
	"strings"
	"testing"
)

// heldRecord is one call of Held's record.
type heldRecord struct{ command, target, outcome string }

// heldRecorder gives a record func that keeps each call in *got.
func heldRecorder(got *[]heldRecord) func(command, target, outcome string) {
	return func(command, target, outcome string) {
		*got = append(*got, heldRecord{command, target, outcome})
	}
}

// heldBlock is bash held_story's block for s1 with one PR, https://x/1, the why for its cause.
func heldBlock(cause, why string) string {
	return "**Held (" + cause + ").** The builder stopped because " + why + ", and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:\n\n" +
		"- Lift the hold: run `swarm.sh reset s1 <reason>`, which puts its kind back and leaves `attempts:` as it is, so it is built again. Lifting a hold is not the story's one reset, and a later pause or error holds it again.\n" +
		"- Or drop it: run `swarm.sh drop s1 <reason>`, which takes this story off the board, and commit the change in a board PR.\n\n" +
		"The attempts' PRs:\n\n- https://x/1\n"
}

// Each case is bash held_story's run for its cause: the block word for word, kind: lead with
// escalated_from: and held_for: <cause> in the state file, one held line `ok (<cause>)` and the line
// close prints. If the paused why were written for cleared-on-error, held_for: were left unset, or the
// held line or printed line changed, a case goes red on its field.
func TestHeld(t *testing.T) {
	for _, tc := range []struct{ cause, why string }{
		{cause: "paused", why: "it paused on its goal"},
		{cause: "cleared-on-error", why: "its goal was cleared on an error"},
	} {
		t.Run(tc.cause, func(t *testing.T) {
			w, dir := blockProject(t, "kind: code", nil)
			var got []heldRecord
			line, err := Held(w, "s1", tc.cause, `[{"url":"https://x/1"}]`, heldRecorder(&got))
			if err != nil {
				t.Fatalf("Held: %v", err)
			}
			if want := "held: s1 is kind: lead now (" + tc.cause + "), for the lead to lift the hold with reset, or drop"; line != want {
				t.Errorf("line = %q, want %q", line, want)
			}
			if b, want := blockRead(t, dir, blockFile), heldBlock(tc.cause, tc.why); b != want {
				t.Errorf("block = %q, want %q", b, want)
			}
			want := "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\nheld_for: " + tc.cause + "\nheld_for@base:\n"
			if s := blockRead(t, dir, stateFile); s != want {
				t.Errorf("state file = %q, want %q", s, want)
			}
			if len(got) != 1 || got[0] != (heldRecord{"held", "s1", "ok (" + tc.cause + ")"}) {
				t.Errorf("records = %v, want one held line for s1, ok (%s)", got, tc.cause)
			}
		})
	}
}

// A Block that fails is Held's error, and nothing after it runs: no held_for: and no held line. If
// Held set held_for: or recorded the hold after a failed Block, this goes red.
func TestHeldBlockFails(t *testing.T) {
	w, dir := blockProject(t, "kind: code", nil)
	var got []heldRecord
	_, err := Held(w, "s1", "paused", "not json", heldRecorder(&got))
	if err == nil || !strings.HasPrefix(err.Error(), "s1: could not read its PRs") {
		t.Fatalf("Held err = %v, want Block's", err)
	}
	if s := blockRead(t, dir, stateFile); s != "(none)" {
		t.Errorf("state file = %q, want none", s)
	}
	if len(got) != 0 {
		t.Errorf("records = %v, want none", got)
	}
}
