package main

// status's reads that stay in bash until a later stage ports them go through next's one dispatch arm,
// `_next-reads <kind> [args...]` (bin/lib/merge.sh's next_bridge_reads), as kinds of their own: so
// status needs no arm and no read-only name of its own. This file has one func per kind. Each takes the
// runner that starts the arm (statusArmsRunner, over the bridge), and parses its records as
// status_report reads the bash functions' output. Each kind runs in one bash start.

import (
	"fmt"
	"io"
	"slices"
)

// The arm's kinds status reads.
const (
	statusArmsPaneCheckKind = "pane-check"
	statusArmsBuilderKind   = "builder-state"
	statusArmsUpgradeKind   = "upgrade-status"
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

// statusArmsPaneCheck is the pane-check kind: pane_check on each pane, in one bash start, as
// status_report runs it on this project's panes. pane_check keeps each pane's file under .swarm/panes
// and logs a stop it finds; status reads neither here. An error says the run failed, or did not get
// through every pane.
func statusArmsPaneCheck(run nextArmsRunner, panes []statusArmsPane) error {
	if len(panes) == 0 {
		return nil
	}
	args := []string{statusArmsPaneCheckKind}
	names := make([]string, 0, len(panes))
	for _, p := range panes {
		args = append(args, p.Name, p.Pane)
		names = append(names, p.Name)
	}
	recs, err := nextArmsRead(run, args...)
	if err != nil {
		return err
	}
	for i, r := range recs {
		if r.key != statusArmsChecked || i >= len(names) || r.value != names[i] {
			return nextArmsUnknown(statusArmsPaneCheckKind, r)
		}
	}
	if len(recs) != len(names) {
		return fmt.Errorf("_next-reads %s checked %d of %d panes", statusArmsPaneCheckKind, len(recs), len(names))
	}
	return nil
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

// statusArmsUpgradeStatus is the upgrade-status kind: the lines upgrade_status prints, blank ones too,
// over herdr's one list and the claude agents listing in the file sessions names ("" for none, which
// reads as a failed claude call). No lines is no upgrade running and no agent on an old version, or an
// _old-version run that failed: upgrade_status drops its failure, as status does.
func statusArmsUpgradeStatus(run nextArmsRunner, sessions string) ([]string, error) {
	args := []string{statusArmsUpgradeKind}
	if sessions != "" {
		args = append(args, sessions)
	}
	recs, err := nextArmsRead(run, args...)
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(recs))
	for _, r := range recs {
		if r.key != statusArmsUpgrade {
			return nil, nextArmsUnknown(statusArmsUpgradeKind, r)
		}
		lines = append(lines, r.value)
	}
	return lines, nil
}
