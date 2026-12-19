package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/idleclose"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// closeIdleEvent is the command the waiter's events.tsv lines carry, as record_event close-when-idle.
const closeIdleEvent = "close-when-idle"

// closeIdleDone is herdr's status, beside idle, of an agent whose turn is over.
const closeIdleDone = "done"

// closeIdleWait bounds each herdr agent list and claude agents --json the waiter reads, as
// HERDR_LIST_WAIT (bin/lib/merge.sh) bounds a list; bash's waiter read both with no bound.
const closeIdleWait = 30 * time.Second

// runCloseWhenIdle is `_close-when-idle <name> <pane> <pid>`, close_when_idle's waiter
// (bin/lib/lifecycle.sh): require_herdr's die outside a herdr pane, then idleclose.Wait over args,
// each missing one empty and any past the third ignored, closing with closers. Its log is stdout, as
// close_when_idle sends the waiter's to CLOSING_DIR/<name>.log. The pid the waiter's pid file must
// hold is its parent's: binary_run runs the binary as a job of the swarm.sh whose pid close_when_idle
// wrote there, and sends it each TERM, HUP and INT that pid gets (BINARY_RELAY_ENTRIES in
// bin/lib/binary.sh). Wait's usage die, and a die in ClosePane, exit 1 as die() does; a frame
// without the close fields exits exitUsage.
func runCloseWhenIdle(c *call, args []string, closers idleclose.Closers) int {
	if c.frame.env["HERDR_ENV"] != "1" {
		return c.die(1, tellNoHerdr)
	}
	d, err := closeIdleDeps(c, closers)
	if err != nil {
		return c.die(exitUsage, "_close-when-idle: "+err.Error())
	}
	var a [3]string
	copy(a[:], args)
	if err := idleclose.Wait(d, a[0], a[1], a[2]); err != nil {
		return c.die(1, err.Error())
	}
	return 0
}

// closeIdleDeps fills Wait's Deps from the frame and the adapters: herdr and claude from PATH, each
// call bounded by closeIdleWait, the session's state through internal/sessions, `_conduct-epic`
// through the bridge, and the report's path and collect read through boardstate and next in process.
func closeIdleDeps(c *call, closers idleclose.Closers) (idleclose.Deps, error) {
	d, err := closeIdleFrame(c)
	if err != nil {
		return d, err
	}
	runner := herdr.Runner{}
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	collect := next.ConductDeps{Store: c.store, EventsLog: c.frame.eventsLog}
	epic := func(name string) string { return closeIdleConductEpic(c, name) }
	d.Closers, d.Store, d.Out, d.AgentsLog = closers, c.store, c.stdout, c.frame.agentsLog
	d.Now, d.Sleep, d.Self = clock.Real, clock.Sleep, os.Getppid()
	d.ClaudeAgents = func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), closeIdleWait)
		defer cancel()
		return runner.ClaudeAgents(ctx)
	}
	d.Agents = func() ([]byte, error) { return runner.Agents(closeIdleWait) }
	d.HerdrStatus = func(list []byte, agent string) string { return closeIdleStatus(c, d.StateDir, list, agent) }
	d.Between = func(name string) bool { return closeIdleBetween(c, runner, s, d.StateDir, name) }
	d.ConductEpic = epic
	d.ConductorReport = func(name string) string { return boardstate.ConductorReport(c.frame.project, epic, name) }
	d.ReportCollected = collect.ReportCollected
	d.Event = func(name, outcome string) { _ = log.Append(clock.Real(), closeIdleEvent, name, outcome) }
	return d, nil
}

// closeIdleFrame is Deps with the frame's STATE_DIR, CLOSING_DIR, CLOSE_IDLE_SECONDS,
// CLOSE_CMD_SECONDS and CLOSE_IDLE_POLL, or the first of them binary_run did not hand over.
func closeIdleFrame(c *call) (idleclose.Deps, error) {
	var d idleclose.Deps
	var err error
	if d.StateDir, err = c.frame.stateDir(); err != nil {
		return d, err
	}
	if d.ClosingDir, err = c.frame.closingDir(); err != nil {
		return d, err
	}
	if d.IdleSecs, err = c.frame.closeIdleSeconds(); err != nil {
		return d, err
	}
	if d.CmdSecs, err = c.frame.closeCmdSeconds(); err != nil {
		return d, err
	}
	d.Poll, err = c.frame.closeIdlePoll()
	return d, err
}

// closeIdleStatus is list_field <agent> agent_status over list: the status of this project's agent
// called agent, "" for none, and for a list list_field cannot read, as its `|| true` gave.
func closeIdleStatus(c *call, state string, list []byte, agent string) string {
	v, err := agentnames.Field(list, agentnames.OwnPanes(c.store, state), agentnames.Query{Name: agent, Field: agentnames.FieldStatus})
	if err != nil {
		return ""
	}
	return v
}

// closeIdleBetween is between_turns <name> with no status or session given: herdr's status and pane
// for name, then tellCheckBetween's read of the session upgrade_sid finds, which no task but a swarm.sh
// wait passes, at any age. Each of the three reads herdr's list afresh, as bash's did, the last two only
// when the status is done or idle. A list herdr fails to give reads as not between, or as no pane or
// session.
func closeIdleBetween(c *call, runner herdr.Runner, s sessions.Sessions, state, name string) bool {
	own := agentnames.OwnPanes(c.store, state)
	field := func(want string) string {
		list, _ := runner.Agents(closeIdleWait)
		v, _ := agentnames.Field(list, own, agentnames.Query{Name: name, Field: want})
		return v
	}
	status := field(agentnames.FieldStatus)
	if status != sessions.StateIdle && status != closeIdleDone {
		return false
	}
	pane := field(agentnames.FieldPane)
	list, _ := runner.Agents(closeIdleWait)
	return tellCheckBetween(c, runner, s, list, pane, name, status, false)
}

// closeIdleConductEpic is conduct_epic <name> through the `_conduct-epic` arm: what it printed, less
// its trailing newlines, as $( ) takes it; a failed arm gives what it printed before it failed.
func closeIdleConductEpic(c *call, name string) string {
	var out bytes.Buffer
	_ = c.swarm(&out, "_conduct-epic", name)
	return strings.TrimRight(out.String(), "\n")
}
