package main

// status's reads that stay in bash until a later stage ports them go through next's one dispatch arm,
// `_next-reads <kind> [args...]` (bin/lib/merge.sh's next_bridge_reads), as kinds of their own: so
// status needs no arm and no read-only name of its own. This file has one func per kind. Each takes the
// runner that starts the arm (statusArmsRunner, over the bridge), and parses its records as
// status_report reads the bash functions' output. Each kind runs in one bash start.

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// The arm's kinds status reads.
const (
	statusArmsAgentsKind  = "status-agents"
	statusArmsBuilderKind = "builder-state"
)

// The records' keys.
const (
	statusArmsChecked = "checked"
	statusArmsBuilder = "builder"
	statusArmsUpgrade = "upgrade"
)

// builder_state's answers: this project's builder for the slug is open in herdr, is not, or herdr
// could not list its agents.
const (
	statusArmsOpen    = "open"
	statusArmsNone    = "none"
	statusArmsUnknown = "unknown"
)

// statusArmsStates are the answers a builder record may give.
var statusArmsStates = []string{statusArmsOpen, statusArmsNone, statusArmsUnknown}

// statusArmsPane is one pane status reads through pane_check: the agent's name and its pane.
type statusArmsPane struct {
	Name, Pane string
}

// statusArmsRunner is the runner status's funcs take: `_next-reads <args...>` through the bridge
// (call.swarm), its stdout to stdout, with herdr's agent list from the file agents names and, when end
// is set, each read cut at that deadline (epoch seconds) and named in skip. The bridge sets no deadline
// of its own: only the bash's own within, at end, bounds a read.
func statusArmsRunner(c *call, agents, end, skip string) nextArmsRunner {
	return func(stdout io.Writer, args ...string) int {
		c.bridgeEnv = []string{nextArmsAgentsEnv + "=" + agents, envReportEnd + "=" + end, envReportSkip + "=" + skip}
		return c.swarm(stdout, "_"+nextReadsForm, args...)
	}
}

// statusArmsAgents is the status-agents kind's answer: claude agents' listing, its lines joined as $( )
// would take them ("" when the read failed or the deadline cut it), and the lines upgrade_status
// prints, blank ones too.
type statusArmsAgents struct {
	Claude  string
	Upgrade []string
}

// statusArmsAgentsRead is the status-agents kind: in one bash start, claude agents' listing, then
// pane_check on each pane, as status_report runs it on this project's panes, then upgrade_status over
// herdr's one list and that listing. A claude read that fails, or that the report's deadline cuts,
// gives no listing: the bash's claude wrapper names a cut one in the skip file. pane_check keeps each
// pane's file under .swarm/panes and logs a stop it finds; status reads neither here. No upgrade lines
// is no upgrade running and no agent on an old version, or an _old-version run that failed:
// upgrade_status drops its failure, as status does. An error says the run failed, or did not get
// through every pane.
func statusArmsAgentsRead(run nextArmsRunner, panes []statusArmsPane) (statusArmsAgents, error) {
	args := []string{statusArmsAgentsKind}
	for _, p := range panes {
		args = append(args, p.Name, p.Pane)
	}
	recs, err := nextArmsRead(run, args...)
	if err != nil {
		return statusArmsAgents{}, err
	}
	var claude []string
	i := 0
	for ; i < len(recs) && recs[i].key == nextArmsClaude; i++ {
		claude = append(claude, recs[i].value)
	}
	if i == len(recs) || recs[i].key != nextArmsClaudeExit {
		return statusArmsAgents{}, errors.New("_next-reads " + statusArmsAgentsKind + " printed no exit for claude_agents")
	}
	code, err := strconv.Atoi(recs[i].value)
	if err != nil {
		return statusArmsAgents{}, fmt.Errorf("_next-reads %s printed a bad claude exit %q", statusArmsAgentsKind, recs[i].value)
	}
	var got statusArmsAgents
	if code == 0 {
		got.Claude = strings.Join(claude, "\n")
	}
	i++
	for _, p := range panes {
		if i == len(recs) || recs[i].key != statusArmsChecked || recs[i].value != p.Name {
			return statusArmsAgents{}, fmt.Errorf("_next-reads %s did not check %s's pane", statusArmsAgentsKind, p.Name)
		}
		i++
	}
	for _, r := range recs[i:] {
		if r.key != statusArmsUpgrade {
			return statusArmsAgents{}, nextArmsUnknown(statusArmsAgentsKind, r)
		}
		got.Upgrade = append(got.Upgrade, r.value)
	}
	return got, nil
}

// statusArmsBuilderState is the builder-state kind: builder_state for each slug, open, none or
// unknown, in their order, or an error.
func statusArmsBuilderState(run nextArmsRunner, slugs []string) ([]string, error) {
	out, err := nextArmsPairsRead(run, statusArmsBuilderKind, statusArmsBuilder, slugs)
	if err != nil {
		return nil, err
	}
	for i, s := range out {
		if !slices.Contains(statusArmsStates, s) {
			return nil, fmt.Errorf("_next-reads %s gave %s %q, not open, none or unknown", statusArmsBuilderKind, slugs[i], s)
		}
	}
	return out, nil
}
