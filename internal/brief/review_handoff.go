package brief

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

// HandoffArgs is what Handoff's text names: the story, its PR, the findings file and the head the round
// reviewed, and what the review brief works out once for all its parts.
type HandoffArgs struct {
	Slug, PR, Findings, Head string
	Swarm                    string // the brief's swarm.sh call, the project named in front, each path quoted
	Conductor                string // the conductor the agent tells when it stops (bash's story_conductor)
	Follow                   string // how the brief follows a moved head (FollowMoved's text for Slug, PR and Swarm)
	Merge                    string // the merge setting: agent, or any other value for the user's merge
	CIMinutes, BaseRounds    int    // MERGE_CI_SECONDS in whole minutes, and MERGE_BASE_ROUNDS
}

// Handoff is the review brief's pass step, once bash's review_handoff (bin/lib/build.sh), byte for byte. A
// round with nothing to fix writes its review file first: a wait on the agent ends on it, and once the
// PR merges, the merge's reconcile retires the agent and removes its worktree. It then closes the
// story's red runs (_red-runs) before review can tell the conductor the story is done, marks the draft
// ready (_pr-ready), puts the story in review pinned to Head, and, under merge = agent or when grants
// names merge, merges that head pinned with merge --head; otherwise the review is the handoff to the
// user. A head review refuses as moved is followed in the same session (Follow), the pass moved aside
// first, each path quoted for the shell. A head merge refuses as moved becomes a head moved: file and a
// stop note to the conductor. base merge unchecked: moves the pass aside and runs review-agent --next,
// nudging the builder only on its refusal. A base merged in whose CI goes red or conflicts has the agent
// nudge the builder with stacktext's BaseMergePush line, and stop. merge's held: refusal ends the round
// as passed: no stop note, but a passed on note to the conductor. Any other refusal sends the conductor
// the stop note. A command GitHub's spent budget stopped is run again after a wait (review.LimitedStep), with no
// stop note.
func Handoff(a HandoffArgs) string {
	base := strings.TrimSuffix(a.Findings, ".md")
	nudge, stop, held := base+".nudge.md", base+".stop.md", base+".held.md"
	aside := "mv " + agentenv.Quote(a.Findings) + " " + agentenv.Quote(a.Findings+".prev")
	next := reviewHandoffNext(a)
	return strings.Join([]string{
		"A round with nothing to fix is a pass, of " + a.Head + ", the head on " + a.Findings + "'s `head:` line. Write the review to",
		a.Findings + " first: a wait on you ends on it, and once the PR merges, the merge's reconcile retires you",
		"and removes this worktree, so a file written after would never come. Next, before you hand the PR",
		"on, run `" + a.Swarm + " _red-runs " + a.Slug + " " + a.PR + "`. It closes each open red run of the story (a PR from a",
		"`story/" + a.Slug + "-red` branch, or one " + a.PR + "'s body links on a line that says red run), with a comment naming",
		a.PR + ". A red run it cannot close, it records for the conductor's report and prints as `not closed:`:",
		"put that line in your reply, and go on whatever it exits. It runs before review, since review can",
		"tell the conductor its last story is done, and a record made after the conductor's report misses it.",
		review.LimitedStep(a.Swarm),
		"Then hand the PR on. The builder opened it as a draft, which nobody can merge, so first run",
		"`" + a.Swarm + " _pr-ready " + a.Slug + " " + a.PR + "`. It marks the PR ready for review when " + a.Findings + " is a pass of the PR's head and the PR",
		"is a draft, and leaves a PR that is not a draft as it is. When it exits 5 (`not marked ready:`, as",
		"the PR's head is not " + a.Head + "), go on: review below refuses that head as moved, or takes it as adding only",
		"merges of the base to " + a.Head + ". When review takes it, run `" + a.Swarm + " _pr-ready " + a.Slug + " " + a.PR + "` once more at once, as",
		"review has recorded that head, and act on it as here. When it exits 1 (`not",
		"marked ready:`, as " + a.Findings + " is missing or no pass, the PR is not open, or a review bot's thread on it",
		"is unresolved or its threads cannot be read), hand nothing on: send the",
		"conductor the stop note, as for any other refusal below, naming that line, and stop. When it fails",
		"(exit 3), run it once more; a second failure goes on too, and your reply says the PR is still a",
		"draft. Then run `" + a.Swarm + " review " + a.Slug + " --head " + a.Head + " " + a.PR + "`,",
		"which puts the story in review. " + next,
		"When review refuses because the PR's head is no longer " + a.Head + " (a push since your review), that head has",
		"had no review, and the story is not in review. First move your pass of " + a.Head + " aside, with",
		"`" + aside + "`, so no review file is there while you follow: a wait on you, or a review agent's",
		"start, would read it as a finished review. Then write no review file for the new head yet, and",
		a.Follow + ".",
		"When merge refuses because the PR's head is no longer " + a.Head + ", review had already put the story in",
		"review, and you do not review that head in this session. Write " + a.Findings + " again with the Write tool,",
		"holding two lines, `head: " + a.Head + "` and",
		"`head moved: <the head merge named>`, then send the conductor the stop note, as below,",
		"naming that `head moved:` line, and stop: the conductor starts a new review agent on the new head on",
		"that note (the lead does when no conductor runs). Your reply's first line says `" + a.Slug + " is in review on",
		"<the new head>, which nobody reviewed`.",
		"When merge refuses with `base merge unchecked:`, GitHub merged the base into the PR's branch, but",
		"merge could not check that new head, so it merged nothing. Move your pass of " + a.Head + " aside with",
		"`" + aside + "`, then run `" + a.Swarm + " review-agent --next " + a.Slug + " " + a.PR + "` at once, with no nudge first: it",
		"fast-forwards a clean worktree that is behind a head adding only merges, so it needs no builder open.",
		"When it prints a round, run the green step above on the new head, waiting with `" + a.Swarm + " wait-pr --head",
		"<that head, from git rev-parse HEAD> " + a.PR + "`, and do that round in this session, as following a moved",
		"head says above. Nudge the builder only when it refuses because the worktree has uncommitted changes",
		"or is not at the PR's head: nudge it (" + nudge + ", then `" + a.Swarm + " tell " + a.Slug + " nudge " + nudge + "`) to pull its branch",
		"(`git pull --ff-only origin story/" + a.Slug + "`) and change nothing else, then review the new head in this",
		"session: " + a.Follow + ". When that tell refuses with `could not reach`, no builder",
		"is open to pull: send the conductor the stop note, as for any other refusal below, naming both",
		"refusals, and stop. When --next refuses any other way, stop with what it printed, as above.",
		"When merge prints `base merged: <PR URL> is now ...`, GitHub merged the base into the PR's branch:",
		"that head needs no new review, and merge goes on to wait for its CI and merge it, so leave it running",
		"until it exits. When it prints `already merged:`, the PR merged elsewhere while it waited,",
		"and merge reconciled the board. When it refuses with `base merged, red:` or `base merged, conflict:`,",
		"or with a line that ends `merge origin/<base> in, push, and merge the new head`, it merged nothing:",
		"nudge the builder as the green step says (" + nudge + ", then `" + a.Swarm + " tell " + a.Slug + " nudge " + nudge + "`), naming the red",
		"check or the base to merge in, re-run the tests and push, and telling it to pull its branch first",
		"(`git pull --ff-only origin story/" + a.Slug + "`): the PR's head may be GitHub's merge commit, which its",
		"worktree does not have. Then send the conductor the stop note, as for any other refusal below,",
		"naming that line, and stop: the head the builder pushes gets a new review agent from the conductor",
		"once watch reports its checks finished. A nudge to merge the base in carries this line as it stands,",
		"the base named in place of <base>: " + stacktext.BaseMergePush("<base>") + " When it refuses with a line that ends `merge brings <base>",
		"in itself, with no merge-in from the builder: run merge --head <sha> <PR URL> again`, GitHub did not",
		"merge the base in and nothing is known to conflict: nudge nobody, and run `" + a.Swarm + " merge --head <sha> " + a.PR + "`,",
		"with the <sha> it names, once more, in the background as before. A second such refusal is one of the",
		"other refusals below. A `base merged, head moved:` refusal is a moved",
		"head, as for merge's above. Any other `base merged, <cause>:` refusal is one of the other refusals below.",
		"When merge refuses with `the head <sha> is not green` after `_pr-ready` marked the PR ready, a",
		"workflow that runs when a PR is marked ready may have started again on the head `_pr-ready` named:",
		"run `" + a.Swarm + " wait-pr --head <that head> " + a.PR + "` in the background, and when it exits 0, run the merge once more. When it",
		"refuses with `marked ready for review:` (the PR was still a draft, and merge marked it), run the",
		"wait-pr command that line names, on the head it names (a head merge took as adding only merges of",
		"the base), the same way, then the merge once more. Any other exit, or a second such refusal, is one",
		"of the other refusals below.",
		"When merge refuses with `held:`, the user merges the PR: the review is the handoff, and your round",
		"ends as passed, so write no stop note (one reads as a review that stopped before a pass). Tell the",
		"conductor, so it closes the builder: write " + held + " with the Write tool holding one line,",
		"`review-" + a.Slug + " passed on " + a.Head + ": <that held: line>`, and run `" + a.Swarm + " tell " + a.Conductor + " note " + held + "`.",
		"Once the last of these commands has exited, run nothing more in this worktree (a merge removes it):",
		"reply with " + a.Findings + ", what the last command printed, and the PR body's `codex skipped: <why>` line when",
		"it has one, then stop. On any other refusal or failure (a merge `dequeued` or `unconfirmed`, CI on the base red",
		"or timed out after the merge, a story held until its parents merge, a story with a PR you did not",
		"review), first send the conductor the stop note, leaving " + a.Findings + " as it is: after `rm -f " + stop + "`, write",
		stop + " with the Write tool holding one line, `review-" + a.Slug + " stopped on <the PR's head>: <the line that",
		"command printed>`, and run `" + a.Swarm + " tell " + a.Conductor + " note " + stop + "`. Then reply the same way. When that tell",
		"fails (no conductor runs for the story), your reply's first line says so: the lead takes it.",
		"",
	}, "\n")
}

// reviewHandoffNext is the pass step's sentence after review: under merge = agent the merge, otherwise
// grants first, and the merge only when it names merge.
func reviewHandoffNext(a HandoffArgs) string {
	ci := strconv.Itoa(a.CIMinutes)
	merge := "when `_pr-ready` printed `marked ready for review: " + a.PR + " at <head>` above, first run `" + a.Swarm +
		" wait-pr --head <that head> " + a.PR + "` in the background and wait for it to exit: a workflow that runs when a PR is" +
		" marked ready may have started again on it, and only exit 0 goes on to the merge, any other exit being one of the other" +
		" refusals below. Then run `" + a.Swarm + " merge --head " + a.Head + " " + a.PR + "` in the background (Bash" +
		" run_in_background) and wait for it to exit. When the base gained code since " + a.Head + "'s CI ran, it first has" +
		" GitHub merge the base into the PR's branch and waits up to " + ci + " minutes for that new head's CI, " +
		strconv.Itoa(a.BaseRounds) + " rounds at most; after the merge it waits up to " + ci + " minutes for CI on the base," +
		" then reconciles. It merges only that head, or the head it made by merging the base in, by the literal PR number" +
		" with `--match-head-commit`, once every check on it has passed."
	if a.Merge == conductMergeAgent {
		return "Then merge the PR: " + merge
	}
	return "Then run `" + a.Swarm + " grants " + a.PR + "`. When a line it prints is `merge`, the agreed HLD over the PR" +
		" grants merge: " + merge + " When it exits 0 with no `merge` line, the review is the handoff: the PR waits on the" +
		" user's merge, so merge nothing. When it prints a `held:` line, put that line in your reply: it is the reason the PR" +
		" waits on the user's merge. When it fails, run it once more; a second failure hands the PR to the user too, and your" +
		" reply says grants failed."
}

// StackNote is the review brief's stack note, once bash's review_stack_note: for a story stacked on parents (internal/
// stacked's Parents in its on mode, as the caller reads them), that their branches are in its diff
// against origin/<base> but their code is not its own. It is "" when parents is "", as bash printed
// nothing then. The parents are split as bash's `${parents//,/ }` was, on commas and whitespace.
func StackNote(parents, base string) string {
	if parents == "" {
		return ""
	}
	var branches []string
	for _, p := range strings.Fields(strings.ReplaceAll(parents, ",", " ")) {
		branches = append(branches, "origin/story/"+p)
	}
	return "\nThis story is stacked on " + parents + ": their branches (" + strings.Join(branches, ", ") +
		") are in its diff against origin/" + base + ", but their code is not this story's. Leave it out of everything" +
		" you write: it is neither a finding nor out of scope.\n"
}
