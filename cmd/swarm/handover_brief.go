package main

// handover_brief.go is the _handover-brief entry: bash's handover_brief (bin/lib/lifecycle.sh) runs it
// in one binary_run line, for start_rung, and restart's fresh start (restart.go) runs it in process, so
// internal/rung's Brief is the one copy of the handover brief's rules.

import (
	"bytes"
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/rung"
)

// handoverBriefEntry is the entry's name.
const handoverBriefEntry = "_handover-brief"

// handoverBriefUsage is the entry's argument list.
const handoverBriefUsage = "<slug> <src> <base> <trigger> <from> <to> <pr> [findings]"

// The least and most arguments of _handover-brief.
const (
	handoverBriefLeast = 7
	handoverBriefMost  = 8
)

// exitHandoverBrief is the entry's exit when the brief cannot be written: events.tsv is there and
// cannot be read, or git cannot read the worktree's HEAD, as set -e stopped bash's handover_brief.
const exitHandoverBrief = 1

// handoverBriefFindingsKey is step_up_findings, which names the findings-<n> trigger.
const handoverBriefFindingsKey = "step_up_findings"

func init() {
	register(handoverBriefEntry, entry{needsFrame: true, run: handoverBriefCmd})
}

// handoverBriefCmd is the _handover-brief entry, which bash runs as `binary_run _handover-brief <slug>
// <src> <base> <trigger> <from> <to> <pr> [findings]`, <pr> being STEP_PR (the story's open PR, "" for
// none) and an empty [findings] none. It prints rung.Brief's brief on stdout, the builder's brief's
// warnings on stderr, and exits 0. A builder's brief _brief cannot write exits with _brief's code. It writes nothing; for a story stacked on open parents it fetches
// their branches into the repo's origin refs. An events.tsv it cannot read, or a HEAD git cannot read,
// exits exitHandoverBrief with one line. Other arguments, or a frame AGENT_NAME_MAX that is no whole
// number, exit exitUsage with one line.
func handoverBriefCmd(c *call) int {
	n := len(c.args)
	if n < handoverBriefLeast || n > handoverBriefMost {
		return c.die(exitUsage, handoverBriefEntry+" takes "+handoverBriefUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(exitUsage, handoverBriefEntry+": the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	board, err := c.unblockBoard()
	if err != nil {
		return c.die(exitUsage, handoverBriefEntry+": "+err.Error())
	}
	rows, err := stackedParentsRows(c)
	if err != nil {
		return c.die(exitHandoverBrief, handoverBriefEntry+": reading "+c.frame.eventsLog+": "+err.Error())
	}
	a := rung.BriefArgs{Slug: c.args[0], Src: c.args[1], Base: c.args[2], Trigger: c.args[3], To: c.args[5],
		PR: c.args[6], Agent: agentnames.Cut(c.args[0], limit)}
	a.From = c.args[4] // outcome-scan: ok the entry's <from> argument, not a row of events.tsv (stackedParentsRows reads it)
	if n == handoverBriefMost {
		a.Findings = c.args[7]
	}
	// The builder's brief first: one it cannot write stops the entry with _brief's exit and line, as
	// set -e stopped bash's handover_brief at story_brief (bash made its reads first; this makes none).
	story, code := handoverBriefStory(c, a.Slug, a.Src, a.Base)
	if code != 0 {
		return code
	}
	f := c.frame
	step, _ := strconv.Atoi(f.setting(handoverBriefFindingsKey)) // the setting's check holds it to a number
	d := rung.BriefDeps{Store: c.store, Repo: git.Repo{}, Host: gh.Host{},
		Story:   func(string, string, string) string { return story },
		OpenPR:  board.OpenPR,
		Diff:    func(wt, from, tree string) (string, string) { return rung.Diff(git.Repo{}, wt, from, tree) },
		Project: f.project, Board: f.board, AgentsLog: f.agentsLog, Events: rows, StepUpFindings: step}
	text, err := d.Brief(a)
	if err != nil {
		return c.die(exitHandoverBrief, handoverBriefEntry+": "+err.Error())
	}
	// The brief is the run's whole answer; a stdout that fails to take it cannot be told so, as bash's cat went on.
	_, _ = fmt.Fprint(c.stdout, text)
	return 0
}

// handoverBriefStory runs the _brief entry for slug in this process, as story_brief's `binary_run _brief
// <slug> <src> <base>` ran it: the builder's brief and _brief's exit. Its warnings, and its die line
// for a project brief it cannot read, go to the call's stderr and die file.
func handoverBriefStory(c *call, slug, src, base string) (string, int) {
	var out bytes.Buffer
	sub := *c
	sub.args, sub.stdin, sub.stdout = []string{slug, src, base}, nil, &out
	code := briefEntry(&sub)
	return out.String(), code
}
