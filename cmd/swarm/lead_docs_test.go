package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// The parts of commands/swarm.md the rows below read.
const (
	leadDocsAll      = "the whole file"
	leadDocsLead     = "the swarm.sh lead paragraph"
	leadDocsTakeBack = "the take-back rule"
	leadDocsWait     = "the wait --lead paragraph"
	leadDocsPlanHLD  = "the plan-hld arm"
	leadDocsGate     = "the gate arm"
)

// leadDocsLeadStart starts the paragraph that runs swarm.sh lead.
const leadDocsLeadStart = "\nBefore any other step, run `swarm.sh lead`."

// leadDocsBounds is how each part starts and what it ends at. The take-back rule is one line.
var leadDocsBounds = map[string][2]string{
	leadDocsLead:     {leadDocsLeadStart, "\n\n"},
	leadDocsTakeBack: {"\n**Taking the lead back.**\n", "\n"},
	leadDocsWait:     {"also run `swarm.sh wait --lead`", "\n\n"},
	leadDocsPlanHLD:  {"\n   - `plan-hld <hld>`: follow", "\n   - `hld <hld>`: "},
	leadDocsGate:     {"\n   - `gate`: ", "\n   - `done`: "},
}

// leadDocsKinds is each kind of line wait --lead prints that the paragraph must say how to handle.
var leadDocsKinds = []string{"held", "escalated", "merge", "kept", "no-agent", "no-review", "step-up failed", "unsent brief", "idle",
	"prompt", "unmerged", "conflict", "planned", "plan-missing", "plan-stalled", "unread", "idle-builder"}

// leadDocsRules is the lead's rules: the part of commands/swarm.md that holds each, and the words it must
// keep, matched with the part's white space joined.
var leadDocsRules = []struct{ part, words string }{
	// A superseded: line ends the session's loop.
	{leadDocsLead, "If it prints a `superseded:` line.*end this session's loop"},
	{leadDocsLead, "dynamic `/loop`, call ScheduleWakeup with `stop: true`"},
	{leadDocsLead, "cron `/loop`, run CronDelete on the job CronList shows"},
	{leadDocsLead, "Start no agent and no `swarm\\.sh wait --lead`"},
	{leadDocsLead, "run nothing else"},
	{leadDocsLead, "Tell the user in one line that another session leads this board and that ending this one is theirs"},
	{leadDocsLead, "then end the turn"},
	{leadDocsLead, "On any other line, go on"},

	// Only the user takes the lead back.
	{leadDocsTakeBack, "/swarm-dev:swarm and a `/loop` tick never run `swarm\\.sh lead --take-back`"},
	{leadDocsTakeBack, "only the user types it"},
	{leadDocsTakeBack, "`! swarm\\.sh lead --take-back`"},

	// The grants come from origin's copy, once /plan-hld has made the worktree that holds it.
	{leadDocsPlanHLD, "Read the grants from origin's copy of the HLD, never the main checkout's.* once `/plan-hld` has made its plan worktree `<wt>` .* run `SWARM_PROJECT=<wt> swarm\\.sh grants <hld>`"},

	// The gate: a later epic goes active with a fresh agreed: date, and a draft under lead_epics is the lead's.
	{leadDocsGate, "a later epic: on the user's go, set it `active` and write `agreed: <today>` \\(today's date\\) in the same edit"},
	{leadDocsGate, "If it already has `agreed: <today>` \\(agreed and parked today\\) on a board in the repo, that date is no ticket: drop the line in one board PR, then set it `active` with `agreed: <today>` in the next"},
	{leadDocsGate, "`lead_epics` is `on` \\(`swarm\\.sh config lead_epics` prints it\\)"},
	{leadDocsGate, "`draft epic: <slug>, the lead sets it active \\(<why>\\)`"},

	// The lead calls no PR ready before the command that checks it says so.
	{leadDocsAll, "Before you tell the user a PR is ready, passed or theirs to merge, run `swarm\\.sh ready <PR URL>`.*Call it ready only on a `ready:` line.*On a `not ready:` line, tell the user each reason it gives"},

	// Independent epics are planned at the same time.
	{leadDocsAll, "Plan epics whose plans do not depend on each other at the same time, not one after another.*whenever fewer plans run than `swarm\\.sh config plan_parallel` prints, start the next independent epic's `/plan-epic <epic>`"},
	{leadDocsAll, "approve the stories, that is the user's decision: wait for it\\. Before you stop, start the next independent epic's plan, as the planning rule under \"More rules for the lead\" says"},
	{leadDocsAll, "for an `active` epic whose `depends_on` are done \\(a `later` one only after `swarm\\.sh plan-unasked <epic>`, as the `plan-epic` arm says\\), never a `draft` one"},
	{leadDocsAll, "put that order in a story's `depends_on` once the other epic's plan exists.*`swarm\\.sh board-pr`"},

	// An agent is restarted at its first API-error stop, each kind by its own route.
	{leadDocsAll, "Restart an agent at its first `Request timed out` or API-error stop that its own retries did not clear.*`swarm\\.sh restart <slug>`.*`swarm\\.sh review-agent <slug> <PR URL>`.*`swarm\\.sh conduct --backlog`"},
	{leadDocsAll, "prints `stuck: api error` \\(exit 4.*restart the agent as the restart rule under \"More rules for the lead\" says"},
	{leadDocsAll, "`swarm\\.sh close <conductor>`, then the same `swarm\\.sh conduct <epic>` or `swarm\\.sh conduct --backlog` that started it.*`<conductor>` is its agent name as `next` or `status` prints it: `conduct-<epic>`, or `conduct-backlog-<dir>-<hash>`"},
	{leadDocsAll, "A planner or co-author: `swarm\\.sh close <agent>`, since its name stays taken.*then run its command again"},
	{leadDocsAll, "The notes the old conductor had not finished reading come back to you as `note:` lines, and the new one is not given them\\. Send one that still applies with `swarm\\.sh tell <conductor> note <file>`, then delete it"},
	{leadDocsAll, "`Note for <conductor> from <sender>, not delivered: <why>` is a note that conductor never read.*Decide whether it still applies"},
	{leadDocsAll, "With `goal` on, a builder is never restarted: its conductor closes it `cleared-on-error`, which holds the story for you"},
	{leadDocsAll, "take no brief.*to write its output as it goes.*A builder comes back working, so run `swarm\\.sh wait --idle <slug> && swarm\\.sh tell <slug> nudge <file>` in the background: the tell goes once its turn ends\\. A wait that times out or prints anything but `idle` or `done`.*sends nothing: deal with what it printed, then send the file again the same way.*`swarm\\.sh tell <conductor> note <file>` goes in busy or not"},
	{leadDocsAll, "A planner or co-author gets the line in the brief you write for its rerun, before it starts"},
	{leadDocsAll, "Never close a conductor that has not reported, unless the restart rule under \"More rules for the lead\" says to"},

	// Whether an agent is alive is never read from its pane alone.
	{leadDocsAll, "whether an agent is alive from `\\.swarm/events\\.tsv`, its PR where it has one, and `swarm\\.sh status`, never from a pane read alone"},
	{leadDocsAll, "`status` shows the agent's state and acts on nothing"},
	{leadDocsAll, "a story's builder shows life through worktree commits, edits and PR updates, an agent with no story \\(a planner or conductor\\) through its own `events\\.tsv` lines, and any agent through its session log, a test suite running in its pane and a background task its session waits on"},
	{leadDocsAll, "Do not use `swarm\\.sh wait --stall` as a check"},

	// The routine calls are the lead's, and what costs or cannot be undone is the user's.
	{leadDocsAll, "Make the routine calls yourself, without asking the user first.*restart a dead or stuck agent.*start review agents and conductors.*throttle or restore load.*Log each one as it happens, as a `lead-hand` line in the form above"},
	{leadDocsAll, "Ask the user only for what is theirs: a merge `swarm\\.sh merge` holds for a protected path or dropped lines, a `kind: lead` story's \\*\\*You:\\*\\* steps, anything that spends money or touches credentials, and a change to their own settings files"},
	{leadDocsAll, "A force-push to a `story/\\*` branch the swarm owns \\(a story's PR branch\\) is a routine call too, in one form only: `git push --force-with-lease=<branch>:<old-head> origin <new-head>:<branch>`, naming the branch and both SHAs\\. Never `--force`, never a bare `--force-with-lease`, and never any other branch\\."},
	{leadDocsAll, "The PR's diff is unchanged: `git diff-tree -r --ignore-submodules=none \"\\$\\(git merge-base origin/<base> <old-head>\\)\" <old-head>` and the same for `<new-head>` print the same\\..* Every commit you push is signed: .*shows `G` or `U` \\(a good signature\\) on each line\\. If either check fails, do not push.*Log the push the same way, with the PR URL, both SHAs and why"},
}

// leadDocsRead is commands/swarm.md as it is.
func leadDocsRead(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tellRepo(t), "commands", "swarm.md"))
	tellMust(t, err)
	return string(b)
}

// If commands/swarm.md loses one of the lead's rules, or the arm for a kind of line wait --lead prints,
// a lead no longer reads it, and its row goes red.
func TestLeadDocsRules(t *testing.T) {
	doc := leadDocsRead(t)
	parts := map[string]string{leadDocsAll: doc}
	for part, bounds := range leadDocsBounds {
		_, rest, started := strings.Cut(doc, bounds[0])
		text, _, ended := strings.Cut(rest, bounds[1])
		if !started || !ended {
			t.Errorf("commands/swarm.md has no %s: from %q to %q", part, bounds[0], bounds[1])
		}
		parts[part] = text
	}
	for part, text := range parts {
		parts[part] = strings.Join(strings.Fields(text), " ")
	}
	rules := slices.Clone(leadDocsRules)
	for _, kind := range leadDocsKinds {
		rules = append(rules, struct{ part, words string }{leadDocsWait, "`" + kind + ": "})
	}
	for _, r := range rules {
		if !regexp.MustCompile(r.words).MatchString(parts[r.part]) {
			t.Errorf("%s of commands/swarm.md does not say: %s", r.part, r.words)
		}
	}
	named := 0
	for _, line := range strings.Split(doc, "\n") {
		if strings.Contains(line, "swarm.sh lead --take-back") {
			named++
		}
	}
	if named != 1 {
		t.Errorf("%d lines of commands/swarm.md name swarm.sh lead --take-back, want its rule alone", named)
	}
}

// A session whose board another one leads must learn it before it does anything: if the swarm.sh lead
// paragraph moved below a step, or a step above it, that step would run in two sessions.
func TestLeadDocsLeadComesFirst(t *testing.T) {
	before, after, ok := strings.Cut(leadDocsRead(t), leadDocsLeadStart)
	if !ok {
		t.Fatalf("commands/swarm.md has no paragraph that starts %q", leadDocsLeadStart)
	}
	for _, step := range []string{"HERDR_ENV=1", "docs/method.md", "`swarm.sh doctor`", "`.claude/swarm/brief.md`", "`swarm.sh version`",
		"`swarm.sh upgrade`", "`swarm.sh reconcile`"} {
		if strings.Contains(before, step) || !strings.Contains(after, step) {
			t.Errorf("commands/swarm.md does not name %s first after its swarm.sh lead paragraph", step)
		}
	}
}

// The gate arm answers the lines next prints for a later and a draft epic. If next's read of the board
// stopped saying whether the board is in a repo, or whether lead_epics is on, the lead would read the wrong
// line for one agreed today, or for a draft it may set active itself.
func TestLeadDocsGateLinesFromTheBoard(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, root+"/docs/epics/d.md", "---\nstatus: draft\n---\n")
	nextTestWrite(t, root+"/docs/epics/e.md", "---\nstatus: later\n---\n")
	nextTestWrite(t, root+"/docs/epics/p.md", "---\nstatus: later\nagreed: "+clock.Real().Format("2006-01-02")+"\n---\n")
	const (
		start  = "set it active with agreed: <today> to start it"
		parked = "it was agreed today, so drop its agreed: line in one board PR, then set it active with agreed: <today> in the next"
	)
	for _, tc := range []struct {
		inRepo     bool
		lead, d, p string
	}{
		{true, "off", "run /epic d", parked},
		{false, "on", "the lead sets it active (lead_epics = on)", start},
	} {
		c, _, errs := leadLinesTestCall(root, root, "")
		c.frame.boardInRepo = tc.inRepo
		c.frame.settings = append(c.frame.settings, setting{key: readerEpicguardLeadEpics, value: tc.lead})
		w, err := newNextWire(c, nextMode{})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := w.wait().WaitingOnUser("", false)
		w.close(false)
		want := []string{"  draft epic: d, " + tc.d, "  later epic: e (" + start + ")", "  later epic: p (" + tc.p + ")"}
		if slices.Sort(rows); err != nil || !slices.Equal(rows, want) {
			t.Errorf("board in the repo %v, lead_epics = %s: %q, %v, stderr %q; want %q", tc.inRepo, tc.lead, rows, err, errs, want)
		}
	}
}
