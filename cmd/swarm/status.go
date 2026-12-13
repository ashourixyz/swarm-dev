package main

// status.go is the wiring of swarm.sh status: statusDeps fills internal/status.Report's Deps, the
// reads bin/lib/merge.sh's status_report made in bash. The Stacked section's reads have their own
// wiring (stacked.go), which the run's wire hands its window and agents file. The status entry
// (status_cmd.go) runs it.
//
// The report's start makes next's wire (next.go) for the run: it sets the report's deadline (its skip
// file TMPDIR/swarm-report.<pid>.<end>, made by the first read the deadline cuts) and reads the board
// once into a snapshot, as report_start did. Every read after it goes through that one wire, in
// status_report's order:
//   - herdr's agent list, once, under the deadline, kept in the agents file the bridged reads answer
//     `herdr agent list` from;
//   - the no-agent lines over that list (no_agent.go), with no second list, and a ps read only when a
//     story may have lost its agent;
//   - herdr's pane list; then, for the Agents rows, claude agents once (the _lead-reads claude-agents
//     kind), this project's panes once, pane_check on each of those panes the agent list names, in one
//     bash start (the _next-reads pane-check kind), herdr's workspace and tab lists, each once, and
//     statusagents' rows in process;
//   - the Upgrade block (the upgrade-status kind), given claude agents' listing in a file;
//   - Waiting on you: next's waiting_on_user rows, then questionwaits' question: rows;
//   - Next: next's lines, handed status's no-agent lines so its step reads neither herdr's list nor ps
//     again, then the idle: lines and the bottleneck line given the step.
//
// Each herdr list and the claude read is bounded by the time the report has left: one the deadline
// cuts, or that would start past it, is named in the skip file, as report_read named it. The bridged
// bash reads get the deadline, the skip file and the agents file through next's bridgeEnv, and cut
// their own reads at the deadline. The report's end removes the agents file, the skip file and the
// sessions file, and ends the snapshot. The entry's signal catch removes the same three files (remove),
// from a goroutine of its own, so the wire sets each of their names under its lock.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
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
	statusClaudeName        = "claude agents"
)

// statusSessionsTemp starts the name of the file claude agents' listing goes to for upgrade-status,
// under TMPDIR.
const statusSessionsTemp = "/swarm-status-sessions"

// errStatusCut is a read the deadline cut, or that would have started past it.
var errStatusCut = errors.New("the report's deadline passed")

// statusIn is what status reads beyond the frame: its argument (--all lists the blocked rows), and
// the two bash constants no_agent_from hands _no-agent-lines, NO_AGENT_ASKS and STARTS_PER_REVIEW,
// which the entry is given, as _lead-queue is.
type statusIn struct {
	all       string
	asks      []string
	perReview int
}

// errStatusEnded is start's error once the report's files were removed: a signal ended the run first.
var errStatusEnded = errors.New("the report was ended before it started")

// statusWire is one status run: the call, what status was given, next's wire once the report starts,
// herdr's agent list's file and claude agents' listing file (each "" until read, and when the read
// failed). mu guards w, the two file names and removed, which remove reads from the signal catch's
// goroutine. stepErr is next's step that could not be worked out, and halt, when the entry sets it,
// stops what the report prints from there on.
type statusWire struct {
	c        *call
	in       statusIn
	mu       sync.Mutex
	w        *nextWire
	agents   string
	sessions string
	removed  bool
	stepErr  error
	halt     func()
}

// statusDeps is internal/status.Report's Deps for one status run over c. The reads run through the wire
// the report's Start makes.
func statusDeps(c *call, in statusIn) status.Deps {
	return (&statusWire{c: c, in: in}).deps()
}

// deps is internal/status.Report's Deps over s, Stacked's reads through stackedDeps.
func (s *statusWire) deps() status.Deps {
	return status.Deps{
		HerdrEnv: nextHerdrEnv(), All: s.in.all, Times: nextReportTimes(),
		Start: s.start, End: s.end, Store: s.c.store, Now: clock.Real,
		AgentList: s.agentList, NoAgent: s.noAgent, PaneList: s.paneList, Rows: s.rows, Upgrade: s.upgrade,
		Stacked: s.stacked, Waiting: s.waiting, Questions: s.questions, Next: s.next, Idle: s.idle,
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

// end is report_cleanup: the agents file, the skip file and the sessions file go, and the snapshot
// ends.
func (s *statusWire) end() {
	s.remove()
	if s.w != nil && s.w.snap != nil {
		s.w.snap.drop()
	}
}

// remove deletes the agents file, the skip file and the sessions file, once: end runs it, and so does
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
	for _, f := range []string{s.agents, s.w.window.SkipFile, s.sessions} {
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

// rows is the Agents rows: claude agents' listing, the pane checks, herdr's workspace and tab lists,
// then statusagents' rows over them all. Rows that cannot be drawn say why on stderr and give none,
// where _status-agents' die stopped bash's status.
func (s *statusWire) rows(agents, panes string) string {
	sessions := s.claude()
	own := s.w.ownPanes()
	// A pane check that fails leaves the pane files as they were, as status_report dropped its output.
	_ = statusArmsPaneCheck(s.reads, statusOwnAgents(agents, own))
	// The workspace and tab lists only label the rows, so they come after the pane checks.
	workspaces, err := s.list(statusWorkspaceListName, herdr.Runner{Ctx: s.c.ctx}.Workspaces)
	if err != nil {
		workspaces = ""
	}
	tabs, err := s.list(statusTabListName, herdr.Runner{Ctx: s.c.ctx}.Tabs)
	if err != nil {
		tabs = ""
	}
	ownSet := make(map[string]bool, len(own))
	for _, p := range own {
		ownSet[p] = true
	}
	in := statusagents.Input{
		State: s.c.frame.project + nextTabRecords, All: s.in.all == statusagents.AllFlag,
		Log: s.c.frame.agentsLog, Projects: s.c.frame.claudeProjects, Own: ownSet,
		Agents: agents, Panes: panes, Workspaces: workspaces, Tabs: tabs,
		Sessions: sessions, HasList: true, // a failed claude read is handed over as "", as bash's || sessions="" did
		End: s.w.window.End, SkipFile: s.w.window.SkipFile,
	}
	text, err := statusagents.Report(statusagents.Deps{Store: s.c.store, Runner: herdr.Runner{Ctx: s.c.ctx}, Now: clock.Real}, in)
	if err != nil {
		s.w.warnNow(nextWarnHead + "_status-agents: " + err.Error())
		return ""
	}
	return text
}

// claude is claude agents' listing, read once, "" when the read failed or the deadline cut it. The
// read gets the seconds the report has left, and the bash's within cuts it there and kills claude's
// group; the bridge is bounded at the deadline plus nextBridgeGrace, as next's bash reads are, so only
// a bash that hangs past its own cut is killed from here (a kill from here would leave claude, in a
// group of its own, running). An answer that comes past the deadline is dropped, as report_read's
// within @<deadline> never gave one, and the read is named in the skip file, as is one that would
// start past it.
func (s *statusWire) claude() string {
	left, ok := s.w.window.Left(clock.Real())
	end, err := releaseReadsDeadline(s.w.window.End)
	if !ok || err != nil {
		s.w.cut(statusClaudeName)
		return ""
	}
	ctx, cancel := context.WithDeadline(s.c.readCtx(), end.Add(nextBridgeGrace))
	defer cancel()
	run := func(stdin io.Reader, stdout io.Writer, args ...string) int {
		rc := *s.w.c
		// A failed read says nothing, as bash's claude_agents sent claude's stderr to /dev/null and its
		// caller dropped the failure.
		rc.stdin, rc.stderr = stdin, io.Discard
		return rc.bridgeWithin(ctx, stdout, leadLinesReadsArm, args...)
	}
	listing, err := leadReadsClaudeAgents(run, int(math.Ceil(left.Seconds())))
	if _, inTime := s.w.window.Left(clock.Real()); !inTime {
		s.w.cut(statusClaudeName)
		return ""
	}
	if err != nil {
		return ""
	}
	// A listing upgrade-status cannot be handed reads there as a claude call that failed.
	if f, err := s.w.base.CreateTemp(nextTmpDir()+statusSessionsTemp, []byte(listing)); err == nil {
		s.mu.Lock()
		s.sessions = f
		s.mu.Unlock()
	}
	return listing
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

// reads is the runner status's bash reads go through: `_next-reads <args...>` with next's bridgeEnv
// (the agents file, the report's deadline and its skip file). The bridge sets no deadline of its own:
// the bash cuts each read it makes at the report's.
func (s *statusWire) reads(stdout io.Writer, args ...string) int {
	s.w.c.bridgeEnv = s.w.bridgeEnv()
	return s.w.c.swarm(stdout, "_"+nextReadsForm, args...)
}

// upgrade is upgrade_status' block, given claude agents' listing in its file.
func (s *statusWire) upgrade(string) string {
	lines, err := statusArmsUpgradeStatus(s.reads, s.sessions)
	if err != nil || len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// stacked is stacked_lines: internal/stacked's lines over stackedDeps, through the run's wire (the
// snapshot), under the report's window, the builder states read with herdr's one list from its file.
func (s *statusWire) stacked() string {
	return strings.Join(stacked.Lines(stackedDeps(s.w.c, s.w.window, s.w.agents)), "\n")
}

// waiting is waiting_on_user's rows over the snapshot, its read errors on stderr.
func (s *statusWire) waiting() string {
	rows, err := s.w.wait().WaitingOnUser("", false)
	s.w.warn(err)
	s.w.flush()
	return strings.Join(rows, "\n")
}

// questions is question_waits: questionwaits' rows over the agent list, with question_minutes and the
// lead's stuck and seen files where the lead queue's prompt: lines read them.
func (s *statusWire) questions(agents string) string {
	project := s.c.frame.project
	minutes, _ := strconv.Atoi(s.c.frame.setting(nextPromptsMinutesKey)) // one that is not a number waits 0 minutes, as next's prompt: lines read it
	rows, err := questionwaits.Questions(questionwaits.Input{
		Store: s.w.base, Agents: []byte(agents), Own: strings.Join(s.w.ownPanes(), "\n"), Roles: nextPromptsRoles,
		AgentsLog: s.c.frame.agentsLog, Projects: s.c.frame.claudeProjects,
		Stuck: project + promptLinesStuck, Seen: project + promptLinesSeen, Minutes: minutes,
	})
	if err != nil {
		s.w.warnNow(nextWarnHead + err.Error())
		return ""
	}
	return strings.Join(rows, "\n")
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

// bottleneck is lead_bottleneck given the step and the idle lines, over the run's one agent list, and
// nothing after a step that could not be worked out.
func (s *statusWire) bottleneck(step, idle, _ string) string {
	if s.stepErr != nil {
		return ""
	}
	return strings.Join(s.w.bottleneck(step, nextLines(idle)), "\n")
}
