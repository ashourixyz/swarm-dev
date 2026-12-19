package goal

import "testing"

// findingsReply is reply_sentence's text, as bash passes it.
const findingsReply = "When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR."

// The goal files bash's findings_goal wrote with goal = 3, byte for byte.
func TestFindings(t *testing.T) {
	cases := []struct{ from, want string }{
		{FromReview, "The goal: the review agent's findings, sent to you just before this goal, are addressed (each fixed, or declined with a reason in your reply) and you have replied. When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR. It is met once both hold, or stop after 3 more turns.\n"},
		{"conductor", "The goal: the conductor's review findings, sent to you just before this goal, are addressed (each fixed, or declined with a reason in your reply) and you have replied. When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR. It is met once both hold, or stop after 3 more turns.\n"},
	}
	for _, c := range cases {
		if got := Findings(c.from, findingsReply, "3"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.from, got, c.want)
		}
	}
}

// goal_message's line: whitespace runs squeezed to one space, none at either end.
func TestFindingsMessage(t *testing.T) {
	if got := FindingsMessage(" a \t\n b  c\n"); got != "/goal a b c" {
		t.Errorf("got %q", got)
	}
}
