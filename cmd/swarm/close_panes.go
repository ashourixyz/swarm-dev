package main

// This file wires internal/closepanes to the adapters and the frame, in one place: newClosePanes, the
// closeagent.Panes one close reads and closes through, newIdleClosers and newTidyClosers, the idle
// waiter's and tidy's closers, and the _shut-agent and _close-pane forms (runShutAgent, runClosePane).
// close_entries.go registers the two forms, close_idle_entry.go the waiter's entry and tidy_entry.go tidy.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/idleclose"
	"github.com/redscaresu/swarm-dev/internal/paneagent"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/sessionarchive"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// closePanesListWait bounds each herdr pane list, herdr agent list and claude agents --json a close
// reads, which close_lists ran unbounded, as freeNameWait bounds the same lists.
const closePanesListWait = 30 * time.Second

// The words _shut-agent and _close-pane take after their names.
const (
	closePanesAll   = "all"
	closePanesAlone = "alone"
)

// The folders a close reads under the project and the board.
const (
	closePanesBriefs  = ".swarm/briefs"
	closePanesZdotdir = ".swarm/zdotdir"
	closePanesStories = "stories"
)

// The herdr variables a close reads: the pane running it, and the workspace tab_ids falls back to.
const (
	closePanesPaneVar      = "HERDR_PANE_ID"
	closePanesWorkspaceVar = "HERDR_WORKSPACE_ID"
)

// newClosePanes is one close's closeagent.Panes, all bound into Shut. Shut, Session and Herdr read
// one closepanes.Lists, so herdr's and Claude Code's lists are read once for the three. The error is a
// frame field the close needs that binary_run did not set.
func newClosePanes(c *call, all bool) (closeagent.Panes, error) {
	d, l, err := closePanesDeps(c)
	if err != nil {
		return closeagent.Panes{}, err
	}
	missing := ""
	return closeagent.Panes{
		Shut: func(name string) (closeagent.ShutResult, error) {
			o := d.Shut(name, all)
			missing = o.Missing
			return closePanesShut(o)
		},
		Session: l.Session,
		Herdr:   l.Herdr,
		Missing: func() string { return missing },
	}, nil
}

// newIdleClosers is the idle waiter's closers. As bash ran each shut_agent and close_pane in its own
// subshell, with CLOSE_READ unset, each call reads herdr's and Claude Code's lists afresh: the waiter
// polls for minutes, and one read would go stale. Shut is true only when no pane was kept, a refusal
// and a die included. The error is a frame field the close needs that binary_run did not set, checked
// once here, since the frame does not change between calls.
func newIdleClosers(c *call) (idleclose.Closers, error) {
	if _, _, err := closePanesDeps(c); err != nil {
		return idleclose.Closers{}, err
	}
	fresh := func() closepanes.PanesDeps {
		d, _, _ := closePanesDeps(c) // checked above
		return d
	}
	return idleclose.Closers{
		Shut: func(name string) bool { return !fresh().Shut(name, false).Kept },
		ClosePane: func(pane, who string) (idleclose.PaneEnd, error) {
			return closePanesIdleEnd(fresh().ClosePane(closepanes.PaneTarget{Pane: pane, Name: who}, false)), nil
		},
	}, nil
}

// closePanesIdleEnd is a close_pane outcome as the idle waiter reads it.
func closePanesIdleEnd(o closepanes.Outcome) idleclose.PaneEnd {
	switch {
	case o.NoRecord:
		return idleclose.PaneNoRecord
	case o.Kept:
		return idleclose.PaneKept
	}
	return idleclose.PaneClosed
}

// newTidyClosers is tidy's closers over one closepanes.Lists: OpenHeads reads a repo's open PRs once,
// and PaneClosed writes the pane-closed line a close writes. The error is a frame field the close
// needs that binary_run did not set.
func newTidyClosers(c *call) (tidy.Closers, error) {
	d, l, err := closePanesDeps(c)
	if err != nil {
		return tidy.Closers{}, err
	}
	return tidy.Closers{
		OpenHeads: func(dir string) ([]string, tidy.HeadsEnd) {
			heads, code := l.OpenHeads(dir)
			return heads, closePanesHeadsEnd(code)
		},
		PaneClosed: d.PaneClosed,
	}, nil
}

// closePanesHeadsEnd is an OpenHeads code as tidy reads it. A code it does not know is HeadsUnknown,
// on which tidy keeps a branch's worktree.
func closePanesHeadsEnd(code int) tidy.HeadsEnd {
	switch code {
	case 0:
		return tidy.HeadsRead
	case closepanes.OpenHeadsNoOrigin:
		return tidy.HeadsNoOrigin
	case closepanes.OpenHeadsOriginUnread:
		return tidy.HeadsOriginUnread
	}
	return tidy.HeadsUnknown
}

// closePanesShut is a Shut outcome as closeagent reads it: a die is its error with the pane kept, a
// refusal ShutRefused, a kept pane ShutKept, and anything else ShutClosed.
func closePanesShut(o closepanes.Outcome) (closeagent.ShutResult, error) {
	switch {
	case o.Die != "":
		return closeagent.ShutKept, errors.New(o.Die)
	case o.Refused != "":
		return closeagent.ShutRefused, nil
	case o.Kept:
		return closeagent.ShutKept, nil
	}
	return closeagent.ShutClosed, nil
}

// runShutAgent is `_shut-agent <name> [all]`: shut_agent, printing what it prints. It exits with
// closepanes' codes: ExitClosed, ExitKept, ExitRefused, or ExitDieKept with the die's line on stderr
// and kept. Other arguments, or a frame without the close's fields, exit exitUsage.
func runShutAgent(c *call) int {
	n := len(c.args)
	if n < 1 || n > 2 || c.args[0] == "" || n == 2 && c.args[1] != closePanesAll {
		return c.die(exitUsage, "_shut-agent takes <name> [all], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	d, _, err := closePanesDeps(c)
	if err != nil {
		return c.die(exitUsage, "_shut-agent: "+err.Error())
	}
	return closePanesEnd(c, d.Shut(c.args[0], n == 2))
}

// runClosePane is `_close-pane <pane> <name> [record] [alone]`: close_pane, printing what it prints.
// An empty record is found; one given must be a tab record, a file right under STATE_DIR. It exits
// with closepanes' codes: ExitClosed, ExitNoRecord when no record holds the pane, ExitKept when herdr
// could not list its tab or close it. Other arguments, or a frame without the close's fields, exit
// exitUsage.
func runClosePane(c *call) int {
	n := len(c.args)
	if n < 2 || n > 4 || c.args[0] == "" || n == 4 && c.args[3] != closePanesAlone {
		return c.die(exitUsage, "_close-pane takes <pane> <name> [record] [alone], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	d, _, err := closePanesDeps(c)
	if err != nil {
		return c.die(exitUsage, "_close-pane: "+err.Error())
	}
	t := closepanes.PaneTarget{Pane: c.args[0], Name: c.args[1], Alone: n == 4}
	if n > 2 {
		t.Record = c.args[2]
	}
	if t.Record != "" && filepath.Dir(filepath.Clean(t.Record)) != filepath.Clean(d.State) {
		return c.die(exitUsage, "_close-pane: "+t.Record+" is no tab record: it is not in "+d.State)
	}
	return closePanesEnd(c, d.ClosePane(t, false))
}

// closePanesEnd ends a form on o: its die, or its exit code.
func closePanesEnd(c *call, o closepanes.Outcome) int {
	if o.Die != "" {
		return c.die(closepanes.ExitDieKept, o.Die)
	}
	return o.Exit()
}

// closePanesDeps fills closepanes' deps from the frame and the adapters, over one Lists, which it
// gives too. Each herdr, claude, gh and git call is bounded: the lists by closePanesListWait, a pane
// close by paneGoneBound, and the rest by their adapters' and closepanes' own bounds. Each is cut
// too when the call's context ends (step-up's stop).
func closePanesDeps(c *call) (closepanes.PanesDeps, *closepanes.Lists, error) {
	state, err := c.frame.stateDir()
	if err != nil {
		return closepanes.PanesDeps{}, nil, err
	}
	retired, err := c.frame.retiredLog()
	if err != nil {
		return closepanes.PanesDeps{}, nil, err
	}
	backlog, err := c.frame.backlogConductor()
	if err != nil {
		return closepanes.PanesDeps{}, nil, err
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 1 {
		return closepanes.PanesDeps{}, nil, fmt.Errorf("the frame's AGENT_NAME_MAX is %q, not a whole number", c.frame.agentNameMax)
	}
	h := herdr.Runner{Ctx: c.ctx}
	stories := filepath.Join(c.frame.board, closePanesStories)
	conductors := agentnames.Conductors{Board: c.frame.board, Backlog: backlog}
	closed := closepanes.ClosedDeps{Conductors: conductors, Retired: retired, Fields: agentnames.FieldsDeps{
		Store: c.store, Agents: c.frame.agentsLog, Stories: stories, Roles: c.frame.builderRoles, Backlog: backlog, Max: limit,
	}}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	paneClosed := func(pane, name, recorded string) {
		line := closed.PaneClosed(closepanes.ClosedPane{Pane: pane, Name: name, Recorded: recorded})
		// As record_event's, a line that cannot be written loses the line, not the close.
		_ = log.Append(clock.Real(), closepanes.ClosedCommand, line.Target, closepanes.ClosedOutcome, line.Fields...)
	}
	archive := sessionarchive.Archive{Store: c.store, Stderr: c.stderr, AgentsLog: c.frame.agentsLog,
		Projects: c.frame.claudeProjects, Dir: c.frame.sessionsDir}.Session
	tabIDs := func(record string) ([]string, error) {
		return panes.TabIDs(c.store, h, record, c.frame.env[closePanesWorkspaceVar])
	}
	labelRecord := func(record, label string) bool { return panes.LabelRecord(state, record, label) }
	l := closepanes.NewLists(closepanes.TabsDeps{
		Store: c.store, Repo: git.Repo{Stop: c.ctx}, Host: watchHost{host: gh.Host{}, ctx: c.readCtx()},
		State: state, Board: c.frame.board, Project: c.frame.project,
		ReposDir: c.frame.setting(reposDirKey), AgentsLog: c.frame.agentsLog,
		Pane: c.frame.env[closePanesPaneVar], Conductors: conductors, Out: c.stdout, Err: c.stderr,
		PaneList:   func() ([]byte, error) { return h.PaneList(closePanesListWait) },
		AgentList:  func() ([]byte, error) { return h.Agents(closePanesListWait) },
		ClaudeList: func() ([]byte, error) { return closePanesClaude(c, h) },
		TabIDs:     tabIDs, LabelRecord: labelRecord,
		RecordKept: func(record, pane, name, agent string) bool {
			kept, err := panes.RecordKept(c.store, state, c.frame.agentsLog, panes.Kept{Record: record, Pane: pane, Name: name, Agent: agent})
			if err != nil {
				_, _ = fmt.Fprintf(c.stderr, "swarm: %v\n", err)
			}
			return kept
		},
		PaneClosed: paneClosed, Archive: archive, TabClose: h.TabClose,
	})
	return closepanes.PanesDeps{
		Store: c.store, State: state, Briefs: filepath.Join(c.frame.project, closePanesBriefs), Stories: stories,
		Zdotdir: filepath.Join(c.frame.project, closePanesZdotdir), Backlog: backlog, Max: limit,
		Out: c.stdout, Err: c.stderr,
		List:  func() closepanes.Listing { return closePanesListing(l) },
		Names: l.CutNames, CloseTabs: l.CloseTabs, CloseTab: l.CloseTab, TabIDs: tabIDs,
		HasRecords:  func(label string) bool { return panes.HasRecords(c.store, state, label) },
		LabelRecord: labelRecord,
		RecordHas:   func(record, pane string) bool { return panes.RecordHas(c.store, record, pane) },
		RecordDrop:  func(record, pane string) error { return panes.RecordDrop(c.store, record, pane) },
		PaneClose: func(pane string) closepanes.Reply {
			out, errOut, err := h.PaneClose(pane, paneGoneBound)
			return closepanes.Reply{Out: out, Err: errOut, Failed: err != nil}
		},
		PaneClosed: paneClosed, Archive: archive, Role: closePanesRole(c),
	}, l, nil
}

// closePanesRole is the role .swarm/agents.tsv last records for an agent name (cut, as start records
// it), "" for none, which tells a conductor from a builder whose story's slug starts with conduct-.
func closePanesRole(c *call) func(name string) string {
	return func(name string) string { return paneagent.Role(c.store, c.frame.agentsLog, name) }
}

// closePanesClaude is claude agents --json within closePanesListWait.
func closePanesClaude(c *call, h herdr.Runner) ([]byte, error) {
	ctx, cancel := context.WithTimeout(c.readCtx(), closePanesListWait)
	defer cancel()
	return h.ClaudeAgents(ctx)
}

// closePanesListing is the Lists' herdr panes and agents as PanesDeps reads them.
func closePanesListing(l *closepanes.Lists) closepanes.Listing {
	var out closepanes.Listing
	for _, p := range l.Panes() {
		out.Panes = append(out.Panes, p.Pane)
	}
	agents, ok := l.Agents()
	for _, a := range agents {
		out.Agents = append(out.Agents, closepanes.ListedAgent{Pane: a.Pane, Name: a.Name})
	}
	out.AgentsOK = ok
	return out
}
