package goal

import "strings"

// FromReview is the <from> findings_goal names the review agent by; any other is the conductor.
const FromReview = "review"

// Findings is the goal file findings_goal (bin/lib/build.sh) writes once a tell's findings are taken up:
// the findings addressed (the review agent's when from is FromReview, else the conductor's review
// findings, as tell's header named them), the reply sentence the brief asks for, and the turn bound
// (the goal setting), on one line with its newline.
func Findings(from, reply, turns string) string {
	what := "the conductor's review findings"
	if from == FromReview {
		what = "the review agent's findings"
	}
	return "The goal: " + what + ", sent to you just before this goal, are addressed (each fixed, or declined with a reason in your reply) and you have replied. " +
		reply + " It is met once both hold, or stop after " + turns + " more turns.\n"
}

// FindingsMessage is goal_message's line for a goal file's text: `/goal ` and the text with each run of
// whitespace one space and none at either end.
func FindingsMessage(text string) string {
	return "/goal " + strings.Join(strings.Fields(text), " ")
}
