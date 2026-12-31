package brief

import "github.com/redscaresu/swarm-dev/internal/graph"

// The names in _rule's table this file registers. bash's conduct_merge_rule, merge_note_rule,
// fix_main_rule, startable_rule, costs_wait_rule, held_ready_rule and stacked_start_rule
// (bin/lib/build.sh) each run one; ConductBrief (conduct.go) and conductRulesStacked read them in process.
const (
	conductMergeName        = "conduct-merge"
	conductMergeNoteName    = "merge-note"
	conductMergeFixMainName = "fix-main"
	conductMergeStartName   = "startable"
	conductMergeCostsName   = "costs-wait"
	conductMergeHeldName    = "held-ready"
	conductMergeStackedName = "stacked-start"
)

// The settings these rules read, and the values that turn their branches.
const (
	conductMergeKey        = "merge"
	conductMergeCostsKey   = "merge_costs"
	conductMergeStackKey   = "stack_on_clash"
	conductMergeHuman      = "human"
	conductMergeAgent      = "agent"
	conductMergeOn         = "on"
	conductMergeBacklogArg = "backlog"
)

// conductMergeBaseStop is bash's base_stop (bin/lib/build.sh), which stop_rule reads too: the broken
// base a conductor stops on under merge = agent.
const conductMergeBaseStop = "CI on the base timed out, or is red with no `fix-main:` line"

func init() {
	scope := func(text func(Input, string) string) Rule {
		return Rule{Args: "<epic>|backlog", Arity: 1, Text: func(in Input, args []string) (string, string) {
			return text(in, args[0]), ""
		}}
	}
	plain := func(text func(Input) string) Rule {
		return Rule{Text: func(in Input, _ []string) (string, string) { return text(in), "" }}
	}
	registryAdd(conductMergeName, scope(ConductMerge))
	registryAdd(conductMergeNoteName, scope(func(_ Input, arg string) string { return conductMergeNote(arg) }))
	registryAdd(conductMergeFixMainName, plain(func(Input) string { return conductMergeFixMain }))
	registryAdd(conductMergeStartName, scope(func(_ Input, arg string) string { return conductMergeStartable(arg) }))
	registryAdd(conductMergeCostsName, plain(conductMergeCostsWait))
	registryAdd(conductMergeHeldName, plain(func(Input) string { return conductMergeHeldReady + "\n" }))
	registryAdd(conductMergeStackedName, plain(conductMergeStacked))
}

// conductMergeKept is what a story status lists as kept: means for an epic's end.
const conductMergeKept = "A story `swarm.sh status` lists as `kept:` is not in review for this: a close kept its PR\n" +
	"unreviewed, so it waits for the review agent you start for it (above)."

// ConductMerge is conduct_merge_rule <epic>|backlog: what a conductor does about its stories' merges,
// which their review agents make or hand to the user: it merges no story PR, starts what each merge
// note in its inbox made startable, lists the PRs that wait on the user and, for an epic, puts the epic
// in review or finishes it; with backlog the backlog conductor's, whose stories have no epic to review
// or finish. merge = human gives the user's merge, any other value the review agent's.
func ConductMerge(in Input, arg string) string {
	backlog := arg == conductMergeBacklogArg
	shared := conductMergeFixMain + "\n\n" + conductMergeNote(arg) + "\n" + conductMergeStacked(in) + "\n" + conductMergeHeldReady
	if in.Setting(conductMergeKey) == conductMergeHuman {
		epicEnd := ""
		if !backlog {
			epicEnd = " When every story left\n" +
				"in the epic is in review and the epic's **Done when** will hold once they merge, run\n" +
				"`swarm.sh review <epic> <every PR URL still waiting>`: the epic leaves the board once they all merge.\n" +
				conductMergeKept
		}
		return "Never merge a PR, by any route: not `gh pr merge`, not `gh api`, not the web page. A human merges.\n" +
			"A story's review agent hands its PR to the user itself, with `swarm.sh review`, unless an HLD\n" +
			"grants merge, when it merges the PR itself. A note that says `Story <slug> is in review: ...` is\n" +
			"that handover: unless `swarm.sh grants <PR URL>` lists `merge` (the review agent then merges\n" +
			"it, and the merge closes the builder), close the story's builder with a bare `swarm.sh close\n" +
			"<slug>`, which counts nothing for a story in review, since the user may take days.\n\n" +
			shared + epicEnd + "\n"
	}
	waits, money := " (a `costs: money` one waits for the user's merge)", conductMergeMoneyHeld
	if graph.CostsLifted(in.Setting(conductMergeKey), in.Setting(conductMergeCostsKey)) {
		waits, money = "", conductMergeMoneyLifted
	}
	epicEnd := ""
	if !backlog {
		epicEnd = " On a board in the project's repo,\n" +
			"the epic leaves the board with its last story's PR, whose brief deletes the epic file. Run\n" +
			"`swarm.sh finish <epic>` only on a board outside the repo, or when the epic file is still there after\n" +
			"the last story merged and the epic's **Done when** holds; on a board in the repo it opens a board PR,\n" +
			"which you land with the `swarm.sh merge --board` line it prints. Never finish the epic while a story\n" +
			"of it is still in review" + waits + ": once the Done when will\n" +
			"hold when they merge, run `swarm.sh review <epic> <every PR URL still waiting>` instead, and the\n" +
			"epic leaves the board once they all merge. " + conductMergeKept
	}
	return "A story's review agent merges its PR itself, with `swarm.sh merge`: never merge a story's PR\n" +
		"yourself. " + money + "\n\n" +
		shared + " After a\n" +
		"cleared-on-error close or a give-up, start nothing more in this wave. Write your report only as the\n" +
		"stop rule below says: never while agent work is left, unless " + conductMergeBaseStop + "." + epicEnd + "\n"
}

// conductMergeMoneyHeld is a costs: money story under merge = agent: the user merges it.
const conductMergeMoneyHeld = "A story whose front matter says `costs: money` (merging it can spend money) is the user's\n" +
	"to merge, as with merge = human: `swarm.sh merge` holds it for the user (`held: <slug> costs\n" +
	"money`), and its review agent leaves the PR there, as it does every PR merge holds. List each such\n" +
	"PR (`swarm.sh status` shows it as `awaiting your merge (costs money)`, `(protected path)`,\n" +
	"`(dropped base lines)` or `(review required)`) in your report under Waits on the user."

// conductMergeMoneyLifted is a costs: money story under merge_costs = on (graph.CostsLifted): swarm.sh
// merge merges it too.
const conductMergeMoneyLifted = "A story whose front matter says `costs: money` (merging it can spend money) merges like any\n" +
	"other: with merge_costs = on, `swarm.sh merge` merges it and says so. When `swarm.sh merge` holds a\n" +
	"PR for the user, its review agent leaves the PR there: list each such PR (`swarm.sh status` shows it\n" +
	"as `awaiting your merge (protected path)`, `(dropped base lines)` or `(review required)`) in your report under Waits on\n" +
	"the user."

// conductMergeNote is merge_note_rule <epic>|backlog: a merge note in the conductor's inbox is its cue to
// start what the merge made ready, through the startable pass after each inbox pass. A note's finish:
// line is the stop rule's cue.
func conductMergeNote(arg string) string {
	return "A note in your inbox that a story's PR just merged is the cue to start what that merge made ready. After each inbox pass, " +
		conductMergeStartable(arg) +
		" A merge or handover note that ends with a `finish:` line is the stop rule's cue (below): act on the rest of the note first."
}

// conductMergeFixMain is fix_main_rule: a review agent's merge that turns the base red writes a
// fix-main story, which the conductor builds first, and whose review agent it starts from the builder's
// reply, as watch says no fix-main PR opened.
const conductMergeFixMain = "When a note names a `fix-main-<short sha>` story (CI on the base went red after a merge, and `swarm.sh merge` wrote that story), start its builder at once with `swarm.sh story --strict fix-main-<short sha>`, ahead of every other story and whatever your scope: its PR is the one merge allowed while the base is red. `swarm.sh watch` prints no `opened` line for a fix-main PR, so start its review agent, as the review rule says, once its builder replies with the PR URL."

// conductMergeStartable is startable_rule <epic>|backlog: after a merge, and after each wait's inbox
// pass, start every ready story in scope with no build, not only the ones this unblock readied.
func conductMergeStartable(arg string) string {
	which := "story of this epic"
	if arg == conductMergeBacklogArg {
		arg, which = "--backlog", "backlog story"
	}
	return "run `swarm.sh unblock --startable " + arg + "`, and start each story it prints as `startable:` (every ready " + which +
		" whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`." +
		" It reads the board as reconcile last left it, and never pulls." +
		" Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead." +
		" Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead." +
		" For each `startable:` story you do not start, other than a closed-unmerged one, run `swarm.sh hold <slug> '<why>'`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, `not held:`)." +
		" Run it at most once per wave for a story, and in a later wave only when the reason changed."
}

// conductMergeCostsWait is costs_wait_rule: with merge = agent, a story --strict refusal that ends
// (costs money) names a story only the user merges, so the conductor reports instead of waiting.
// Nothing under any other merge, or under graph.CostsLifted, where no refusal ends so.
func conductMergeCostsWait(in Input) string {
	merge := in.Setting(conductMergeKey)
	if merge != conductMergeAgent || graph.CostsLifted(merge, in.Setting(conductMergeCostsKey)) {
		return ""
	}
	return " If the refusal ends `(costs money)`, only the user merges the named story, maybe days later: do not wait for it, and report yours as `not started: <slug> (waits on <other>'s merge)`."
}

// conductMergeHeldReady is held_ready_rule, without the newline its heredoc ends with: what to do when
// unblock readies a child review held, for both merge modes. Its build is kept, so story would refuse
// it.
const conductMergeHeldReady = "When `swarm.sh unblock` prints `ready: <slug> (held: merge origin/<base>, review again)`, the\n" +
	"story's parents have merged and its build is kept: never run `swarm.sh story` for it. Its merge\n" +
	"of the base is the Stacked line `<slug>: merge origin/<base> (<parents> merged)` that\n" +
	"`swarm.sh status` prints for it: the same instruction, so act on that line alone, as the Stacked\n" +
	"rule above says, and start at most one builder for it. A `<slug>: could not check ...` line in its\n" +
	"place means nothing is known: read status again after your next wait. Only with no Stacked line for\n" +
	"it at all does its branch have the base already. Then start its review agent, as the review rule\n" +
	"above says for an opened PR."

// conductMergeStacked is stacked_start_rule: what unblock's (stacked on <parents>) means, for both merge
// modes. With stack_on_clash = on, also that the one story such a line names may be one it only clashes
// with, which then holds it back no more.
func conductMergeStacked(in Input) string {
	text := "A story printed `(stacked on <parents>)` starts on its parents' branches while their PRs are still open, and its PR says `Merge after` theirs." +
		" A parent whose branch conflicts with one merged in is left out: its code reaches the story through the base once its PR merges, when the story's Stacked line says to merge the base in." +
		" A `not stacked: <slug>` line names a story whose old build is in the way: list it in your report for the lead." +
		" A `started elsewhere: origin/story/<slug> has no worktree here` line names a story another machine built: never start it, and list it in your report for the lead."
	if in.Setting(conductMergeStackKey) == conductMergeOn {
		text += " With stack_on_clash on, the one story such a line names may be one it does not depend on and only clashes with: start it all the same, as that clash does not hold it back."
	}
	return text
}
