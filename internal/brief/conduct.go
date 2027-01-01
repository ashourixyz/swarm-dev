package brief

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/redscan"
)

// This file is the conductor's brief, bash's conduct_brief (bin/lib/build.sh), with conduct_story_mode,
// conduct_backlog_mode, board_pr_merge_rule and max_load_rule, whose one caller it was. Each line of
// the bash's heredocs is one string here, as in conduct_rules.go. The conduct entry
// (cmd/swarm/conduct.go) calls ConductBrief in process, and `_rule conduct-brief <epic|backlog> <inbox>`
// prints it, the inbox being conductor_inbox of the conductor's agent name.
const conductName = "conduct-brief"

// The settings the brief reads beyond its rules', by their config keys.
const (
	conductGoalKey     = "goal"
	conductAfterKey    = "escalate_after"
	conductLadderKey   = "escalate_ladder"
	conductMaxLoadKey  = "max_load"
	conductFindingsKey = "step_up_findings"
)

func init() {
	registryAdd(conductName, Rule{Args: "<epic|backlog> <inbox>", Arity: 2, Frame: true, Text: func(in Input, args []string) (string, string) {
		return ConductBrief(in, args[0], args[1])
	}})
}

// conductSub is s as a bash $( ) holds it: every trailing newline cut.
func conductSub(s string) string { return strings.TrimRight(s, "\n") }

// ConductBrief is conduct_brief <epic>|backlog: the brief a conductor gets, for one epic from a fresh
// session (so its context holds only that epic), or with backlog the backlog conductor's, for the
// ready stories with no epic. inbox is its inbox without the .md. It has the guard's forms (GuardRule),
// as every brief does. warn is what ProjectRules said on stderr.
func ConductBrief(in Input, epic, inbox string) (text, warn string) {
	var b strings.Builder
	watch, scope := "swarm.sh watch --epic "+epic, "Stay inside this epic: start no story outside it, and leave the HLD and other epics alone."
	if epic == conductMergeBacklogArg {
		watch, scope = "swarm.sh watch --backlog", "Start only stories with no `epic:`, and leave every epic and its stories alone."
		b.WriteString(conductRulesLines(
			"You are the backlog conductor: you build the ready stories on the board with no `epic:`. Read",
			"AGENTS.md (and STATUS.md if there is one), "+in.Home+"/docs/method.md and "+in.Home+"/docs/reference-building.md § Building first.",
			""))
		b.WriteString(conductBacklogMode(in))
	} else {
		b.WriteString(conductRulesLines(
			"You are the conductor for the epic "+in.Board+"/epics/"+epic+".md. Read AGENTS.md (and STATUS.md if there",
			"is one), "+in.Home+"/docs/method.md, "+in.Home+"/docs/reference-building.md § Building and the epic first.",
			""))
		b.WriteString(conductStoryMode(in, epic))
	}
	b.WriteString(conductStarts(in, epic, scope, watch))
	b.WriteString(conductNotes(in, epic, inbox))
	b.WriteString(conductLadder(in))
	if sign := conductSub(Rules{SignCommits: in.Setting(sharedSignKey)}.SignRule()); sign != "" {
		b.WriteString("\n" + sign + "\n")
	}
	rules, warn := ProjectRules(in.Store, in.Home, in.Project, in.ProjectBrief)
	if rules = conductSub(rules); rules != "" {
		b.WriteString("\nswarm-dev's rules and the project's, which every builder also gets:\n\n" + rules + "\n")
	}
	b.WriteString(conductRulesLines("",
		"Your last act, after everything else, and only once no agent work is left (the stop rule above): write",
		"your report (what merged, what is left, what waits on the user, each lead-blocked story among it) to",
		in.Project+"/.swarm/conduct-"+epic+".report.md, then reply with the same. The lead treats that file",
		"as the only sign you have finished, and collects you on it: a report written while a review agent of",
		"yours still owns a PR leaves that PR with nobody to act on its escalations. Being idle while you wait",
		"on your own background work is no sign either."))
	return b.String(), warn
}

// conductStarts is the brief's scope, guard, board PR, strict start, unreachable-agent and deferral
// paragraphs, after a blank line.
func conductStarts(in Input, epic, scope, watch string) string {
	return conductRulesLines("",
		scope+" A",
		"story whose `kind` is set and is not code, docs or chore (a `lead` story: real cloud, credentials, a human step) is not yours to run; list it",
		"for the user, unless it has `escalated_from:`: that one is the lead's, as above. "+conductSub(conductStopRule(epic, in.Setting(conductMergeKey))),
		"",
		GuardRule("`"+watch+"` and `swarm.sh wait <slug>`"),
		"",
		"When the board is in the project's repo, make a scope or body edit to a story in a board PR",
		"(`swarm.sh board-pr`), as the lead does, never in the main checkout. "+conductBoardPRMerge(in)+" A builder",
		"starts from origin's base, so it reads the old story text until that PR merges: do not start, or",
		"start again, a story whose edit is still in a board PR.",
		"",
		"Start every story, a retry too, with `swarm.sh story --strict <slug>`. It refuses when an open story",
		"of another epic (in review, or with its builder open) touches the same part (or one that starts with it) of a",
		"file, or both name the bare file. On a refusal",
		"that says the named story `is open`, start yours in a later wave, after the named story merges."+conductMergeCostsWait(in)+" On",
		"one that says it `cannot tell` (herdr could not list its agents, or the board's touches could not",
		"be read), nothing is known to be open: retry the story in a later wave."+conductMaxLoad(in)+conductLogin+" Without --strict, story only",
		"warns and starts it as the epic says.",
		"",
		"A `could not reach <name>:` refusal from `swarm.sh tell` is final: the agent has no pane, or its",
		"session has ended, and the refusal names who acts on it. List the story under no agent in your report",
		"and never tell it again.",
		"",
		"A finding a review agent declined as `deferred` (held back by the round cap, from review round",
		strconv.Itoa(in.CapRound)+", or by demote_kinds before it) that a",
		"later fix proves real is logged as escaped by the lead, against the PR it was deferred on, its text",
		"copied exactly from the deferred row: name both in your report, and log nothing yourself.",
	)
}

// conductNotes is the brief's inbox rule (the lead's notes, read after each wait and before the report)
// and how the conductor reaches the lead: a to-lead file `wait --lead` prints the first line of.
func conductNotes(in Input, epic, inbox string) string {
	return conductRulesLines("",
		"The lead may leave you notes while you work, in "+inbox+".md. After each",
		"`swarm.sh wait` or `swarm.sh watch` returns: if "+inbox+".reading.md is there (a read",
		"cut off before its delete), read it, act on it and delete it first. Then, if the inbox exists, `mv`",
		"it to "+inbox+".reading.md (atomic, so a note the lead adds meanwhile starts a new file),",
		"read the moved copy, act on it, and delete it. Do this before that wait's `swarm.sh unblock --startable`",
		"run (above), so one run starts what the notes made ready too. Do all this once more just before you",
		"write your report, so a note left after your last wait is not lost. If that last pass read a note,",
		"then "+conductMergeStartable(epic)+" If that starts a builder, do not write the report: go back to waiting.",
		"",
		"To reach the lead between reports, write "+in.Project+"/.swarm/inbox/to-lead-"+epic+"-<topic>.md with",
		"what you need in its first line: the lead's `swarm.sh wait --lead` prints that line, and the lead",
		"reads the file and deletes it.",
	)
}

// conductLadder is, with escalate_ladder set, the paragraph on the step-ups swarm.sh makes itself, after
// a blank line: on a findings round of step_up_findings and on redscan's count of red heads. Nothing
// with the ladder off.
func conductLadder(in Input) string {
	ladder := in.Setting(conductLadderKey)
	if ladder == "" {
		return ""
	}
	return conductRulesLines("",
		"swarm.sh steps a build up the escalation ladder ("+ladder+") itself when its builder",
		"stops with no PR (close), stalls (`wait --stall`), is sent findings round "+in.Setting(conductFindingsKey)+" of its build",
		"(tell), or its PR's checks go red on "+strconv.Itoa(redscan.RedHeads)+" heads of its build (`watch --epic` or",
		"`--backlog`, or the review agent's `wait-pr` from its own pane). That command then prints",
		"`stepped up: <slug>` (wait prints it in place of `stalled:`): the next model carries on in the",
		"same worktree and branch. Do not close, retry or tell that story for it; wait on its builder again.",
		"A review agent whose `wait-pr` steps the build up stops there; the head the new builder pushes",
		"gets a new one on the `checks finished` line `swarm.sh watch` prints for it, as the review rule says. A",
		"`step-up failed: <slug>` line means the step-up stopped after closing the builder. Leave that",
		"story alone: `wait --lead` tells the lead, so it does not go in your report.",
	)
}

// conductBoardPRMerge is board_pr_merge_rule: who lands a conductor's board PR, the conductor with
// merge = agent, the user with merge = human. A story-scope edit, a hold or a finish PR gets no
// codex-review under either.
func conductBoardPRMerge(in Input) string {
	if in.Setting(conductMergeKey) == conductMergeHuman {
		return "Run no `swarm.sh codex-review` on it. With merge = human you cannot land that PR: list it in your report for the user."
	}
	return "Run no `swarm.sh codex-review` on it: land it with `swarm.sh merge --board <url>` once its checks are green."
}

// conductMaxLoad is max_load_rule: with max_load set, what a conductor does on story --strict's load
// refusal; nothing with it off.
func conductMaxLoad(in Input) string {
	if in.Setting(conductMaxLoadKey) == conductRulesOff {
		return ""
	}
	return " On one that names `over max_load`, run `swarm.sh hold <slug> '<the load it names>'` once, and start the story again in a later wave, once the load has dropped. Builds already running go on. When nothing of yours is running to end a wave, wait 5 minutes (`sleep 300`, in the background) and try again."
}

// conductLogin is what a conductor does on story's login refusal: only the user can log in, so it tries the
// same story until they have, and the builds then go on by themselves.
const conductLogin = " On one that says a login `has expired or is missing`, start no other story: wait 5 minutes (`sleep 300`, in the background) and try the same story again, for as long as it takes, since only the user can log in. Builds already running go on."

// conductStoryMode is conduct_story_mode <epic>: a PR per story of the epic.
func conductStoryMode(in Input, epic string) string {
	return conductRulesLines(
		"Drive the epic's stories ("+in.Board+"/stories/*.md with `epic: "+epic+"`) to merge, as",
		"reference-building.md § Building describes: pick waves of `ready` stories that do not clash,",
		"start each with `"+in.Home+"/bin/swarm.sh story --strict <slug>`, wait with `swarm.sh wait` and",
		"`swarm.sh watch --epic "+epic+"` in the background, and start a review agent for each PR. Each story's base branch is in its brief,",
		".swarm/briefs/<slug>.md.",
		"",
		conductModeRules(in, epic),
	)
}

// conductBacklogMode is conduct_backlog_mode: every ready story with no epic, a PR per story, reviewed as
// an epic's are. With merge = human its own one-off in review leaves review only once /swarm-dev:swarm
// reconciles, after this conductor reports, so a refusal naming one is reported, never waited on.
func conductBacklogMode(in Input) string {
	own := ""
	if in.Setting(conductMergeKey) == conductMergeHuman {
		own = "\n\nA `swarm.sh story --strict` refusal that names another story with no epic (`(epic none) is open`)\n" +
			"names one of yours in review, and it cannot merge while you run: do not wait for it. Report the\n" +
			"refused story as `not started: <slug> (waits on <other>'s merge)`."
	}
	return conductRulesLines(
		"Drive every `ready` story with no `epic:` ("+in.Board+"/stories/*.md) to merge, as",
		"reference-building.md § Building describes: pick waves of them that do not clash, start each with",
		"`"+in.Home+"/bin/swarm.sh story --strict <slug>`, wait with `swarm.sh wait` and",
		"`swarm.sh watch --backlog` in the background, and start a review agent for each PR. Each story's",
		"base branch is in its brief, .swarm/briefs/<slug>.md.",
		"",
		"A ready story whose worktree exists (`<repo>-wt/<slug>` beside its repo) has already started: never",
		"run `swarm.sh story` for it again. Wait on its builder with `swarm.sh wait <slug>` in the",
		"background; its PR gets its review agent as below. If it has no builder and no PR, the build died: do not",
		"start it, and report it as not started, with the reason `build died`. A held child unblock readied",
		"(`(held: ...)`, with `held_by:` in its front matter) is the exception: follow the rule for",
		"`(held: ...)` below instead.",
		"",
		"List each ready story with no `epic:` that you could not start in your report, one line each:",
		"`not started: <slug> (<the refusal's first line>)`."+own,
		"",
		conductModeRules(in, conductMergeBacklogArg),
	)
}

// conductModeRules is the rules both modes end with, for scope (an epic, or backlog), a blank line
// between each: clash, stacked, auth with the goal rule when goal is on, give-up, review and merge.
func conductModeRules(in Input, scope string) string {
	after, _ := strconv.Atoi(in.Setting(conductAfterKey)) // bin/settings' check holds it to a whole number
	r := conductRulesInput{Goal: in.Setting(conductGoalKey), EscalateAfter: after, Ladder: in.Setting(conductLadderKey), Projects: in.Projects}
	return strings.Join([]string{
		conductSub(conductRulesClash()),
		conductSub(conductRulesStacked(scope)),
		conductSub(conductRulesAuth()) + conductRulesGoalIfOn(r),
		conductSub(conductRulesGiveUp(r)),
		conductSub(conductStopReview(in.Home)),
		conductSub(ConductMerge(in, scope)),
	}, "\n\n")
}
