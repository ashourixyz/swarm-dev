package brief

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
)

// The review brief's own rules in _rule's table. bash's finding_rule, dropped_lines_cmd and
// dropped_lines_rule (bin/lib/build.sh) each run `_rule <name> [args]`; ReviewBrief and review-agent --next read them in process.
const (
	reviewRulesFindingName      = "finding-rule"
	reviewRulesDroppedCmdName   = "dropped-lines-cmd"
	reviewRulesDroppedRuleName  = "dropped-lines-rule"
	reviewRulesDroppedArgs      = "<PR URL> <head> <base>"
	reviewRulesDroppedRuleArgs  = reviewRulesDroppedArgs + " <findings file>"
	reviewRulesDroppedCmdArity  = 3
	reviewRulesDroppedRuleArity = 4
)

func init() {
	registryAdd(reviewRulesFindingName, Rule{Frame: true, Text: func(in Input, _ []string) (string, string) {
		return reviewRulesFinding(in), ""
	}})
	registryAdd(reviewRulesDroppedCmdName, Rule{Args: reviewRulesDroppedArgs, Arity: reviewRulesDroppedCmdArity,
		Text: func(in Input, a []string) (string, string) { return reviewRulesDroppedCmd(in, a[0], a[1], a[2]), "" }})
	registryAdd(reviewRulesDroppedRuleName, Rule{Args: reviewRulesDroppedRuleArgs, Arity: reviewRulesDroppedRuleArity,
		Text: func(in Input, a []string) (string, string) {
			return reviewRulesDroppedRule(in, a[0], a[1], a[2], a[3]), ""
		}})
}

// WithFrame is r with frame's CapRound, FindingsLog, Projects and ProjectBrief set on the Input its Text
// gets: _rule (cmd/swarm/rule.go) runs it for a Frame rule with the frame's CAP_ROUND, findings log,
// CLAUDE_PROJECTS and PROJECT_BRIEF.
func (r Rule) WithFrame(frame Input) Rule {
	text := r.Text
	r.Text = func(in Input, args []string) (string, string) {
		in.CapRound, in.FindingsLog, in.Projects, in.ProjectBrief = frame.CapRound, frame.FindingsLog, frame.Projects, frame.ProjectBrief
		return text(in, args)
	}
	return r
}

// reviewRulesSwarm is the brief's swarm.sh call with the project named in front, each path quoted as
// bash's printf %q writes it.
func reviewRulesSwarm(in Input) string {
	return "SWARM_PROJECT=" + agentenv.Quote(in.Project) + " " + agentenv.Quote(in.Home+"/bin/swarm.sh")
}

// reviewRulesFinding is finding_rule's text: every fixed finding feeds the outer loop (outcomes'
// recurring block); declined ones are logged too, with their reason, and never count toward it, and so
// is one the code had already fixed when it was raised, as stale with why. A
// deferred one (held back by the round cap, from in.CapRound, or demote_kinds) that proves real is
// logged escaped, its text copied from the deferred row in in.FindingsLog, so the two rows match.
func reviewRulesFinding(in Input) string {
	sw := reviewRulesSwarm(in)
	// The log's path as bash wrote it: the project quoted, then the rest of the path after it.
	log := agentenv.Quote(in.FindingsLog)
	if rest, ok := strings.CutPrefix(in.FindingsLog, in.Project); ok {
		log = agentenv.Quote(in.Project) + rest
	}
	return strings.Join([]string{
		"Log each finding that was fixed, and each one declined (rebutted with a reason), from any directory, with:",
		"",
		"    " + sw + " log-finding --reviewer <who> --round <n> <kind> <PR URL> \"<one line>\"",
		"    " + sw + " log-finding --declined <reason> --reviewer <who> --round <n> <kind> <PR URL> \"<the finding, and why it was declined>\"",
		"",
		"A finding the code had already fixed when it was raised is logged with `--stale \"<why>\"` in place of `--declined <reason>`.",
		"",
		"<n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,",
		"the one that passes included, so a nit the passing review raised and you declined is logged under its",
		"own round. A review started again (head moved, no `## Findings` section, timed out or crashed) is",
		"no new round. <n> is 0 for a finding on a plan or a board PR.",
		"",
		"<reason> is out-of-scope when the finding is outside the story's touches and **Done when**, nit when",
		"it is real but not worth the change, wrong when it is mistaken, and deferred when the round cap held",
		"it back (from review round " + strconv.Itoa(in.CapRound) + ") or demote_kinds did (a kind it lists, before that round).",
		"<who> is the reviewer that first raised it, whoever passed it on: codex for a finding from",
		"`swarm.sh codex-review` (fallback when it printed \"reviewed by fallback\"), ci for the PR review bot's or a",
		"`swarm.sh findings` note's, conductor for a line the dropped-lines check printed (the review",
		"agent's check keeps the conductor's old value), and lead only for one from the lead's own reading.",
		"When a fix finds a defect in work that already merged, log it as `--reviewer escaped` against the",
		"PR that merged it, not the PR that fixes it.",
		"A finding declined as deferred that a later round or a fix finds real, and fixes, is logged as",
		"escaped too, against the PR it was deferred on, never as declined (an escaped row is always fixed),",
		"and its one line copied exactly from the deferred row's text, so the two rows match:",
		"`awk -F'\\t' '$3 == \"<PR URL>\" && $7 == \"deferred\" { print $4 }' " + log + "`",
		"prints that text.",
		"The kind is a short kebab-case name for the class of mistake, not this instance (vacuous-test,",
		"denylist, docs-misstate-code, fails-open); reuse one that",
		"`awk -F'\\t' 'NF < 5 || $5 == \"fixed\" || $5 == \"escaped\" { print $2 }' " + log + " 2>/dev/null | sort -u`",
		"already lists when it fits.",
		"",
	}, "\n")
}

// reviewRulesDroppedCmd is dropped_lines_cmd's text: the dropped-lines check of pr at head against base,
// with the PR's owner/repo and number taken from its URL as bash's expansions took them: past https://
// and the host, up to the last /pull/, and after the last /.
func reviewRulesDroppedCmd(in Input, pr, head, base string) string {
	path := strings.TrimPrefix(pr, "https://")
	if _, rest, ok := strings.Cut(path, "/"); ok {
		path = rest
	}
	if i := strings.LastIndex(path, "/pull/"); i >= 0 {
		path = path[:i]
	}
	number := pr[strings.LastIndex(pr, "/")+1:]
	return reviewRulesSwarm(in) + " dropped-lines " + path + " " + number + " " + head + " " + base
}

// reviewRulesDroppedRule is dropped_lines_rule's text: the review agent's check, after the green step,
// that the PR's own merges dropped no base line, each round on that round's head (round 1's is head;
// review-agent --next prints the command on its own), run in the background: its gh read, fetch and git calls
// can outlast a foreground Bash call. The _dropped-lines check counts the head's copies of each line a
// merge dropped, so a line a later commit put back no longer prints. Each line of an exit 1 is a finding
// to fix that round, restored by the builder in a commit of its own, and logged as finding_rule says
// with the kind dropped-lines once a later round no longer prints it. A run killed or ending other than
// 0 or 1 is an exit 2 (cannot check), run once more; a second goes to the builder as a nudge and stops
// the round with no pass, the line under findings' head: line. An exit 2 whose line starts as
// internal/merge's droppedStackWait is a wait for the stacked PRs to merge: the round stops at once, with
// no second run and no nudge, on the held: line conductStopReview has the conductor wait on.
func reviewRulesDroppedRule(in Input, pr, head, base, findings string) string {
	return strings.Join([]string{
		"Once the head is green, check that the PR's own merges dropped no line of the base: run",
		"`" + reviewRulesDroppedCmd(in, pr, head, base) + "` on this first round, and after each",
		"`review-agent --next` the command it prints, on the head it names. Run it in the background (Bash",
		"run_in_background) and wait for it to exit: its reads of GitHub and git can outlast a foreground Bash",
		"call. A run that is killed, or that exits with anything but 0 or 1, counts as exit 2.",
		"Exit 0: no base line is missing at that head: nothing was dropped, or each dropped line is back.",
		"Exit 1: each line it printed (`<sha7> <file>: <text>`) is a base line one of the PR's own merge",
		"commits dropped and the head it ran on has not put back: the check counts that head's copies of",
		"the line, so a line the builder restored no longer prints. Each line it printed is a regression this",
		"PR brings in, and a finding to fix this round, whatever else the round finds and whatever its round:",
		"list it under `## Findings`, from conductor, and send it to the builder with the round's findings,",
		"telling it to restore the line in a commit of its own (never by rewriting the merge). Once a later",
		"round's run no longer prints it, log it as below:",
		"`" + reviewRulesSwarm(in) + " log-finding --reviewer conductor --round <n> dropped-lines " + pr + " \"<the first line it printed>\"`.",
		"When the builder declines it, saying in the PR that the drop is meant, and you accept that, log it",
		"declined as below, and name the drop and the builder's answer in your reply on the pass, so whoever",
		"merges sees it first.",
		"Exit 2 with a line that starts `stacked parent open: `: the PR merged in the branch of a PR it is",
		"stacked on, which that line says has not merged, and the merge cannot be checked until it does. That",
		"is a wait, not a failure: do not run it again, and nudge no builder. Stop as above:",
		findings + " holds `head: <the round's head>`, then `stopped: held: <slug> waits for <parents> to merge`,",
		"<parents> the URL of each PR that line says has not merged.",
		"Any other exit 2: it could not check. Run it once more first: a GitHub or fetch error, or a PR head GitHub has",
		"not updated yet, can clear on a second run. A second exit 2 means the round cannot pass. Nudge the",
		"builder with its last line as the green step says, without waiting on the builder, then stop as above:",
		findings + " holds `head: <the round's head>`, then `dropped-lines unchecked: <its last line>`, then",
		"`stopped: dropped-lines could not check <the round's head>`.",
		"",
	}, "\n")
}
