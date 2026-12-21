package brief

import (
	"strconv"
	"strings"
)

// ReviewTailIn is what the review brief's tail reads: the frame (Home and Project for the swarm.sh
// prefix, CapRound and FindingsLog for the round cap and the finding rule), the codex settings
// (Codex and BuilderCodex, read through rulesCodexOff), the story's slug, its PR, the findings file
// ($4), the head and round under review, demote_kinds as the config holds it, the builder's herdr name
// and the hand-off text review_handoff gives.
type ReviewTailIn struct {
	Frame                    Input
	Codex                    Rules
	Slug, PR, Findings, Head string
	Round                    int
	DemoteKinds, Agent       string
	Handoff                  string
}

// reviewTailFix is the triage's fix and defer words: under the round cap (from in.Frame.CapRound) only
// a regression or a line now false is to fix; before it, demote_kinds narrows the fix for the kinds it
// lists, and its list joins the deferred reason, each comma followed by a space.
func reviewTailFix(in ReviewTailIn) (fix, deferred string) {
	fix = "One that is real and inside the story is to fix: the builder fixes it, never you."
	deferred = "the round cap holds back (from\nround " + strconv.Itoa(in.Frame.CapRound) + ")"
	switch {
	case in.Round >= in.Frame.CapRound:
		fix = "Under the round cap above, only a regression this PR introduces or a line now false about the\ncode is to fix: the builder fixes it, never you."
	case in.DemoteKinds != "":
		fix = "One that is real and inside the story is to fix, except one of the demoted kinds above, which is\nto fix only as a regression this PR introduces or a line now false about the code: the builder fixes\nit, never you."
	}
	if in.DemoteKinds != "" {
		deferred += " or, before that round, demote_kinds holds back (kinds " + strings.ReplaceAll(in.DemoteKinds, ",", ", ") + ")"
	}
	return fix, deferred
}

// reviewTailBot is the review file's second line and the botfixed sentence: with codex off for
// builders (codex = off or builder_codex = off) the review bot reviews, so the second line is the bot's
// and a bot's finding is logged fixed once the code no longer has it; otherwise the second line is the
// PR body's codex skip and there is no botfixed sentence.
func reviewTailBot(in ReviewTailIn) (second, botfixed string) {
	if off, _ := in.Codex.rulesCodexOff(); off != "" {
		return "when no bot review of " + in.Head + " came in time, its second is\n`no review bot review on " + in.Head + "`.",
			" Log a review bot's finding as fixed once the code it names, read at that head, no longer has what the bot raised."
	}
	return "when the PR body says codex was skipped, its second is that\n`codex skipped: <why>` line.", ""
}

// reviewTailSub is text as bash's $( ) gave it inside the heredoc: its trailing newlines dropped.
func reviewTailSub(text string) string { return strings.TrimRight(text, "\n") }

// ReviewTail is the review brief's tail, as review_brief's heredoc printed it from the triage to its end:
// fix or decline each finding, write the review, the hand-off text in.Handoff, the findings-to-fix
// steps (a wording nudge or a findings tell, then the next round) and finding_rule's text.
func ReviewTail(in ReviewTailIn) string {
	fix, deferred := reviewTailFix(in)
	second, botfixed := reviewTailBot(in)
	return strings.Join([]string{
		"Otherwise, fix or decline each finding. " + fix + " Decline the rest, each with its reason: nit for a nit, an edge case or a",
		"low-value point, wrong for a mistaken one, out-of-scope for a point only a change to a file outside",
		"the touches can fix, deferred for a real one inside the story that " + deferred + ", and, for a point declined in an earlier round, the reason it was declined with",
		"then. Rebut the declined ones in the PR, in one comment:",
		"`gh pr comment " + in.PR + " --body '<each declined finding and its reason>'`. Log each declined one now, as",
		"below; log each one to fix only once the builder has pushed, as below. A finding's round is " + strconv.Itoa(in.Round) + " on",
		"this first review, then the round `review-agent --next` prints.",
		"",
		"Then write the review with the Write tool, in one go.",
		"Its first line is `head: " + in.Head + "`; " + second + " Under a `## Findings` heading,",
		"one line per finding to fix: its reviewer (ci, or conductor for a dropped line), file:line, and the",
		"finding; with",
		"none, say so. Under a `## Handled by the review agent` heading, the same for each finding you",
		"declined, with its reason, and for each point a reviewer raised that only a change to a file",
		"outside the touches can fix, marked out of scope; with none, say so. Use no `## Declined` or",
		"`## Out of scope` heading: you have logged and rebutted those already.",
		"",
		reviewTailSub(in.Handoff),
		"",
		reviewTailFixes(in, botfixed),
		reviewTailSub(reviewRulesFinding(in.Frame)),
		"",
	}, "\n")
}

// reviewTailFixes is the findings-to-fix steps: the round file or a wording nudge, the findings tell
// and what each answer of tell means, the wait for the fix, what to log once the fix is on the PR (with
// botfixed's sentence for a review bot's finding), the wording recheck and the next round.
func reviewTailFixes(in ReviewTailIn, botfixed string) string {
	sw := reviewRulesSwarm(in.Frame)
	base := strings.TrimSuffix(in.Findings, ".md")
	roundFile, nudge := base+".round.md", base+".nudge.md"
	return strings.Join([]string{
		"With findings to fix, write it to " + roundFile + " instead, after `rm -f " + roundFile + "` (the Write tool refuses",
		"to overwrite a file this session has not read), and never to " + in.Findings + ", which would end the round as a",
		"finished review. When every finding to fix is wording (a comment, doc or error-text line that",
		"misstates the code) and each cites the one file:line it rewrites, send them as a wording nudge in",
		"place of the findings tell below: a nudge is no round, so the ladder does not move. Write " + nudge + " as",
		"above holding what " + roundFile + " holds, wait for the builder as above, run `" + sw + " tell " + in.Slug + " nudge " + nudge + "`,",
		"and from there go on as below for a findings tell, a `queued:` one included: once the nudge is",
		"sent, wait for the fix with `" + sw + " wait --stall --past <HEAD before the tell> " + in.Slug + "`, as above.",
		"Otherwise wait before you tell, so the findings go at once and count their round now:",
		"wait for the builder as above, then run `" + sw + " tell " + in.Slug + " findings " + roundFile + "`. When tell prints",
		"`queued:` (the builder took a turn meanwhile), do as above, and tell it nothing more. When tell",
		"says another step-up or a restart of it is running, wait the same way, then tell it again. When tell says the",
		"build went to the next model (a step-up), that model has the findings in its handover brief: never",
		"tell them again, and wait on it as below. When tell fails but says the findings count as delivered",
		"or as a round, herdr sent them: never tell them as findings again. When it also says to read the",
		"builder's pane, read it (`herdr agent read " + in.Agent + " --source recent-unwrapped`), and if they never",
		"arrived, send them as a nudge, which is no round: write " + nudge + " as above holding what " + roundFile,
		"holds, and run `" + sw + " tell " + in.Slug + " nudge " + nudge + "`. Then wait on it as below. When tell says " + in.Slug + " is held",
		"for the lead, that its step-up failed partway, or refuses for any other reason, stop with what it",
		"printed, as above. Once the findings are sent, wait for the fix with",
		"`" + sw + " wait --stall --past <HEAD before the tell> " + in.Slug + "`, as above. Then read the builder's reply",
		"(`herdr agent read " + in.Agent + " --source recent-unwrapped`). When `git rev-parse HEAD`",
		"is still the head you reviewed (no fix was committed), and the builder declined each finding you",
		"sent with a reason you accept, the round passes on that head, as one with nothing to fix does: log",
		"each as declined, with `--because \"<the builder's reason, one line>\"`, rebut them in the PR as above, in one comment with each finding and the builder's",
		"reason, and do the pass step above on that head, its review listing them under",
		"`## Handled by the review agent` with those reasons. When HEAD is still the same otherwise, stop with",
		"`no fix pushed: <the builder's reply, in one line>`, as above. When HEAD moved, run the green step",
		"above on it, with wait-pr --head as there: its first line names the head it waits on, so once it",
		"has run on that head the PR has it (a push that did not land ends it with `the PR's head is <X>,",
		"not <sha>`, as there). Log nothing before then: a fix in this worktree is not on the PR until the",
		"push lands. With the PR at that head, log each finding you sent from the gates on it, never from its",
		"diff: a red check or a conflict as fixed once the green step finds that head green, and a dropped line",
		"as fixed once a later round's dropped-lines check no longer prints it, as that check says." + botfixed + " Log one as",
		"declined, with the reason that fits and `--because \"<the builder's reason, one line>\"`, when the",
		"builder declined it with a reason you accept; rebut those in the PR as",
		"above, in one comment with each finding and the builder's reason. One it did neither to, or",
		"declined with a reason you do not accept, is not logged; the next round raises it again if it still",
		"holds. Once that head is green and triaged with nothing to nudge, after a wording nudge run",
		"`" + sw + " review-agent --recheck " + in.Slug + " " + in.PR + " <the head you reviewed> <each file:line " + roundFile + " cites>`, each",
		"path relative to the repo root (never under the worktree's path), which counts no round. When it prints `wording recheck passed`, it has written " + in.Findings + ", a pass of the head it",
		"names: do the pass step above from `Then hand the PR on`, with that head in place of " + in.Head + ". When it",
		"says CI has not finished or to run it again, do that. When it refuses naming `review-agent --next`",
		"(the diff changes more than those lines, say), a full round is due, and the refusal counts the",
		"round the nudge did not. Then, or after a findings tell, run",
		"`" + sw + " review-agent --next " + in.Slug + " " + in.PR + "` and do the round it prints (its gates again, and no codex):",
		"review, check the head, triage, and send its findings as above, until a round passes or you stop.",
		"",
	}, "\n")
}
