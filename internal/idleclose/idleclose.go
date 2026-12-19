// Package idleclose is close_idle_wait (bin/lib/lifecycle.sh), the waiter close_when_idle starts
// detached as `swarm.sh _close-when-idle <name> <pane> <pid>`. Once <pid> has exited it closes a
// retired review agent's pane, or a conductor whose Finish PR merged, when the agent's turn has ended
// and, for a conductor, the lead has collected its report. Nothing here runs yet: cmd/swarm's
// runCloseWhenIdle wires Wait to the adapters and the frame, and close-idle-switch registers it.
package idleclose

import (
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// ErrUsage is close_idle_wait's die for a missing name or pane, or a pid that is not all digits.
var ErrUsage = errors.New("usage: swarm.sh _close-when-idle <name> <pane> <pid>")

// conductorPrefix starts a conductor's name; conductorRecord is the name start_agent records a
// conductor's pane under in its tab record.
const (
	conductorPrefix = "conduct-"
	conductorRecord = "conductor"
)

// A retired review agent's record name: <name> cut at retiredCut characters and -done, or cut at
// retiredCutN and -done2 to -done9, as retire_agent names it within herdr's 32.
const (
	retiredCut  = 27
	retiredCutN = 26
	retiredTail = "-done"
	retiredMin  = '2'
	retiredMax  = '9'
)

// The words a poll reads beyond the session's own: herdr answers for the agent (herdrState, and
// herdrPrefix before herdr's status, herdrDone one of them), a busy conductor between turns, and one
// whose report the lead has not collected.
const (
	herdrState       = "herdr"
	herdrPrefix      = "herdr:"
	stateBetween     = "between"
	stateUncollected = "uncollected"
	herdrDone        = "done"
)

// The keys herdr's agent list must hold, d['result']['agents'], to parse as one.
const (
	listResult = "result"
	listAgents = "agents"
)

// stateFiles is bash's "${STATE_DIR}"/*: every tab record file, no dot name.
const stateFiles = "*"

// PaneEnd is how close_pane ended for a retired review agent's pane.
type PaneEnd int

const (
	// PaneClosed is a pane closed, or found gone, and its record dropped.
	PaneClosed PaneEnd = iota
	// PaneNoRecord is close_pane's return 1: no tab record holds the pane any more.
	PaneNoRecord
	// PaneKept is CLOSE_PANE_KEPT set: herdr could not list its tab or close it, so pane and record stay.
	PaneKept
)

// Closers is what Wait closes with, the contract close-panes-wire builds to.
type Closers struct {
	// Shut is shut_agent <name> run as the waiter runs it, in a subshell under set -e with
	// CLOSE_PANE_KEPT cleared: true only when it ran to its end with no pane kept.
	Shut func(name string) bool
	// ClosePane is close_pane <pane> <who>, printing what close_pane prints. Its error is a die inside
	// it, which ends the waiter there, as bash's die did.
	ClosePane func(pane, who string) (PaneEnd, error)
}

// Deps are a wait's reads, writes and clock. StateDir is STATE_DIR, ClosingDir CLOSING_DIR and
// AgentsLog AGENTS_LOG. Self is the pid close_when_idle wrote to <name>.pid: the parent swarm.sh's.
// IdleSecs, CmdSecs and Poll are CLOSE_IDLE_SECONDS, CLOSE_CMD_SECONDS and CLOSE_IDLE_POLL, from the
// frame. Now and Sleep are the clock (clock.Real, and clock.Sleep: bash's poll is a plain sleep, not
// nap, so the sleep scale does not reach it). Out is the waiter's log.
type Deps struct {
	Closers
	Store      iface.Store
	Out        io.Writer
	Now        func() time.Time
	Sleep      func(time.Duration)
	StateDir   string
	ClosingDir string
	AgentsLog  string
	Self       int
	IdleSecs   int
	CmdSecs    int
	Poll       time.Duration
	// ClaudeAgents is `claude agents --json`; its error is a call that failed.
	ClaudeAgents func() ([]byte, error)
	// Agents is `herdr agent list`; its error is a call that failed.
	Agents func() ([]byte, error)
	// HerdrStatus is list_field <agent> agent_status over list, closepanes' HerdrStatus: "" for no
	// agent of that name in the project's panes, and for a list list_field cannot read.
	HerdrStatus func(list []byte, agent string) string
	// Between is between_turns <name>: herdr reads the conductor done or idle, and its session log
	// shows its turn ended with only its own swarm.sh waits live (bgtasks.Between).
	Between func(name string) bool
	// ConductEpic is `_conduct-epic <name>`: the epic a conductor's name, maybe cut, is for.
	ConductEpic func(name string) string
	// ConductorReport is boardstate.ConductorReport for the conductor called name.
	ConductorReport func(name string) string
	// ReportCollected is next's ConductDeps.ReportCollected.
	ReportCollected func(name, report string, tried bool) bool
	// Event is record_event close-when-idle <name> <outcome>.
	Event func(name, outcome string)
}

// idleWaiter is one wait on name's pane, with the words its lines use for the agent's kind.
type idleWaiter struct {
	d                 Deps
	name, pane, pid   string
	conductor         bool
	full, how, cmd    string
	idleSecs, cmdSecs string
}

// Wait is close_idle_wait <name> <pane> <pid>. While <pid> runs it reads nothing, and leaves the pane
// open with a line once CmdSecs have passed. Then every Poll it reads the pane's record, the agent's
// state (its session's first; herdr's only where the session says herdr or gone) and prints `read
// <state>`. An idle, between or done agent, or one herdr no longer has, is closed: a review pane by
// ClosePane, a conductor by Shut once its report is collected under its name or its full
// conduct-<epic>. A record naming another agent stops it with nothing closed; IdleSecs after <pid>
// exited it leaves the pane open, naming the state. Each close and each left open goes to Event. On
// its way out it removes <name>.pid while that holds Self. Its errors are ErrUsage and ClosePane's.
func Wait(d Deps, name, pane, pid string) error {
	if name == "" || pane == "" || !idleDigits(pid) {
		return ErrUsage
	}
	w := newIdleWaiter(d, name, pane, pid)
	if err := w.loop(); err != nil {
		return err
	}
	w.dropPid()
	return nil
}

// idleDigits is bash's =~ ^[0-9]+$.
func idleDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func newIdleWaiter(d Deps, name, pane, pid string) *idleWaiter {
	w := &idleWaiter{d: d, name: name, pane: pane, pid: pid, idleSecs: strconv.Itoa(d.IdleSecs),
		cmdSecs: strconv.Itoa(d.CmdSecs), how: "close its pane " + pane + " with swarm.sh tidy --yes",
		cmd: "the command that retired it"}
	if strings.HasPrefix(name, conductorPrefix) {
		w.conductor, w.how, w.cmd = true, "close it with swarm.sh close "+name, "the merge that landed its Finish PR"
		// herdr holds a long epic's conductor cut at 32, and the lead's close names it in full.
		w.full = conductorPrefix + d.ConductEpic(name)
	}
	return w
}

// loop polls until a close, a left open or a record naming another agent ends it.
func (w *idleWaiter) loop() error {
	limit := w.now() + int64(w.d.CmdSecs)
	var end int64
	ended := false
	for {
		if w.alive() {
			if w.now() >= limit {
				w.d.Event(w.name, "left open: "+w.cmd+" (pid "+w.pid+") was still running "+w.cmdSecs+"s later; "+w.how+" once it is done")
				return nil
			}
		} else {
			if !ended {
				end, ended = w.now()+int64(w.d.IdleSecs), true
			}
			if done, err := w.poll(end); done || err != nil {
				return err
			}
		}
		w.d.Sleep(w.d.Poll)
	}
}

// now is bash's SECONDS, in whole epoch seconds, as its time(NULL) counts them.
func (w *idleWaiter) now() int64 { return w.d.Now().Unix() }

// alive is kill -0 <pid>; a pid too long for an int names no process.
func (w *idleWaiter) alive() bool {
	n, err := strconv.Atoi(w.pid)
	return err == nil && w.d.Store.Alive(n)
}

// poll is one look once <pid> has exited: true when the wait is over.
func (w *idleWaiter) poll(end int64) (bool, error) {
	who := w.recorded()
	if w.conductor && who != conductorRecord {
		w.say("pane " + w.pane + " is no longer recorded as " + w.name + "'s (its record says '" + who + "'), so nothing was closed")
		return true, nil
	}
	if !w.conductor && !idleRetired(w.name, who) {
		w.say("pane " + w.pane + " is no longer recorded as retired " + w.name + " (its record says '" + who + "'), so nothing was closed")
		return true, nil
	}
	state := w.state(who)
	w.say("read " + state)
	if idleFinished(state) {
		if !w.conductor {
			return true, w.closePane(who)
		}
		if w.collected() {
			w.shut()
			return true, nil
		}
		state = stateUncollected
	}
	if w.now() < end {
		return false, nil
	}
	w.leftOpen(state)
	return true, nil
}

// idleRetired is whether who is the record retire_agent gives a review agent called name.
func idleRetired(name, who string) bool {
	if who == idleCut(name, retiredCut)+retiredTail {
		return true
	}
	n, ok := strings.CutPrefix(who, idleCut(name, retiredCutN)+retiredTail)
	return ok && len(n) == 1 && n[0] >= retiredMin && n[0] <= retiredMax
}

// idleCut is bash's ${s:0:n}: s's first n characters.
func idleCut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// idleFinished is the case arm that closes: idle, between, herdr's idle or done, or no agent in herdr.
func idleFinished(state string) bool {
	return slices.Contains([]string{sessions.StateIdle, stateBetween, herdrPrefix + sessions.StateIdle,
		herdrPrefix + herdrDone, herdrPrefix}, state)
}

// recorded is `awk -v p=<pane> 'NF == 2 && $1 == p { print $2 }' "${STATE_DIR}"/* | sort -u` under
// pipefail: each name a record gives the pane, once each in byte order, one a line. No record file,
// or one that cannot be read (a folder among them), fails awk, and gives "".
func (w *idleWaiter) recorded() string {
	paths, err := w.d.Store.Glob(w.d.StateDir, stateFiles)
	if err != nil || len(paths) == 0 {
		return ""
	}
	var names []string
	for _, p := range paths {
		data, err := w.d.Store.ReadFile(p)
		if err != nil {
			return ""
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
			if len(f) == 2 && f[0] == w.pane && !slices.Contains(names, f[1]) {
				names = append(names, f[1])
			}
		}
	}
	slices.Sort(names)
	return strings.Join(names, "\n")
}

// state is the agent's state: its session's word, herdr's status as herdr:<status> where the session
// says herdr or gone, and a busy conductor between turns read as between.
func (w *idleWaiter) state(who string) string {
	state := w.session()
	if state == herdrState || state == sessions.StateGone {
		agent := who
		if w.conductor {
			agent = w.name
		}
		state = w.herdr(agent)
	}
	if w.conductor && state == sessions.StateBusy && w.d.Between(w.name) {
		state = stateBetween
	}
	return state
}

// session is session_state <name>: herdr with no Claude session recorded, else SessionState's status,
// with ": <waitingFor>" after it when there is one. A list Claude Code fails to give reads as "".
func (w *idleWaiter) session() string {
	listing, err := w.d.ClaudeAgents()
	if err != nil {
		listing = nil
	}
	sid := sessions.Sessions{Store: w.d.Store}.SessionID(w.d.AgentsLog, w.name)
	st, ok := sessions.SessionState(sid, string(listing))
	if !ok {
		return herdrState
	}
	if st.Why != "" {
		return st.Status + ": " + st.Why
	}
	return st.Status
}

// herdr is herdr:<agent's status> over one herdr agent list. A list herdr fails to give, or one that
// does not parse, is herdr:unknown, never no agent.
func (w *idleWaiter) herdr(agent string) string {
	list, err := w.d.Agents()
	if err != nil || !idleListParses(list) {
		return herdrPrefix + sessions.StateUnknown
	}
	return herdrPrefix + w.d.HerdrStatus(list, agent)
}

// idleListParses is bash's json read of d['result']['agents'] succeeding: list is JSON whose
// result is an object holding agents.
func idleListParses(list []byte) bool {
	v, err := pyjson.Decode(list)
	top, ok := v.(pyjson.Object)
	if err != nil || !ok {
		return false
	}
	r, _ := top.Get(listResult)
	result, ok := r.(pyjson.Object)
	if !ok {
		return false
	}
	_, ok = result.Get(listAgents)
	return ok
}

// collected is report_collected tried, under the conductor's name or its full conduct-<epic>.
func (w *idleWaiter) collected() bool {
	report := w.d.ConductorReport(w.name)
	return w.d.ReportCollected(w.name, report, true) || w.d.ReportCollected(w.full, report, true)
}

// shut closes the conductor as collect's close does, and logs how that went.
func (w *idleWaiter) shut() {
	if w.d.Shut(w.name) {
		w.d.Event(w.name, "closed (pane "+w.pane+")")
		return
	}
	w.d.Event(w.name, "left open: its pane "+w.pane+" could not be closed (see .swarm/closing/"+w.name+".log); "+w.how)
}

// closePane closes the retired review agent's pane, and logs how that went.
func (w *idleWaiter) closePane(who string) error {
	end, err := w.d.ClosePane(w.pane, who)
	switch {
	case err != nil:
		return err
	case end == PaneNoRecord:
		w.say("pane " + w.pane + " left its tab record while it was closed, so nothing was closed")
	case end == PaneKept:
		w.d.Event(w.name, "left open: herdr could not close its pane "+w.pane+"; close it with swarm.sh tidy --yes")
	default:
		w.d.Event(w.name, "closed (pane "+w.pane+")")
	}
	return nil
}

// leftOpen logs the pane left open IdleSecs after <pid> exited, naming the state that kept it.
func (w *idleWaiter) leftOpen(state string) {
	if state == stateUncollected {
		w.d.Event(w.name, "left open: its report was still not collected "+w.idleSecs+"s after "+w.cmd+" exited; collect it, and its close closes it")
		return
	}
	w.d.Event(w.name, "left open: it was still "+strings.TrimPrefix(state, herdrPrefix)+" "+w.idleSecs+"s after "+w.cmd+" exited; "+w.how+" once it is done")
}

// dropPid is the waiter's last step: <name>.pid removed while it holds Self, as $(cat) reads it.
func (w *idleWaiter) dropPid() {
	path := w.d.ClosingDir + "/" + w.name + ".pid"
	data, err := w.d.Store.ReadFile(path)
	if err != nil || strings.TrimRight(string(data), "\n") != strconv.Itoa(w.d.Self) {
		return
	}
	_ = w.d.Store.Remove(path)
}

// say prints one line to the waiter's log, as echo does; a log that fails to take it changes nothing.
func (w *idleWaiter) say(line string) { _, _ = io.WriteString(w.d.Out, line+"\n") }
