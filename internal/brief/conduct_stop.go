package brief

import "strings"

// The conductor's stop and review rules in _rule's table. bash's stop_rule, fix_running, base_stop and
// review_rule (bin/lib/build.sh) each run `_rule <name> [args]`; ConductBrief (conduct.go) reads them in
// process.
const (
	conductStopRuleName   = "stop-rule"
	conductStopFixName    = "fix-running"
	conductStopBaseName   = "base-stop"
	conductStopReviewName = "review-rule"
)

// conductStopFixRunning is fix_running's text: a fix-main story an epic conductor started has no epic,
// yet the conductor built it, so until its PR merges the epic's stop and report rules count it as running.
const conductStopFixRunning = "(a fix-main story you started counts as running until its PR merges)"

// conductStopBase is base_stop's text: the broken base a conductor stops on under merge = agent. A red
// one has a fix-main story to build.
const conductStopBase = "CI on the base timed out, or is red with no `fix-main:` line"

func init() {
	registryAdd(conductStopRuleName, Rule{Args: "<epic|backlog> <merge>", Arity: 2, Text: func(_ Input, args []string) (string, string) {
		return conductStopRule(args[0], args[1]), ""
	}})
	registryAdd(conductStopFixName, Rule{Text: func(Input, []string) (string, string) { return conductStopFixRunning, "" }})
	registryAdd(conductStopBaseName, Rule{Text: func(Input, []string) (string, string) { return conductStopBase, "" }})
	registryAdd(conductStopReviewName, Rule{Text: func(in Input, _ []string) (string, string) {
		return conductStopReview(in.Home), ""
	}})
}

// conductStopRule is stop_rule's text for <epic> (backlog for the backlog conductor) under the merge
// setting <merge>: a conductor stops only once no agent work is left in its scope (what agent_work_left
// counts), which the finish: line on a merge or handover note says (conductor_note). It then closes the
// review agents it left and writes its report. A story blocked only on the lead's work (held for the
// lead) holds nothing: it is listed for the user. With merge = agent a broken base stops it too.
func conductStopRule(epic, merge string) string {
	scope, fin := "of this epic", "epic "+epic
	if epic == "backlog" {
		scope, fin = "with no `epic:`", "the backlog"
	}
	text := "Never write your report while agent work is left: a story " + scope + " of a kind an agent builds that is ready (to start, building, or with its PR open and not yet in review), blocked on work an agent builds (not blocked by hand, and not blocked only on a story reconcile reopened), or in review with its review agent still to merge it (not one `swarm.sh merge` has held for the user or the lead since), or kept by a close with one PR and still to be reviewed " + conductStopFixRunning + "." +
		" A merge or handover note that ends `finish: " + fin + " has no agent work left` says none is: on it, close each `review-<slug>` of yours that `herdr agent list` still lists as idle, with `swarm.sh close review-<slug>` (leave a working one: it is still handing its PR on, and reconcile or tidy closes it), then write your report." +
		" With no such note, write it only once you find none left by the same rule." +
		" A story another rule here has you list in your report for the lead (a build that died, a `not held:` line, a PR closed unmerged, a story in review with several PRs, kept or not) is not agent work either." +
		" A story blocked only on a `kind: lead` story, a hand step, a story reconcile reopened after its PR closed unmerged, or stories that themselves wait on the lead that way (or in a depends_on cycle) waits on the user, not on you: list it in your report under Waits on the user; it holds nothing up."
	if merge == "agent" {
		text += " The one exception: stop and report at once when " + conductStopBase + "."
	}
	return text + "\n"
}

// conductStopReview is review_rule's text, with home the plugin's root: who reviews a story's PR. Its
// own review agent (review-agent's start, ReviewBrief) waits for green, triages, reviews each head, tells the
// builder its findings, logs them, and merges the PR or hands it to the user. The conductor starts it on
// watch's opened line (or a queued: line, or for a kept: story with one PR; a story in review with
// several PRs, kept or not, is the lead's, as next's review-agent rule (internal/next's ReviewAgentOwns)
// counts it), and again on each new head's checks-finished line, which review-agent refuses while the
// last one still reviews or once the head has passed; it is never in the loop otherwise: two in it would
// send findings and count rounds twice. On watch's base-green line it has each listed PR's review
// agent run its merge again. A review agent's stop note hands the story back: on head moved:
// it starts a new one, on review's held: it waits for the parent's merge, and on the rest it acts as on
// its own wait on the builder. A refused merge nobody else acts on (run merge again, unconfirmed, a base
// red or timed out after it) goes to the lead at once, as a to-lead note (conductNotes gives its path),
// and in the report. Its passed on note, a pass swarm.sh merge held for the user, is acted on
// as a stop note's held: line is. A second worktree refusal on one head with no base-merged line has the
// builder pull the PR's head (a worktree at another commit) or commit, push or set aside its changes. A
// PR review-agent refuses as in another repo than the worktree (reviewagent's AtHead) goes in the report as
// not reviewed.
func conductStopReview(home string) string {
	return strings.Join([]string{
		"A story is reviewed only by its review agent, review-<slug>, which you start and then leave alone.",
		"When `swarm.sh watch` prints `<repo> #<n> story/<slug> opened`, a PR of yours has opened: start",
		"its review agent once, at once, with `" + home + "/bin/swarm.sh review-agent <slug> <PR URL>`. It returns at once.",
		"Start one for every PR that opens, with no cap, and never hold one back for other PRs or reviews.",
		"When `swarm.sh watch` prints, or the lead sends you, `queued: <repo> #<n> <branch> green <m>m",
		"with no review on <sha>`, that head has had no review: start its review agent then, the same way.",
		"When `swarm.sh watch` prints `<repo> #<n> story/<slug> checks finished on <sha>` for a PR of",
		"yours, start its review agent again the same way: the one before may have stopped on an older head",
		"(a push it did not review, a base merged in, a nudge to the builder after a failed merge). While it",
		"still reviews, review-agent refuses and nothing starts; the stop note below starts it once that one",
		"stops. When review-agent refuses because its findings file is a pass of that head and the story is no",
		"longer ready, the review passed and its hand-off has the PR: start nothing for that head.",
		"When `swarm.sh watch` prints `base-green: <repo> <base> takes merges again: <slug> (swarm.sh merge",
		"<PR URL>), ...`, each PR it lists passed its review, and `swarm.sh merge` refused it only because the",
		"base was red or a fix-main story was open. That is over. At once, for each one, write a file with the",
		"Write tool that says so and tells the review agent to run its merge of <PR URL> again, and send it with",
		"`swarm.sh tell review-<slug> nudge <file>`, with no wait first: a busy one gets it when its turn ends.",
		"Run no merge yourself, and start no review agent: the head has passed. The line comes once for each",
		"refusal, so act on every PR it lists. Before it comes, nudge nobody over a merge refused with",
		"`<base> is red at <sha>` or `fix-main-<sha> is open`.",
		"A story `swarm.sh status` lists as `kept:` (a close kept its PR unreviewed) gets one the same",
		"way: first make sure its builder is open, since the review agent sends it the findings (with none,",
		"start one in its worktree as the Stacked rule says for `(no builder)`, with a brief that names the",
		"story and its PR), then start the review agent on the line's PR. A story in review with more than",
		"one PR is the lead's, kept or not: list it in your report.",
		"When review-agent refuses a PR because it is in another repo than the story's worktree, no review",
		"agent can review it: start nothing for it, and name it in your report as not reviewed. swarm.sh has",
		"recorded it, and the copy of your report the lead's drive keeps names it too.",
		"When review-agent refuses because review-<slug> is",
		"still reviewing, that agent has the PR: start nothing. When it refuses because the story's worktree",
		"is not at the PR's head or has uncommitted changes, the builder is still at work: whatever the",
		"refusal says to do next, start it again once `swarm.sh wait <slug>` on that builder returns, or",
		"on `swarm.sh watch`'s next line for that PR, whichever comes first. When the refusal says the PR's",
		"head is GitHub's merge of the base (events.tsv's `base-merged <sha>`), start nothing for that head:",
		"the review agent merging the PR waits on it itself. If it refuses so again on the same head with the",
		"builder idle and no such line, nudge the builder once, with a file telling it, when the refusal says",
		"its worktree is at another commit (behind the PR), to pull the PR's head",
		"(`git pull --ff-only origin story/<slug>`), or, when it says the worktree has uncommitted changes, to",
		"commit and push them, or discard each by copying its file aside, as",
		"`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, and start",
		"the review agent again once the next `swarm.sh wait <slug>` on it returns.",
		"The review agent waits for the PR's checks, triages them, reviews each head, sends its findings to",
		"the builder, logs them, and merges the PR or hands it to the user. Never wait on a PR or a review",
		"agent (but the one wait the stop note below names), read a review file, triage, tell a builder findings, log a finding, close a review agent or",
		"merge a story's PR: each is the review agent's, and doing it as well would send findings twice and",
		"count a round twice. The one close that is yours is the stop rule's, of an idle review agent on a",
		"`finish:` line.",
		"A note that says `review-<slug> passed on <sha>: held: ...` is a pass `swarm.sh merge` held",
		"for the user: act on that `held:` line as on a stop note's (below).",
		"A note in your inbox that says `review-<slug> stopped on <sha>: <why>` is a review agent that",
		"stopped before a pass, and the story is yours again. A why that starts `head moved:` names a head",
		"that review agent never reviewed: start the review agent again on the PR at once, as above (on",
		"review-agent's refusals, do as above; one that says review-<slug> is still working is that agent",
		"ending the turn that sent the note: start it again once `swarm.sh wait review-<slug>` returns,",
		"in the background, the one wait on a review agent you run). A why that holds `held: <slug> waits",
		"for <p> to merge` (swarm.sh review's refusal, which it prints after `swarm: `) is a stacked story",
		"`swarm.sh review` held until its parents merge: nudge no",
		"builder and start no review agent; once <p> merges, the Stacked rule above has its builder merge it",
		"in, and that new head gets its review agent then. Otherwise act on <why> as on your own wait on that builder:",
		"a stalled or stuck builder by the give-up and stuck rules above. When the builder is idle and pushed",
		"nothing (`no fix pushed`, or a red head left as it was), nudge it once, with a file naming the stop",
		"line, as `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background",
		"(the clash rule above says how that form sends). Once that tell has gone, start the review agent",
		"again when the next `swarm.sh wait <slug>` on the builder returns. A note whose why is the merge's",
		"comes after the review passed: for a `dequeued` merge, nudge the builder with a file naming the",
		"failing checks, telling it to merge origin/<base> in, fix them and push, since the queue ran them on the",
		"PR with the base merged in and the PR's own CI did not, in the same form,",
		"`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, and its",
		"new head gets a new review agent as above; for `base merged, red:`, `base merged, conflict:` or a",
		"moved base that ends `merge origin/<base> in, push, and merge the new head`, the review agent has",
		"nudged the builder already, so wait on it and start the review agent again on the head it pushes; one",
		"that ends `run merge --head <sha> <PR URL> again` the review agent has run twice, so it goes to the",
		"lead at once, as below; for a `held:` line of `swarm.sh merge` (`costs money`, or one that",
		"ends `the user merges it`), the user merges the PR, maybe days later, so close its builder with a",
		"bare `swarm.sh close <slug>`, which counts nothing for a story in review, and list the PR under",
		"Waits on the user; an `unconfirmed` merge or a base red or timed out after it goes to the lead at",
		"once too. For each of these three, write the lead a to-lead note (its path is below) with topic",
		"`merge-<slug>` and the refusal, <why>, as its first line, and still name it in your report for the",
		"lead. A second stop of the story for the same reason, a story held for the lead or a failed",
		"step-up goes in your report for the lead. A refused tell goes to the lead at once too: write a",
		"to-lead note with topic `tell-<slug>` and the refusal as its first line, and still name it in",
		"your report for the lead.",
	}, "\n") + "\n"
}
