package brief

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

// This file is six of the conductor brief's rules: bin/lib/build.sh's auth_rule, goal_rule,
// give_up_rule, goal_rule_if_on, stacked_rule and clash_rule, each as it prints on stdout, byte for
// byte (a heredoc's text ends in a newline; goal_rule_if_on's printf does not). Each line of the bash
// is one string here, since a Go raw string cannot hold the backquotes the text is full of.
// testdata/conduct_rules/record.sh recorded the bash's text that conduct_rules_test.go compares it with.
// Nothing runs it yet: conduct-brief-go's ConductBrief does, in process, and deletes the bash.

// conductRulesOff is goal's value when it is off.
const conductRulesOff = "off"

// conductRulesInput is the settings and path the rules read, each as bash holds it: Goal is goal
// (CFG_goal: off, or the turns a builder's /goal gets), EscalateAfter is escalate_after, Ladder is
// escalate_ladder (empty for off), and Projects is Claude Code's projects folder (CLAUDE_PROJECTS),
// where goal_rule's transcripts are.
type conductRulesInput struct {
	Goal          string
	EscalateAfter int
	Ladder        string
	Projects      string
}

// conductRulesLines joins lines with a newline after each, as a heredoc prints them.
func conductRulesLines(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// conductRulesAuth is auth_rule: what a conductor does when `wait` on a builder prints auth, or a
// stuck: line.
func conductRulesAuth() string {
	return conductRulesLines(
		"A builder whose `swarm.sh wait` prints `auth` stopped on an expired login, which only the user's",
		"/login clears: send it no tell of any kind, and do not wait on it again. Note it, and once you are told your",
		"login is renewed, tell each such builder to resume (`swarm.sh tell <slug> resume <file>`) and wait on it",
		"again with `swarm.sh wait <slug>` in the background.",
		"",
		"A `wait` that prints a line starting `stuck:` (exit 4) is not a stall: never close the builder as",
		"stalled for it. `stuck: api error` is a turn that stopped on an API error after wait told it to carry",
		"on three times: read the pane (`herdr agent read <pane>`), then tell it to resume once more and",
		"wait on it again, or list it for the lead. `stuck: model error (<line>)` is a turn the provider",
		"refused for its model (a 400 or 404 naming the model ID): a resume in the same session would send the",
		"same model, so tell it nothing and list it for the lead, who restarts it in a fresh session. `stuck: no output for <N>m (<pane>)` is a busy session",
		"whose pane has not changed that long with no background task running that it launched less than 3 times",
		"stall_minutes ago (a background `swarm.sh` wait, watch, wait-pr or merge counts at any age); a `tell` to a busy session",
		"is queued and delivered only when its turn ends, so do not tell it: read the pane and list it for the lead. With goal on, wait never tells a",
		"builder to carry on: its `stuck: api error` or `stuck: model error` is the goal rule's to read, and the goal rule's close",
		"for it stands.",
	)
}

// conductRulesGoal is goal_rule: with goal on, how a conductor reads why a builder stopped short of its
// reply, and the close that cause takes. The causes are close's (internal/closeagent's Causes). With
// escalate_ladder set, the stalled cause says a stepped-up stall closes nothing.
func conductRulesGoal(in conductRulesInput) string {
	ladder := ""
	if in.Ladder != "" {
		ladder = " (With escalate_ladder set, a stall it steps up prints `stepped up:` instead: wait on the builder again, and close nothing.)"
	}
	return conductRulesLines(
		"Each builder works to a goal (goal = "+in.Goal+"). When `swarm.sh wait` returns idle for a builder",
		"short of its reply, read why it stopped from its reply and its transcript, never its pane. The",
		"transcript is `"+in.Projects+"/*/<session>.jsonl`, where <session> is field 7 of the last line in",
		".swarm/agents.tsv whose name (field 3) is the builder's agent name: its slug lowercased, each",
		"character outside a-z, 0-9, _ and - made -, an s in front unless it starts with a letter, then cut",
		"to 32 characters. That line is the current build. Read the reply first: `IMPOSSIBLE:` or the story's reply. Then read",
		"the `reason` of the last `goal_status` entry with `met:true`. Act on the cause:",
		"- met: the story's reply is there. Its PR's review agent reviews it (below).",
		"- impossible: the reply starts `IMPOSSIBLE:`.",
		"  Run `swarm.sh close <slug> impossible --drop`, which makes the story `kind: lead`, and list it for the lead.",
		"- stalled: `wait --stall` returned stalled."+ladder,
		"  When its line names a hung command (`longest-running: pid ...`), stop it as the give-up rule",
		"  below says and wait on the builder again. When nothing is named, or it stalls again after that,",
		"  close it: Run `swarm.sh close <slug> stalled --drop` and start the story again in a later wave.",
		"- bound: the reply is not there, and the met entry's reason says the stop-after clause applied.",
		"  Run `swarm.sh close <slug> bound --drop` and start the story again in a later wave.",
		"- paused: the goal is still set, with no met entry since, and the builder is idle.",
		"  Send it one `swarm.sh tell <slug> resume <file>` and wait on it again.",
		"  If it stops paused again, run `swarm.sh close <slug> paused --drop`. It counts nothing and holds the",
		"  story for the lead (`kind: lead`, `held_for: paused`): list it for the lead, as for cleared-on-error.",
		"- cleared-on-error: the transcript holds a `/goal` refusal (a `system` `local_command` entry whose",
		"  stdout refuses `/goal`, with no `goal_status` after it), or the goal is gone and the transcript",
		"  ends on an API error (wait prints `stuck: api error` or `stuck: model error (<line>)` for it); or `swarm.sh story` failed on a refused goal.",
		"  Run `swarm.sh close <slug> cleared-on-error --drop`, start nothing more in this wave, and list it for",
		"  the lead, who decides whether to build it again. The close holds the story for the lead",
		"  (`kind: lead`, `held_for: cleared-on-error`), so no wave builds it until the lead lifts the hold.",
		"  If either close prints no `held:` line (it prints `not held:` instead), the story stays `ready`",
		"  with nothing on it to say so: do not start it again in a later wave. It waits for the lead.",
		"- none of the above fits (no reply, no refusal, no stall, and no goal entry, or a met entry whose",
		"  reason is not the stop-after clause): run `swarm.sh close <slug> stalled --drop`, which counts the",
		"  attempt so escalate_after bounds the retries, and start the story again in a later wave.",
	)
}

// conductRulesGoalIfOn is goal_rule_if_on: goal_rule after a blank line, with no newline after it, or
// nothing with goal off.
func conductRulesGoalIfOn(in conductRulesInput) string {
	if in.Goal == conductRulesOff {
		return ""
	}
	return "\n\n" + strings.TrimRight(conductRulesGoal(in), "\n")
}

// conductRulesGiveUp is give_up_rule: when a conductor stops waiting on a builder and builds the story
// again, and how it answers Fable's usage-credits consent, which is not giving up. With goal on, an
// idle builder is the goal rule's, and the stall close names its cause. escalate_after above 0 names
// the build Fable takes; 0 stops a story after two failed builds.
func conductRulesGiveUp(in conductRulesInput) string {
	idle, closeCmd, one, goal := ", or when it is idle with no PR after wait's nudges", "`swarm.sh close <slug> --drop`",
		"That is the one close before a review passes.", ""
	if in.Goal != conductRulesOff {
		idle, closeCmd = "", "`swarm.sh close <slug> stalled --drop`"
		one = "Those and the goal rule's closes are the only ones before a review passes."
		goal = "\nA builder idle short of its reply is not one to give up on here: it is the goal rule's, which picks\n" +
			"its close and whether the story is started again."
	}
	retry := "escalation is off (escalate_after = 0), so once a story has failed twice\n" +
		"(`attempts: 2`), do not start it again: report it to the lead."
	if in.EscalateAfter > 0 {
		retry = "swarm.sh picks Fable for build " + strconv.Itoa(in.EscalateAfter+1) +
			" (escalate_after = " + strconv.Itoa(in.EscalateAfter) + ")."
	}
	return conductRulesLines(
		"Give up on a builder when `swarm.sh wait --stall <slug>` returns stalled with no hung command to",
		"stop (below), or stalls again after you stopped one"+idle+". A PR's review rounds are its review agent's",
		"and the ladder's to limit, never yours. Run "+closeCmd+": on a code, docs or chore story still `ready` it",
		"counts the attempt and clears its worktree, branch and PR (a bare close keeps an open PR). "+one+" Start the story again in a later",
		"wave with `swarm.sh story --strict <slug>`, and never choose a model: "+retry+goal,
		"A stalled line ends `; longest-running: ...`, and after `stepped up:` the same text is a line of",
		"its own. `pid <PID>, <N> min: <program> (under <parents>)` names what the builder's foreground Bash",
		"call runs, the leaf of its chain of parents, by program name only. It may still be wrong (a server",
		"the builder started on purpose, or gone once a step-up closed the pane). Read the chain, and check",
		"the PID with `ps -o pid,ppid,etime,command -p <PID>` before you stop anything. Stop only a hung",
		"leaf, by its PID (`kill <PID>`, never pkill or killall), then tell the builder what you killed and",
		"why with `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background. That wait is",
		"your wait on it again, so start no other beside it, and do not close it.",
		"`none named (<why>)` leaves nothing to stop. A stepped-up build's next rung works in the same",
		"worktree, so a hung command there is still yours to stop.",
		"A story that comes back `kind: lead` with `escalated_from:` is the lead's to decide: report it",
		"to the lead, and do not count it as waiting on the user.",
		"",
		"A builder whose wait prints `waiting: dialog open` may be on Fable's usage-credits consent. Answer it",
		"only when it is an escalate build (`swarm.sh _role <slug>` prints `escalate`) and its pane",
		"(`swarm.sh _target <slug>` prints it) shows that consent in `herdr agent read <pane>`. Then accept it",
		"with `herdr pane send-keys <pane> <key>...`, run `swarm.sh dialog <slug> accepted` (or `dismissed`",
		"if it would not accept, and tell the lead), and wait on it again. Never close or tell it over a",
		"dialog: a dialog is not an attempt. Any other dialog, and every permission or tool prompt, is not",
		"yours to answer: never send keys to it; leave it for the lead.",
	)
}

// conductRulesBase is the placeholder the stacked and clash rules' push line names in place of the
// base, which the conductor fills in for each nudge.
const conductRulesBase = "<base>"

// conductRulesStacked is stacked_rule <epic>|backlog: how a conductor keeps its own stacked builds on
// their parents: unblock --startable after each wait, watch and new PR (conductMergeStartable), then act
// on status's Stacked lines (internal/stacked), which cover the whole board, for its own stories only.
// A merge of the base carries stacktext's push line.
func conductRulesStacked(scope string) string {
	mine := "a story with `epic: " + scope + "`"
	if scope == conductMergeBacklogArg {
		mine = "a story with no `epic:`"
	}
	return conductRulesLines(
		"After each `swarm.sh wait` or `swarm.sh watch` returns (after its inbox pass, below), and after a",
		"builder opens a PR, "+conductMergeStartable(scope)+" Yours is "+mine+"; a ready story whose worktree exists has",
		"started: never run `swarm.sh story` for it. Then run `swarm.sh status` and read its Stacked lines.",
		"Unblock's `ready:` lines and the Stacked lines cover the whole board: act only on a line whose",
		"<child> is yours, and leave the rest to their own conductor.",
		"- `<child>: merge <ref>`: write a file saying to merge <ref> into its branch, re-run the tests and",
		"  push, and send it with `swarm.sh wait --stall --idle <child> && swarm.sh tell <child> nudge <file>` in the",
		"  background (not findings: those count review rounds). When <ref> is the base, the file carries this",
		"  line as it stands in place of the re-run, the base named in place of <base>:",
		"  "+stacktext.BaseMergePush(conductRulesBase),
		"  On a line that ends `(no builder)`,",
		"  first start a builder in the child's worktree (`<repo>-wt/<child>` beside its repo) with",
		"  `swarm.sh agent <tab> <child> <worktree> <role> <brief>`, where <tab> is the child's `epic:` (its",
		"  slug when it has none), <role> is what `swarm.sh _role <child>` prints, and the brief says the",
		"  same and to reply with the PR URL. Any review of the child from before that merge is stale: once",
		"  its builder replies that it pushed, start the child's review agent on the new head, as the review",
		"  rule below says. The line stays until the child pushes the merge, so send each merge once: until the",
		"  child's builder replies to that tell (or brief), skip a line for the same child and ref, unless",
		"  its wait ended without the tell (the clash rule above).",
		"- `<child>: lost story/<p>`: on a ready child whose builder is open, run `swarm.sh close <child>",
		"  paused --drop`, which holds it for the lead. If the line ends `(no builder)`, or close prints",
		"  `not held:`, the child stays ready on a dead parent: do not start it, and list it in your report",
		"  for the lead. A lost line on a held (blocked) child goes in your report too.",
		"- `<child>: could not check <what>`: a gh or git call failed, so nothing is known: read status",
		"  again after your next wait, and if the line stays, list it in your report.",
	)
}

// conductRulesClash is clash_rule: when two stories may build at once, what a conflict with the base
// costs (a nudge that carries stacktext's push line: a clean merge goes up at once, untested locally),
// and how the conductor sends every nudge: wait --idle first, and tell only when that wait returns 0,
// which it does only on idle or done, so a builder still working, stalled, stepped up, stuck or on an
// expired login is never told. Git merges edits to different parts of one file, so only the same part
// (or one that starts with its words) or two bare files hold a story back; a bare file does not clash
// with a part of it, and a list file merge keeps both sides of (internal/listfile) holds none back.
func conductRulesClash() string {
	return conductRulesLines(
		"Two stories clash only when their `touches` name the same file in the same repo and the same part",
		"(`file:part`) or a part and a longer one that starts with its words, or when both name the bare file (no `:part`). A bare file does not clash with a part of it.",
		"A part's words are compared past a leading `§`, `#`, \"the\", \"a\" or \"an\", so `x.md:merge queue` and `x.md:merge base` do not clash.",
		"Otherwise both build at once, even in the same file.",
		"Two entries that both name a list file never clash, whatever their parts, since `swarm.sh merge` keeps both sides of a conflict in one: a `.tsv` file right under `docs/port/`, `tests/nopy_list.txt`, `tests/speed_list.txt` or `scripts/test-map.tsv`.",
		"A builder whose PR conflicts with its base",
		"merges the base in, resolves it, re-runs the tests and pushes. A conflict never sends a story back",
		"to `ready`: never close a builder over one. When `swarm.sh watch` says a PR CONFLICTS, write a",
		"file saying to merge origin/<base> into its branch, resolve it, re-run the tests for the files it resolved and push, and to",
		"stop waiting on CI until then (a conflicting PR runs none), with this line in it as it stands, the base named in place of <base>:",
		stacktext.BaseMergePush(conductRulesBase)+" Send it with",
		"`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, never as",
		"findings, which would count as a review round. Every nudge in this brief goes that way. With",
		"`--idle` the wait exits 0 only when it prints `idle` or `done`, once the builder's turn is over,",
		"so the tell never reaches a builder at work. A wait that times out, stalls, steps the build up or",
		"prints `stuck:`, `auth`, `waiting` or `gone` sends nothing: act on what it printed, as the",
		"give-up, goal and auth rules say. That wait is your wait on the builder: start no other beside it.",
		"When a wait of yours on that builder is already running (a stacked child still building, say), do",
		"not start the form beside it: once that wait returns `idle` or `done`, run the form, whose wait",
		"then returns at once.",
		"Watch reports each conflict once, so do not drop it: when its wait sent nothing, send it again the",
		"same way once you have dealt with what the wait printed (after `auth`, once you have told the",
		"builder to resume). If the story has no builder (closed after `swarm.sh review`), start one",
		"in its worktree with `swarm.sh agent <tab> <slug> <worktree> <role> <brief>`, as the Stacked rule",
		"below does for `(no builder)`, with a brief that says the same and to reply with the PR URL. If its",
		"worktree is gone too, list the PR in your report for the lead.",
	)
}
