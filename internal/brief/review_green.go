package brief

import (
	"path"
	"strings"
)

// ReviewGreenInput is what the review brief's green step and end-of-review check read: bash's
// review_brief's arguments and the settings it reads for them. Nothing runs ReviewGreen yet:
// review-brief-switch moves review_brief (bin/lib/build.sh) to Go and runs it there.
type ReviewGreenInput struct {
	Home, Project string // the plugin's root and the project, for the swarm.sh prefix
	Slug, PR      string // the story and its PR's URL
	Base          string // the PR's base branch, for the dropped-lines check
	Findings      string // the review file; its nudge and not-green files sit beside it
	Head          string // the head this round reviews
	// Repo is the story's repo: line, which findings takes by name; empty is the project's own repo,
	// the project folder's base name.
	Repo                string
	Codex, BuilderCodex string // the codex and builder_codex settings (rulesCodexOff)
	EscalateLadder      string // escalate_ladder: when set, wait-pr's stepped up: line ends the step
}

// ReviewGreen is the review brief from the green step to the end-of-review check (bin/lib/build.sh's
// review_brief, from "Before you review" through the check's last line): the green step, the
// dropped-lines check (dropped_lines_rule's Go), gate as given, and the end-of-review check. follow is
// follow_moved's text for the story, which both the green step and the check end a sentence with; gate
// is the round's last gate and the round line under it, bash's ${gate} and ${cr}, with no newline at
// its end. With codex off for builders (rulesCodexOff), the check's reread is the bots' comments.
func ReviewGreen(in ReviewGreenInput, follow, gate string) string {
	rin := Input{Home: in.Home, Project: in.Project}
	return reviewGreenStep(in, follow) + "\n" +
		reviewRulesDroppedRule(rin, in.PR, in.Head, in.Base, in.Findings) + "\n" +
		gate + "\n\n" + reviewGreenEnd(in, follow)
}

// reviewGreenStep is the green step: wait for green, triage findings' notes for the story's repo,
// nudge on red, bound the step at two nudges and two red heads, then review the head or follow it.
func reviewGreenStep(in ReviewGreenInput, follow string) string {
	sw := reviewRulesSwarm(Input{Home: in.Home, Project: in.Project})
	repo := in.Repo
	if repo == "" {
		repo = path.Base(in.Project)
	}
	files := strings.TrimSuffix(in.Findings, ".md")
	nudge, round := files+".nudge.md", files+".round.md"
	number := in.PR[strings.LastIndex(in.PR, "/")+1:]
	pr, h := in.PR, in.Head
	return strings.Join([]string{
		"Before you review, wait for the PR's checks to go green. Run `" + sw + " wait-pr " + pr + "` in the",
		"background and wait for it to exit, never a loop of your own; it prints the head it waits on first.",
		"- Exit 0: the head counts green only once you have triaged what `" + sw + " findings " + repo + " " + number + "`",
		"  prints: the notes on every check run, whatever its conclusion, and the PR's open code-scanning",
		"  alerts. Nudge the builder with each real one. Rebut the rest with a reason in the PR",
		"  (`gh pr comment " + pr + " --body '<the reason>'`), unless a comment there already rebuts it: scanners",
		"  often flag a name, not a value. Never dismiss an alert.",
		"  GitHub's runner-migration notice (a runner image such as `ubuntu-latest` moving to a new",
		"  version) is not about the PR and is not a finding: never nudge, rebut or log it.",
		"- Exit 1 (a red check) or a conflict: nudge the builder, naming the red check or the base to merge in." + reviewGreenLadder(in),
		"- Its other exit 2s print why. On a timeout or no check runs, read the checks once (`gh pr checks " + pr + "`):",
		"  nudge the builder when a workflow never started, else run wait-pr again. On a gh error, run it again.",
		"To nudge the builder, first remove any earlier nudge file (`rm -f " + nudge + "`: the Write tool refuses",
		"to overwrite a file this session has not read), then write " + nudge + " with the Write tool, naming what",
		"to fix, and run `" + sw + " tell " + in.Slug + " nudge " + nudge + "` (never findings, which count as a review round).",
		"When tell prints `queued:`, the nudge goes when the builder's turn ends: do as above. After each",
		"nudge, wait for the builder's fix with `" + sw + " wait --stall --past <HEAD before the tell> " + in.Slug + "`,",
		"as above, then wait for green again on the head it pushed. A wait on a",
		"head the builder has just pushed is `" + sw + " wait-pr --head <that head, from git rev-parse HEAD> " + pr + "`:",
		"right after a push GitHub can still report the old head, which the plain wait-pr would call green.",
		"That HEAD is this worktree's commit, pushed or not: when wait-pr exits 2 with `the PR's head is",
		"<X>, not <sha>`, the PR never got the head you named (a push that did not land): never wait on",
		"<X> instead; nudge the builder naming both shas, so it pushes again, then wait for it and run",
		"wait-pr --head again on its HEAD, which a push alone does not change. The green step runs once per",
		"round: on the first head, then on the head the builder pushes after each findings tell. Each run is",
		"bounded: at most two nudges, and at most two heads that wait-pr calls red. Write the not-green",
		"file, which ends the green step, when the builder goes idle without a commit (`git rev-parse HEAD`",
		"is still the head you waited on) after a nudge that asked for a fix (after one that asked for a",
		"push, run wait-pr --head on that HEAD first, as above, and only a second miss ends the step), when",
		"wait-pr ends the same way twice, when the second red head would need a nudge, or when the head",
		"after your second nudge is not green. The not-green file is " + round + ", written",
		"with the Write tool after `rm -f " + round + "`: `head: <the head wait-pr waited on last>`, then a",
		"`## Findings` heading with one line for the builder, `wait-pr: not green: <the red check, the",
		"conflict, or what wait-pr printed last>`, then a `## Handled by the review agent` heading with",
		"`none`. Its one finding is to fix, from ci: send it to the builder as findings, as below, and log it as any finding",
		"to fix. Once a head is green and",
		"triaged with nothing to nudge, review it as below when it is " + h + ". When the builder pushed past " + h,
		"before any findings or wording nudge went to it, that head has had no review:",
		follow + "; once findings went to it, run",
		"`review-agent --next` on the green head, and once a wording nudge did, `review-agent --recheck`",
		"first, as below.",
		"",
	}, "\n")
}

// reviewGreenLadder is the green step's ladder lines, only with escalate_ladder set: a red head wait-pr
// stepped up ends the step with a head moved: stop, and a failed step-up with that line as its finding.
func reviewGreenLadder(in ReviewGreenInput) string {
	if in.EscalateLadder == "" {
		return ""
	}
	return "\n" + strings.Join([]string{
		"  When it also prints `stepped up: " + in.Slug + "`, the build's red heads handed it to the next model on the",
		"  escalation ladder, and the head it waited on is gone: send no nudge; write " + in.Findings + " with the Write tool",
		"  holding two lines, `head: <the head wait-pr waited on>` and `head moved: <that stepped up: line>`,",
		"  then stop. When it prints `step-up failed: " + in.Slug + "` instead, the builder was closed and no new one runs,",
		"  so no nudge can reach it: write " + in.Findings + " with the Write tool holding `head: <the head wait-pr waited",
		"  on>`, a `## Findings` heading with that `step-up failed:` line as its one item, and a",
		"  `## Handled by the review agent` heading with `none`, then stop.",
	}, "\n")
}

// reviewGreenEnd is the end-of-review check: HEAD still at the round's head and the worktree clean. A
// moved HEAD is followed (follow); uncommitted changes drop what the round's tests found and wait for the
// builder; a worktree clean again at the head is reviewed again, its reread codex off's word when set.
func reviewGreenEnd(in ReviewGreenInput, follow string) string {
	reread := "read the PR body and the review-bot threads"
	if off, _ := (Rules{Codex: in.Codex, BuilderCodex: in.BuilderCodex}).rulesCodexOff(); off != "" {
		reread = "read the bots' comments and threads"
	}
	h := in.Head
	return strings.Join([]string{
		"When the review is done, check that `git rev-parse HEAD` still prints " + h + " and `git status --porcelain`",
		"prints nothing. If HEAD moved, the worktree moved under you, so this review is of a head the PR no",
		"longer has: drop its findings, wait for the builder as above, and",
		follow + ".",
		"If HEAD is still " + h + " but the worktree has uncommitted changes, the PR's head has not moved: the builder",
		"is at work in it. The gates read GitHub and the PR's merges, never the worktree, so what they found",
		"for " + h + " still holds. The tests this round's line may let you run read the worktree, so drop what they",
		"found. Wait for the builder as above, then check again. If HEAD moved by then, follow it as just said.",
		"If the worktree is clean at " + h + ", review " + h + " again in this session, as the same round: " + reread,
		"again and run what this round's line has you run, then make this check again. Otherwise write " + in.Findings + " with the Write tool holding two lines,",
		"`head: " + h + "` and `head moved: <what changed>`, then stop.",
		"",
	}, "\n")
}
