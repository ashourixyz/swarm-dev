package main

// lead_stuck.go holds _stuck-lines, the entry from bash's stuck_lines (bin/lib/lifecycle.sh): wait
// --lead's stuck: lines, one for each open story PR whose builder sits idle on findings it was told, or
// on a conflict, while the PR's head stays the same. The rules are internal/leadagents' stuck.go. With
// --agents-ok its stdin is the poll's herdr agent list, as `herdr agent list` printed it (LEAD_AGENTS);
// without it the poll has no list (LEAD_AGENTS_OK empty) and stdin is not read. leadStuckRun is the
// wiring, which the lead queue's _lead-queue (lead_queue.go) calls in-process. It hands StuckLines its reads:
//   - the lead's files under .swarm/lead/ (LEAD_PRS, LEAD_SEEN and pr-heads) and events.tsv through the
//     store, SWARM_STUCK_MINUTES from the environment, and the time from the clock;
//   - in-process: story_pr_rows (prqueue.StoryPRRows over next's wiring), no_agent_name
//     (agentnames.Cut), the builder's pane and herdr status in the poll's list (list_field over
//     own_panes), session_state (internal/sessions), bg_running (lead_plans.go's leadPlansBgRunning)
//     and the test run under the builder's pane (internal/testrun);
//   - review_pass, `claude agents --json` and `herdr pane process-info` through the _lead-reads bridge
//     (lead_reads.go). review_pass is asked of every open PR in one bash start, at the first question.
//     The claude read is made once a poll (leadStuckClaude), which the queue shares with its idle-builder:
//     lines, and the process info once for each pane, each only when a candidate gets that far.
//
// A review_pass read that fails fails the entry with exit 1, and it prints no line. So the queue fails
// as a die inside the bash's stuck_lines did, and wait --lead keeps LEAD_SEEN as the last good poll left it. A claude or
// process-info read that fails or runs past its bound reads as no answer and says nothing, as bash's
// reads did with their stderr dropped.

import (
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/testrun"
)

// leadStuckEntry is the entry, and leadStuckOKFlag its one flag: the poll read herdr's agent list.
const (
	leadStuckEntry  = "_stuck-lines"
	leadStuckOKFlag = "--agents-ok"
)

// leadStuckMinutesEnv is the variable the threshold is read from, and leadStuckMinutesDefault its value
// when unset or empty: how long a builder's pending findings or conflict may sit on an unchanged PR head
// before it gets a stuck: line.
const (
	leadStuckMinutesEnv     = "SWARM_STUCK_MINUTES"
	leadStuckMinutesDefault = 60
)

// leadStuckHeadsFile is the lead's file of each open story PR's head, when a poll first saw it and when
// its conflict was first seen (bash's LEAD_PR_HEADS), which StuckLines rewrites each poll.
const leadStuckHeadsFile = "pr-heads"

// The keys of herdr's agent list that list_field reads: {"result": {"agents": [{"name": ..., "pane_id": ...}]}}.
const (
	leadStuckResult = "result"
	leadStuckAgents = "agents"
	leadStuckName   = "name"
	leadStuckPane   = "pane_id"
)

func init() {
	register(leadStuckEntry, entry{needsFrame: true, run: leadStuck})
}

// leadStuck is the _stuck-lines entry: `_stuck-lines [--agents-ok]`, leadagents.StuckLines' lines, one
// a line, and exit 0. It exits 1 with one line when stdin cannot be read, SWARM_STUCK_MINUTES is not a
// whole number, or its review_pass read fails; exitUsage with any other argument.
func leadStuck(c *call) int {
	agentsOK := false
	switch {
	case len(c.args) == 1 && c.args[0] == leadStuckOKFlag:
		agentsOK = true
	case len(c.args) != 0:
		return c.die(exitUsage, leadStuckEntry+" takes "+leadStuckOKFlag+" or no argument, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	var list []byte
	if agentsOK {
		var err error
		if list, err = io.ReadAll(c.stdin); err != nil {
			return c.die(1, leadStuckEntry+": reading herdr's agent list: "+err.Error())
		}
	}
	w, err := leadPlansWire(c)
	if err != nil {
		return c.die(1, leadStuckEntry+": "+err.Error())
	}
	defer w.close(false)
	// The entry prints no PR line, so it names no unsettled conflict.
	stuck, err := leadStuckRun(c, w, list, agentsOK, 0, leadStuckNewClaude(c))
	w.flush()
	if err != nil {
		return c.die(1, leadStuckEntry+": "+err.Error())
	}
	return leadLinesPrint(c, stuck.Lines)
}

// leadStuckRun is the stuck wiring: leadagents.StuckLines with every read this file's header names, over
// the poll's herdr list (list, which reads only when agentsOK) and next's wiring w, which asks herdr for
// no list, with prsAt as LEAD_PRS_AT. It gives the lines and their PR URLs (STUCK_PRS, for the PR lines
// to skip) and the conflicts no earlier heads pass read (for the PR lines to hold back), or an error,
// with no lines, when SWARM_STUCK_MINUTES is not a whole number or the review_pass read failed.
// StuckLines has rewritten pr-heads by then, as bash's stuck_lines did on every poll.
// The claude read is claude's, which the queue shares with its idle-builder: lines.
func leadStuckRun(c *call, w *nextWire, list []byte, agentsOK bool, prsAt int64, claude *leadStuckClaude) (leadagents.Stuck, error) {
	minutes, err := leadStuckMinutes(os.Getenv(leadStuckMinutesEnv))
	if err != nil {
		return leadagents.Stuck{}, err
	}
	dir := c.frame.project + leadLinesDir
	prs := dir + leadLinesPRsFile
	// The board is read once, and only on a poll with a PR list, as bash ran story_pr_rows.
	var stories []prqueue.PRStory
	storiesRead := false
	board := func() []prqueue.PRStory {
		if !storiesRead {
			stories, storiesRead = leadLinesStories(w), true
		}
		return stories
	}
	passes := &leadLinesPasses{run: leadLinesReads(c), pairs: func() []leadReadsPair { return leadLinesPairs(c, prs, board()) }}
	agents := &leadStuckList{list: list, own: w.ownPanes}
	stuck := leadagents.StuckLines(leadagents.StuckDeps{
		Store: c.store, EventsLog: c.frame.eventsLog, LeadPRs: prs, PRHeads: dir + leadStuckHeadsFile,
		LeadSeen: dir + leadLinesSeenFile, Now: clock.Real().Unix(), Minutes: minutes, AgentsOK: agentsOK, PRsAt: prsAt,
		Rows: func() []string {
			data, _ := c.store.ReadFile(prs)
			return prqueue.StoryPRRows(board(), string(data), c.frame.agentKinds)
		},
		ReviewPass:   passes.pass,
		Name:         func(slug string) string { return agentnames.Cut(slug, report.AgentNameMax) },
		Pane:         agents.pane,
		ClaudeAgents: claude.read,
		State:        func(name, claude string) string { return leadStuckSession(c, name, claude) },
		AgentStatus:  agents.status,
		BgRunning:    func(name string) bool { return leadPlansBgRunning(c, name) },
		TestRun:      leadStuckTestRun(c),
	})
	if passes.err != nil {
		return leadagents.Stuck{}, passes.err
	}
	return stuck, nil
}

// leadStuckMinutes is the threshold from SWARM_STUCK_MINUTES's value v: leadStuckMinutesDefault when v
// is empty, else v as a whole number of minutes. bash read any other value as an arithmetic
// expression; the entry refuses it, so a threshold it cannot read stops the poll and says why.
func leadStuckMinutes(v string) (int, error) {
	if v == "" {
		return leadStuckMinutesDefault, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, errors.New(leadStuckMinutesEnv + " is " + strconv.Quote(v) + ", not a whole number of minutes")
	}
	return n, nil
}

// leadStuckSeconds is a read's bound as the whole seconds the bridge's within takes.
func leadStuckSeconds(bound time.Duration) int { return int(bound / time.Second) }

// leadStuckQuiet is the runner for the claude and process-info reads: leadLinesReads' bridge, with the
// arm's stderr dropped and no die file, so a read that fails or hangs says nothing and records no
// outcome, as bash's `2>/dev/null` reads did.
func leadStuckQuiet(c *call) leadReadsRunner {
	return func(stdin io.Reader, stdout io.Writer, args ...string) int {
		rc := *c
		rc.stdin, rc.stderr, rc.frame.dieFile = stdin, io.Discard, ""
		return rc.swarm(stdout, leadLinesReadsArm, args...)
	}
}

// leadStuckClaude is the poll's one `claude agents --json` read through run, made at the first ask
// within that ask's bound and kept for every later ask, whatever its bound.
type leadStuckClaude struct {
	run  leadReadsRunner
	out  string
	err  error
	done bool
}

// leadStuckNewClaude is a claude read not yet made, through leadStuckQuiet's runner.
func leadStuckNewClaude(c *call) *leadStuckClaude { return &leadStuckClaude{run: leadStuckQuiet(c)} }

// read is the claude read's output and error, the read made on the first call.
func (l *leadStuckClaude) read(bound time.Duration) (string, error) {
	if !l.done {
		l.done = true
		l.out, l.err = leadReadsClaudeAgents(l.run, leadStuckSeconds(bound))
	}
	return l.out, l.err
}

// leadStuckTestRun is stuck_test_run over leadStuckQuiet's runner: whether a test suite runs under
// pane's shell, with herdr's process info read within bound; a read that fails or hangs sees no run.
func leadStuckTestRun(c *call) func(pane string, bound time.Duration) bool {
	quiet := leadStuckQuiet(c)
	return func(pane string, bound time.Duration) bool {
		info, err := leadReadsProcessInfo(quiet, pane, leadStuckSeconds(bound))
		return err == nil && testrun.Running(info, herdr.Runner{})
	}
}

// The builder states the idle-builder: lines read as stuck: reads them: session_state's, or herdr's
// word after herdr: when no session answers.
const (
	leadStuckHerdrState = "herdr:"
	leadStuckHerdrDone  = "done"
	leadStuckClaudeWait = 10 * time.Second // stuck.go's stuckReadWait, the claude read's bound
)

// leadStuckIdle is the idle-builder: lines' builder-state read, as the stuck: lines read it: session_state
// over the poll's one claude read, or herdr's word in the poll's list when no session is recorded. It
// is idle for idle, herdr:idle and herdr:done, and an error for unknown and herdr:unknown, which keep
// the line the last poll saw. A claude read that failed is "", which session_state reads as unknown.
func leadStuckIdle(c *call, agents *leadStuckList, claude *leadStuckClaude, name string) (bool, error) {
	out, err := claude.read(leadStuckClaudeWait)
	if err != nil {
		out = ""
	}
	st := leadStuckSession(c, name, strings.TrimRight(out, "\n"))
	if st == sessionHerdr {
		st = leadStuckHerdrState + agents.status(name)
	}
	switch st {
	case sessions.StateIdle, leadStuckHerdrState + sessions.StateIdle, leadStuckHerdrState + leadStuckHerdrDone:
		return true, nil
	case sessions.StateUnknown, leadStuckHerdrState + sessions.StateUnknown:
		return false, errors.New("builder " + name + "'s state is " + st)
	}
	return false, nil
}

// leadStuckSession is `session_state <name> <claude>` over the poll's one claude read, as the
// _session-state entry prints it (session_state.go): the session's state, with ": <waitingFor>" after
// it when that is not empty, or herdr when no session is recorded for name. A claude read that failed
// is "", which SessionState reads as a failed read.
func leadStuckSession(c *call, name, claude string) string {
	st, ok := sessions.SessionState(sessions.Sessions{Store: c.store}.SessionID(c.frame.agentsLog, name), claude)
	switch {
	case !ok:
		return sessionHerdr
	case st.Why != "":
		return st.Status + ": " + st.Why
	}
	return st.Status
}

// leadStuckList is the poll's herdr list as list_field reads it, decoded once: own is own_panes, the
// panes this project opened, split on blanks.
type leadStuckList struct {
	list    []byte
	own     func() []string
	agents  []any
	decoded bool
}

// of is the agent list_field <name> reads its fields from: the first agent in the list whose name is
// name and whose pane_id is a string among own's panes, or nil for none. list_field's Python prints
// nothing when it raises: for a list that is no JSON or has no result.agents, agents that are not a
// list (an empty object or string reads as no agents), or an agent before the match that is no object.
func (l *leadStuckList) of(name string) pyjson.Object {
	if !l.decoded {
		l.decoded = true
		l.agents = leadStuckAgentList(l.list)
	}
	for _, e := range l.agents {
		a, isObj := e.(pyjson.Object)
		if !isObj {
			return nil
		}
		if n, _ := a.Get(leadStuckName); n != name {
			continue
		}
		p, _ := a.Get(leadStuckPane)
		if pane, isText := p.(string); isText && slices.Contains(l.own(), pane) {
			return a
		}
	}
	return nil
}

// pane is `list_field <name> pane_id`: the pane of the agent of finds, "" for none.
func (l *leadStuckList) pane(name string) string {
	p, _ := l.of(name).Get(leadStuckPane)
	s, _ := p.(string)
	return s
}

// status is `list_field <name> agent_status`: herdr's word for the agent of finds, as panes.PlanWord reads it
// (unknown for none given), and "" when there is no agent, as list_field prints nothing then. It is
// PlanWord and not panes.AgentState, which reads herdr's blocked as WAITING and a -done name as
// retired, where list_field gives herdr's word as it is.
func (l *leadStuckList) status(name string) string {
	a := l.of(name)
	if a == nil {
		return ""
	}
	return panes.PlanWord(a)
}

// leadStuckAgentList is d['result']['agents'] of herdr's list as a list to walk, none when Python
// raised on it or it holds nothing.
func leadStuckAgentList(list []byte) []any {
	v, err := pyjson.Decode(list)
	if err != nil {
		return nil
	}
	d, _ := v.(pyjson.Object)
	r, _ := d.Get(leadStuckResult)
	res, _ := r.(pyjson.Object)
	a, _ := res.Get(leadStuckAgents)
	agents, _ := a.([]any)
	return agents
}
