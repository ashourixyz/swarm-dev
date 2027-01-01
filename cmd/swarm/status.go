package main

// status.go is the wiring of swarm.sh status: statusWire's deps fills internal/status.Report's Deps, the
// reads bin/lib/merge.sh's status_report made in bash. The Stacked section's reads have their own
// wiring (stacked.go), which the run's wire hands its window and agents file. The status entry
// (status_cmd.go) runs it.
//
// The report's start makes next's wire (next.go) for the run: it sets the report's deadline (its skip
// file TMPDIR/swarm-report.<pid>.<end>, made by the first read the deadline cuts) and reads the board
// once into a snapshot, as report_start did. Every read after it goes through that one wire, in
// status_report's order:
//   - herdr's agent list, once, under the deadline, kept in the agents file the pane checks and the
//     bridged reads answer `herdr agent list` from;
//   - the no-agent lines over that list (no_agent.go), with no second list, and a ps read only when a
//     story may have lost its agent;
//   - herdr's pane list; then, for the Agents rows, this project's panes once, claude agents once, a
//     pane check on each of those panes the agent list names and the Upgrade block's lines, given that
//     listing (status_arms.go); then herdr's workspace and
//     tab lists, each once, and statusagents' rows in process;
//   - the Upgrade block, the lines worked out before the Agents rows;
//   - Waiting on you: the rows swarm.sh waits prints (waitsRows in waits.go), their login: rows worked out
//     with the Agents rows, then one line that names that command;
//   - Next: next's lines, handed status's no-agent lines so its step reads neither herdr's list nor ps
//     again, then the idle: lines and the bottleneck line given the step.
//
// Each herdr list is bounded by the time the report has left: one the deadline cuts, or that would
// start past it, is named in the skip file, as report_read named it. The claude read and the pane
// checks are cut at the deadline and named there too. The bridged bash reads get the deadline, the skip
// file and the agents file through next's bridgeEnv, and cut their own reads at the deadline. The report's end
// removes the agents file and the skip file, and ends the snapshot. The entry's signal catch removes
// the same two files (remove), from a goroutine of its own, so the wire sets each of their names under
// its lock.

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/questionwaits"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/stacked"
	"github.com/redscaresu/swarm-dev/internal/status"
	"github.com/redscaresu/swarm-dev/internal/statusagents"
)

// The names a read the deadline cuts gets in the skip file, as report_wrappers named each:
// `herdr <first two words>` and `claude <first word>`.
const (
	statusPaneListName      = "herdr pane list"
	statusWorkspaceListName = "herdr workspace list"
	statusTabListName       = "herdr tab list"
)

// statusWaitingEnd closes the Waiting on you rows, which each PR leaves as not checked.
const statusWaitingEnd = "  swarm.sh waits prints this list alone"

// errStatusCut is a read the deadline cut, or that would have started past it.
var errStatusCut = errors.New("the report's deadline passed")

// statusIn is what status reads beyond the report: its argument (--all lists the blocked rows), the
// commands that may start an agent while they run (leadWaitAsks), and the frame's STARTS_PER_REVIEW.
type statusIn struct {
	all       string
	asks      []string
	perReview int
}

// errStatusEnded is start's error once the report's files were removed: a signal ended the run first.
var errStatusEnded = errors.New("the report was ended before it started")

// statusWire is one status run: the call, what status was given, next's wire once the report starts,
// herdr's agent list's file ("" until read, and when the read failed), and the Upgrade block and the
// login: rows that rows worked out. mu guards w, the file name and removed, which remove reads from the signal
// catch's goroutine. stepErr is next's step that could not be worked out, and halt, when the entry sets
// it, stops what the report prints from there on.
type statusWire struct {
	c        *call
	in       statusIn
	mu       sync.Mutex
	w        *nextWire
	agents   string
	upgrades string
	logins   []waitsRow
	removed  bool
	stepErr  error
	halt     func()
	polled   bool // wait --lead's notification runs it each poll, so no read of the board's PRs runs git log
}

// deps is internal/status.Report's Deps over s, Stacked's reads through stackedDeps.
func (s *statusWire) deps() status.Deps {
	s.logins = statusWaitsNoPanes() // until rows reads them
	return status.Deps{
		HerdrEnv: nextHerdrEnv(), All: s.in.all, Times: nextReportTimes(),
		Start: s.start, End: s.end, Store: s.c.store, Now: clock.Real,
		AgentList: s.agentList, NoAgent: s.noAgent, PaneList: s.paneList, Rows: s.rows, Upgrade: s.upgrade,
		Stacked: s.stacked, Waiting: s.waiting, WaitingEnd: statusWaitingEnd, Next: s.next, Idle: s.idle,
		Bottleneck: s.bottleneck, Out: s.c.stdout, Err: s.c.stderr,
	}
}

// start is report_start: next's wire for the run, with the board read into its snapshot and the
// report's deadline set, as next sets its own. A run whose files a signal already removed starts no
// wire.
func (s *statusWire) start() (reportwindow.Window, error) {
	w, err := newNextWire(s.c, nextMode{bounded: true, snap: true})
	if err != nil {
		return reportwindow.Window{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.removed {
		return reportwindow.Window{}, errStatusEnded
	}
	s.w = w
	return w.window, nil
}

// end is report_cleanup: the agents file and the skip file go, and the snapshot ends.
func (s *statusWire) end() {
	s.remove()
	if s.w != nil && s.w.snap != nil {
		s.w.snap.drop()
	}
}

// remove deletes the agents file and the skip file, once: end runs it, and so does
// the entry's signal catch, from a goroutine of its own, so it reads only what mu guards. A file that
// cannot be removed is left: a temp file left behind changes no line of the report.
func (s *statusWire) remove() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.removed {
		return
	}
	s.removed = true
	if s.w == nil {
		return
	}
	for _, f := range []string{s.agents, s.w.window.SkipFile} {
		if f != "" {
			_ = s.w.base.Remove(f)
		}
	}
}

// agentList is herdr's agent list, read once through the wire, which the rest of the run shares.
func (s *statusWire) agentList() (string, error) {
	listing, ok := s.w.agentList()
	s.mu.Lock()
	s.agents = s.w.agents
	s.mu.Unlock()
	if !ok {
		return "", errors.New("herdr gave no agent list")
	}
	return listing, nil
}

// noAgent is no_agent_from over the agent list: _no-agent-lines' rules in process, with this
// project's panes, and an error when they could not check.
func (s *statusWire) noAgent(agents string) (string, error) {
	// Through the wire's call, whose store is the snapshot, so No agent reads the board Waiting and Next do.
	lines, err := noAgentLines(s.w.c, noAgentQuery{Listed: agents != "", Agents: []byte(agents), Own: s.w.ownPanes(),
		Asks: s.in.asks, PerReview: s.in.perReview})
	if err != nil {
		return "", err
	}
	return strings.Join(lines, "\n"), nil
}

// list is one herdr list read under the report's deadline: what it printed, its newlines at the end
// cut off, or an error. One the deadline cut, or that would start past it, is named in the skip file.
func (s *statusWire) list(name string, read func(time.Duration) ([]byte, error)) (string, error) {
	left, ok := s.w.window.Left(clock.Real())
	if !ok {
		s.w.cut(name)
		return "", errStatusCut
	}
	out, err := read(left)
	if err != nil {
		if _, ok := s.w.window.Left(clock.Real()); !ok {
			s.w.cut(name)
		}
		return "", err
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// paneList is `herdr pane list`.
func (s *statusWire) paneList() (string, error) {
	return s.list(statusPaneListName, herdr.Runner{Ctx: s.c.ctx}.Panes)
}

// rows is the Agents rows, and works out the login: rows from the same reads: claude agents' listing, the
// pane checks and the Upgrade block's lines,
// herdr's workspace and tab lists, then statusagents' rows over them all. Rows that cannot
// be drawn say why on stderr and give none, where a die stopped bash's status.
func (s *statusWire) rows(agents, panes string) string {
	own := s.w.ownPanes()
	sessions, claudeErr := s.w.claudeRead(s.c)
	if claudeErr != nil {
		sessions = ""
	}
	s.checkPanes(statusOwnAgents(agents, own))
	s.upgrades = s.upgradeLines(sessions)
	// The workspace and tab lists only label the rows, so they come after the pane checks.
	workspaces, err := s.list(statusWorkspaceListName, herdr.Runner{Ctx: s.c.ctx}.Workspaces)
	if err != nil {
		workspaces = ""
	}
	tabs, err := s.list(statusTabListName, herdr.Runner{Ctx: s.c.ctx}.Tabs)
	if err != nil {
		tabs = ""
	}
	in := s.agentsInput(agents, panes, sessions)
	in.Workspaces, in.Tabs = workspaces, tabs
	s.logins = s.loginRows(in, claudeErr)
	text, err := statusagents.Report(statusagents.Deps{Store: s.c.store, Runner: herdr.Runner{Ctx: s.c.ctx}, Now: clock.Real}, in)
	if err != nil {
		s.w.warnNow(nextWarnHead + "_status-agents: " + err.Error())
		return ""
	}
	return text
}

// agentsInput is what statusagents reads, over herdr's agent and pane lists and claude agents' listing ("" for
// one that failed). The workspace and tab lists, which only label the Agents rows, are left to rows.
func (s *statusWire) agentsInput(agents, panes, sessions string) statusagents.Input {
	own := map[string]bool{}
	for _, p := range s.w.ownPanes() {
		own[p] = true
	}
	return statusagents.Input{
		State: s.c.frame.project + nextTabRecords, All: s.in.all == statusagents.AllFlag,
		Log: s.c.frame.agentsLog, Projects: s.c.frame.claudeProjects, Own: own,
		Agents: agents, Panes: panes, Sessions: sessions, HasList: true,
		End: s.w.window.End, SkipFile: s.w.window.SkipFile,
	}
}

// statusAgent is one agent of herdr's list, as status_report's pane loop reads it.
type statusAgent struct {
	PaneID any `json:"pane_id"`
	Name   any `json:"name"`
}

// statusOwnAgents is each agent of the list in one of own's panes, with its name, in the list's order:
// the panes status_report ran pane_check on. A list that does not parse gives none, as the loop's
// `|| true` did, and an agent with no name gets no check, as pane_check returns at once for one.
func statusOwnAgents(agents string, own []string) []statusArmsPane {
	var list struct {
		Result struct {
			Agents []statusAgent `json:"agents"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(agents), &list) != nil {
		return nil
	}
	mine := make(map[string]bool, len(own))
	for _, p := range own {
		mine[p] = true
	}
	var out []statusArmsPane
	for _, a := range list.Result.Agents {
		pane, _ := a.PaneID.(string)
		name, _ := a.Name.(string)
		if name = strings.Trim(name, " \t"); name != "" && mine[pane] {
			out = append(out, statusArmsPane{Name: name, Pane: pane})
		}
	}
	return out
}

// upgrade is the Upgrade block, as rows worked it out: rows runs first.
func (s *statusWire) upgrade(string) string {
	return s.upgrades
}

// stacked is stacked_lines: internal/stacked's lines over stackedDeps, through the run's wire (the
// snapshot), under the report's window, the builder states read from herdr's one list.
func (s *statusWire) stacked() string {
	list, _ := s.agentList() // "" on a failed read, which leaves every builder unknown
	return strings.Join(stacked.Lines(stackedDeps(s.w.c, s.w.window, list)), "\n")
}

// waiting is the rows swarm.sh waits prints (waits.go), over the snapshot and the login: rows that rows
// worked out.
func (s *statusWire) waiting(agents string) string { return waitsText(s.waitsRows(agents)) }

// questionRows is question_waits: questionwaits' rows over the agent list, with question_minutes and the
// lead's stuck and seen files where the lead queue's prompt: lines read them.
func (s *statusWire) questionRows(agents string) []string {
	project := s.c.frame.project
	minutes, _ := strconv.Atoi(s.c.frame.setting(nextPromptsMinutesKey)) // one that is not a number waits 0 minutes, as next's prompt: lines read it
	rows, err := questionwaits.Questions(questionwaits.Input{
		Store: s.w.base, Agents: []byte(agents), Own: strings.Join(s.w.ownPanes(), "\n"), Roles: nextPromptsRoles,
		AgentsLog: s.c.frame.agentsLog, Projects: s.c.frame.claudeProjects,
		Stuck: project + promptLinesStuck, Seen: project + promptLinesSeen, Minutes: minutes,
	})
	if err != nil {
		s.w.warnNow(nextWarnHead + err.Error())
		return nil
	}
	return rows
}

// next is next_lines, handed the no-agent lines status read, so the step reads no herdr list and no ps
// of its own. A step that fails says why on stderr and ends the report there, as bash's status_report
// ended under set -e when next_lines failed: it gives no lines, halt stops the printing (so no Next
// section shows with no step in it), the idle check and the bottleneck line do not run, and the entry
// exits 1.
func (s *statusWire) next(noAgent string) string {
	lines, err := s.w.linesGiven(nextLines(noAgent))
	s.w.flush()
	if err != nil {
		s.w.warnNow(nextWarnHead + "next: the step could not be worked out: " + err.Error())
		s.stepErr = err
		if s.halt != nil {
			s.halt()
		}
		return ""
	}
	return strings.Join(lines, "\n")
}

// idle is idle_warned given the step: the idle: lines, or the check's warning on stderr and an error.
// After a step that could not be worked out it checks nothing.
func (s *statusWire) idle(step string) (string, error) {
	if s.stepErr != nil {
		return "", nil
	}
	lines, warning := s.w.idle().IdleWarned("", step)
	s.w.flush()
	if warning != nil {
		s.w.warnNow(warning.Error())
		return "", warning
	}
	return strings.Join(lines, "\n"), nil
}

// bottleneck is lead_bottleneck given next's lines and the idle lines, over the run's one agent list, and
// nothing after a step that could not be worked out.
func (s *statusWire) bottleneck(step, idle, _ string) string {
	if s.stepErr != nil {
		return ""
	}
	return strings.Join(s.w.bottleneck(step, nextLines(idle)), "\n")
}
