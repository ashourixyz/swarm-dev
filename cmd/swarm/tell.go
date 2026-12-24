package main

// The tell and _tell entries: swarm.sh tell, and the _tell that bash's tell_agent runs, through
// internal/tell, its Deps filled from the packages that port each of its rules (internal/tells,
// tellqueue, telldeliver, tellrounds, notes) and, for the rules still in bash, tell-arms' arms through
// the bridge. _conductor-note (conductor_note.go) runs the same tell in its own process.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadqueue"
	"github.com/redscaresu/swarm-dev/internal/notes"
	"github.com/redscaresu/swarm-dev/internal/paneagent"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/restart"
	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
	"github.com/redscaresu/swarm-dev/internal/tell"
	"github.com/redscaresu/swarm-dev/internal/telldeliver"
	"github.com/redscaresu/swarm-dev/internal/tellqueue"
	"github.com/redscaresu/swarm-dev/internal/tellrounds"
	"github.com/redscaresu/swarm-dev/internal/tells"
	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

const (
	tellUsage       = "usage: swarm.sh tell <slug> <kind> <file>"
	tellInnerUsage  = "usage: swarm.sh _tell [--herdr-wait <secs>] [--outcome-file <file>] <slug> <kind> <file>"
	tellWaitFlag    = "--herdr-wait"
	tellOutcomeFlag = "--outcome-file"
	// tellNoHerdr is require_herdr's die (bin/lib/agents.sh), word for word.
	tellNoHerdr = "not running inside a herdr pane (HERDR_ENV != 1)"
	// tellQueuedVar is a delivery from the queue's `<pane> <from> <token>`, read once and kept from every
	// start the tell makes.
	tellQueuedVar   = "SWARM_TELL_QUEUED"
	tellQueueDir    = ".swarm/tells"         // TELL_QUEUE under the project
	tellWakeVar     = "SWARM_NOTE_WAKE_SECS" // NOTE_WAKE_SECS's variable
	tellWakeDefault = 60
	// tellReadMs is UPGRADE_READ_MS, the bound on each of an agent's state reads with no --herdr-wait;
	// tellReadVar sets it in whole milliseconds, tellReadMinMs or more, as lifecycle.sh reads it.
	tellReadMs    = 20000
	tellReadMinMs = 1000
	tellReadVar   = "SWARM_UPGRADE_READ_MS"
	// tellPaneRead is the wait's bound on a pane read (paneCheckBound), which outage_stopped read the pane within.
	tellPaneRead = 10 * time.Second
	// tellBriefRetries and tellStartBackoff are BRIEF_RETRIES and START_BACKOFF, deliver_prompt's.
	tellBriefRetries = 0
	tellStartBackoff = 3
	// tellRandom is bash's $RANDOM range.
	tellRandom = 32768
	tellTemp   = "swarm-tell.*"
	tellOutage = "outage"
)

func init() {
	register("tell", entry{needsFrame: true, run: tellRun})
	register("_tell", entry{needsFrame: true, run: tellInnerRun})
}

// tellRun is `tell <slug> <kind> <file>`: require_herdr, then the tell. Run from a background job (main's
// dispatch, as for every logged command), it keeps SIGQUIT ignored with SIGINT (signalsKeepBackground),
// so the queue check and the later wake it starts begin with both ignored, as bash's & started them.
func tellRun(c *call) int {
	signalsKeepBackground()
	if c.frame.env["HERDR_ENV"] != "1" {
		return c.die(1, tellNoHerdr)
	}
	if len(c.args) == 0 || c.args[0] == "" {
		return c.die(1, tellUsage)
	}
	return (&tellWire{c: c}).run(c.args)
}

// tellInnerRun is `_tell [--herdr-wait <secs>] [--outcome-file <file>] <slug> <kind> <file>`: the tell
// with no HERDR_ENV check, for the bash callers inside a command's own process, which never ran
// require_herdr. --herdr-wait bounds the herdr calls bash makes bare, --outcome-file takes a queued: or
// replaced: line too. It keeps SIGQUIT ignored with SIGINT, as tellRun does.
func tellInnerRun(c *call) int {
	signalsKeepBackground()
	w := &tellWire{c: c}
	args := c.args
	for len(args) > 1 && (args[0] == tellWaitFlag || args[0] == tellOutcomeFlag) {
		if args[0] == tellOutcomeFlag {
			w.outcomeFile = args[1]
		} else if secs, err := strconv.Atoi(args[1]); err == nil && secs >= 1 {
			w.wait = time.Duration(secs) * time.Second
		} else {
			return c.die(exitUsage, "_tell: --herdr-wait is "+strconv.Quote(args[1])+", not whole seconds of at least 1")
		}
		args = args[2:]
	}
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
		return c.die(exitUsage, tellInnerUsage)
	}
	return w.run(args)
}

// tellWire is one tell's wiring: what it was given, and what its Deps pass between them.
type tellWire struct {
	c           *call
	wait        time.Duration // --herdr-wait, 0 with none
	outcomeFile string        // --outcome-file, "" with none
	runner      herdr.Runner
	stamp       iface.StampStore // the store, which the queue makes its temp files through
	state       string           // STATE_DIR, the tab records
	queue       tells.Dir        // TELL_QUEUE
	deps        tell.Deps
	// round is the gates' review round, which telldeliver's RoundFields puts on the line as fields, and
	// qpane the pane a delivery from the queue goes to, which the goal step sends its /goal to.
	round, qpane string
	fields       []string
	// printed is a die a bridged arm already wrote on stderr, which the tell ends on quietly.
	printed string
	// upgraded is NoteGone's read of the conductor's state, which Note's own first read takes in place of
	// a second one: bash read it once before the note, and once more in its wake.
	upgraded *tellUpgrade
}

// tellUpgrade is one read of the conductor's state (tellState): its word, and whether its bound cut it.
type tellUpgrade struct {
	state string
	cut   bool
}

// run fills the Deps, runs the tell on args (<slug> <kind> <file>) and ends as bash's tell ends: its line,
// its outcome or its die, with the fields main's line takes.
func (w *tellWire) run(args []string) int {
	c := w.c
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "tell: "+err.Error())
	}
	w.state = state
	stamp, ok := c.store.(iface.StampStore)
	if !ok {
		return c.die(1, "tell: the store cannot make the queue's temp files (iface.StampStore)")
	}
	w.stamp = stamp
	w.queue = tells.Dir{Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Path: filepath.Join(c.frame.project, tellQueueDir)}
	// Read once, and dropped from every start, as tell_agent's unset does.
	queued := c.frame.env[tellQueuedVar]
	c.bridgeUnset = append(c.bridgeUnset, tellQueuedVar)
	w.deps = w.fill()
	return w.finish(tell.Tell(w.deps, tell.Request{Slug: args[0], Kind: tellArg(args, 1), File: tellArg(args, 2), Queued: queued}))
}

// tellArg is args[i], or "" past the end, as ${n:-} gives.
func tellArg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// finish ends the run on res: the fields, then the die (quiet when a bridged arm printed it), the
// outcome line (tell_outcome's, into the die file and --outcome-file too) or the told line.
func (w *tellWire) finish(res tell.Result) int {
	c := w.c
	if f := append(append([]string(nil), w.fields...), res.Fields...); len(f) > 0 {
		c.eventFields(f...)
	}
	switch {
	case res.Die != "" && res.Die == w.printed:
		return c.dieQuiet(1, res.Die)
	case res.Die != "":
		return c.die(1, res.Die)
	case res.Outcome:
		return c.outcome(res.Line, w.outcomeFile)
	}
	if _, err := io.WriteString(c.stdout, res.Line+"\n"); err != nil {
		return 1
	}
	return 0
}

// fill is tell's Deps: the clock, herdr from PATH, the store, and a func for each rule.
func (w *tellWire) fill() tell.Deps {
	c := w.c
	return tell.Deps{
		Store: c.store, Queue: w.queue, State: w.state, AgentsLog: c.frame.agentsLog, Board: c.frame.board,
		Pid: os.Getpid(), PaneID: c.frame.env["HERDR_PANE_ID"], Bound: w.wait,
		GoalOn: c.frame.setting("goal") != "off",
		Agents: w.runner.Agents,
		Now:    func() int64 { return clock.Real().UnixNano() },
		ReadState: func(name, pane string, list []byte) string {
			return w.reads(list, pane).State(name, pane, list)
		},
		OutageStopped: w.outageStopped,
		PaneClear:     w.reads(nil, "").PaneClear,
		ReviewPane:    w.reviewPane,
		Enqueue:       w.enqueue,
		Replaced: func(name, kind string) tell.Result {
			return tell.Result{Line: tellqueue.Replaced(name, kind), Outcome: true}
		},
		Unqueue: func(name, kind string, born int64) int {
			return int(tellqueue.Unqueue(w.queueDeps(), name, kind, strconv.FormatInt(born, 10)))
		},
		Claim: func(name, kind, token string) int { return int(tellqueue.Claim(w.queueDeps(), name, kind, token)) },
		NoteGone: func(name, pane string) bool {
			st, cut := w.upgradeState(name, pane)
			w.upgraded = &tellUpgrade{st, cut}
			return !cut && st == "gone"
		},
		Note:        w.note,
		Gates:       w.gates,
		RoundFields: tellrounds.RoundFields,
		Deliver:     w.deliver,
		// The goal step reads its since itself, just before the delivery it makes (w.goal), so this read
		// goes unused.
		Since: func() string { return "" },
		Goal:  w.goal,
	}
}

// reads is tells.Reads for one tell: list is the agent list it read and pane the agent's pane in it,
// which between_turns' session read (upgrade_sid) takes from it.
func (w *tellWire) reads(list []byte, pane string) tells.Reads {
	c := w.c
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	return tells.Reads{
		ReadState: func(name string) string {
			d, err := freeNameDeps(c)
			if err != nil {
				return "unknown" // read_state's || echo unknown
			}
			return agentnames.ReadState(d, name)
		},
		// Bounded at TELL_HERDR_WAIT; a run cut there reads as no stop, as pane_text's empty text gives.
		APIStopped: func(name, pane string) bool {
			return c.bridgeFor(tells.HerdrWait, io.Discard, "_api-stopped", name, pane) == 0
		},
		Session: func(name string) string { return s.SessionID(c.frame.agentsLog, name) },
		// turn_over: the session's log (no archive) ends on a reply that ended the turn.
		Ended: func(session string) bool {
			path := report.Logs{Store: c.store}.SessionLog(c.frame.claudeProjects, session, "")
			return path != "" && sessiontail.Ended(c.store, path)
		},
		Status: func(list []byte, name string) string {
			v, _ := agentnames.Field(list, agentnames.OwnPanes(c.store, w.state), agentnames.Query{Name: name, Field: agentnames.FieldStatus})
			return v
		},
		Between:  func(name, status string) bool { return w.between(list, pane, name, status, true) },
		ReadPane: w.runner.ReadPane,
	}
}

// between is between_turns <name> <status>: herdr reads the agent done or idle, and its session's log
// (bgtasks' Between) shows only swarm.sh waits live, or with past, for a tell's delivery, those and tasks
// launched stall_minutes or more ago (tellBetweenPast). The session is upgrade_sid's: the one list names
// for pane, else where a /clear moved agents.tsv's (restartSessionCurrent), else agents.tsv's. With no list
// it reads one, and with no status it takes the agent's from it, as agent_status does.
func (w *tellWire) between(list []byte, pane, name, status string, past bool) bool {
	c := w.c
	if list == nil {
		list, _ = w.runner.Agents(w.listBound())
	}
	own := agentnames.OwnPanes(c.store, w.state)
	if pane == "" {
		pane, _ = agentnames.Field(list, own, agentnames.Query{Name: name, Field: agentnames.FieldPane})
	}
	if status == "" {
		status, _ = agentnames.Field(list, own, agentnames.Query{Name: name, Field: agentnames.FieldStatus})
	}
	if status != "done" && status != "idle" {
		return false
	}
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	sid, _, _ := panes.SessionForPane(list, pane)
	rec := s.SessionID(c.frame.agentsLog, name)
	if sid == "" && rec != "" {
		if cur := restartSessionCurrent(c, rec); cur != rec {
			sid = cur
		}
	}
	if sid == "" {
		sid = rec
	}
	lines, ok := s.Log(sid)
	if !ok {
		return false
	}
	if past {
		return tellBetweenPast(c, lines, status, w.runner)
	}
	between, _ := bgtasks.Between(lines, status, w.runner) // outcome-scan: ok herdr's status argument; no file is read
	return between
}

// tellBetweenPast is bgtasks' BetweenPast at the clock's now, with stall_minutes as its past: a tell
// reaches an agent whose turn is over while a task of its runs past stall_minutes, hung or not.
func tellBetweenPast(c *call, lines []string, status string, runner iface.AgentRunner) bool {
	past := int64((time.Duration(stallsRead{c: c}.stallMinutes()) * time.Minute).Seconds())
	between, _ := bgtasks.BetweenPast(lines, status, runner, clock.Real().Unix(), past) // outcome-scan: ok herdr's status argument; no file is read
	return between
}

// listBound is the caller's bound on a herdr list, else tell's own.
func (w *tellWire) listBound() time.Duration {
	if w.wait > 0 {
		return w.wait
	}
	return tell.ListWait
}

// outageStopped is outage_stopped: pane's text, read within WAIT_HERDR_SECONDS, shows its turn ended on a
// network error and the agents' API answers (leadqueue's OutageKind, as _stuck-kinds reads it).
func (w *tellWire) outageStopped(pane string) bool {
	text, _, _ := w.runner.ReadPane(pane, tellPaneRead)
	up := func() bool {
		return herdr.Runner{}.Reach(leadqueue.OutageHost(os.Getenv), stuckKindsReachBound) == nil
	}
	return strings.HasPrefix(leadqueue.OutageKind(screen.LeadKind(text), text, up), tellOutage)
}

// reviewPane is review_pane over list, the list tell_from read: red_scan.go's, handed that list.
func (w *tellWire) reviewPane(list []byte) string {
	return redScanReviewPane(w.c, tellListRunner{list: list}, report.AgentName)
}

// tellListRunner is herdr's runner whose agent list is one already read.
type tellListRunner struct {
	herdr.Runner
	list []byte
}

func (r tellListRunner) Agents(time.Duration) ([]byte, error) { return r.list, nil }

// queueDeps is tellqueue's Deps over the queue's names, lock and live check, with the check started as
// a detached `_tell-queue-check`, given --herdr-wait when the tell has it.
func (w *tellWire) queueDeps() tellqueue.Deps {
	c, q := w.c, w.queue
	return tellqueue.Deps{
		Store: w.stamp, Dir: q.Path,
		Entry: q.Entry, Sending: q.Sending, Claimed: q.Claimed, Direct: q.Direct, Sent: q.Sent, Tries: q.Tries,
		ListFail: q.ListFail, Later: q.Later, Lock: q.Lock, Unlock: q.Unlock, CheckLive: q.CheckLive,
		Pid: os.Getpid(), Random: func() int { return waitPrJitter(tellRandom) }, Now: clock.Real,
		Start: func(name, token string) (int, error) {
			return c.bridgeStart(bridgeDetach{}, "_tell-queue-check", append(w.waitArgs(), name, token)...)
		},
	}
}

// waitArgs is --herdr-wait <secs> when the tell has it, for the starts that take it.
func (w *tellWire) waitArgs() []string {
	if w.wait == 0 {
		return nil
	}
	return []string{tellWaitFlag, strconv.Itoa(int(w.wait / time.Second))}
}

// enqueue is tell_queue: its queued: or replaced: line is an outcome, its die the tell's.
func (w *tellWire) enqueue(q tell.Queued) tell.Result {
	line, err := tellqueue.Queue(w.queueDeps(), tellqueue.QueueTell{Slug: q.Slug, Name: q.Name, Kind: q.Kind, File: q.File,
		PaneFrom: q.PaneFrom, Born: strconv.FormatInt(q.Born, 10), Queued: q.QPane != ""})
	if err != nil {
		return tell.Result{Die: err.Error()}
	}
	return tell.Result{Line: line, Outcome: true}
}

// arm runs the bash arm name with args on c, its stdout to stdout, and gives its exit code: bounded at
// bound when it is over 0, so a cut gives bridgeCutExit.
func (w *tellWire) arm(c *call, stdout io.Writer, bound time.Duration, name string, args ...string) int {
	if bound == 0 {
		return c.swarm(stdout, name, args...)
	}
	return c.bridgeFor(bound, stdout, name, args...)
}

// read is arm's stdout less its trailing newlines, as $( ) takes it, and false when the arm failed or
// its bound cut it.
func (w *tellWire) read(c *call, bound time.Duration, name string, args ...string) (string, bool) {
	var b bytes.Buffer
	ok := w.arm(c, &b, bound, name, args...) == 0
	return strings.TrimRight(b.String(), "\n"), ok
}

// upgradeState is upgrade_state <name> <pane> in process (tellState). With --herdr-wait it hands State
// the list the Go read within it, and each read runs bounded at it; a list or read that bound cuts gives
// cut, which reads as busy. Without, State reads herdr's list itself, each read within UPGRADE_READ_MS.
func (w *tellWire) upgradeState(name, pane string) (string, bool) {
	var list []byte
	if w.wait > 0 {
		var err error
		if list, err = w.runner.Agents(w.wait); err != nil {
			return "", true
		}
	}
	return tellState(w.c, list, w.wait, name, pane)
}

// tellState is upgradestate's State for name in pane over the frame's agents.tsv, resume commands and
// session logs, and list, herdr's agent list the caller read (none: State reads it now). With wait, the
// whole read runs within it, as the bridged arm did: each herdr and claude read gets the time left, and
// one past it fails at once. With none, each read runs within UPGRADE_READ_MS (tellStateBound). cut is
// a read that wait cut off, never set with no wait, where a cut read is a failed one, as bash's
// upgrade_state read it.
func tellState(c *call, list []byte, wait time.Duration, name, pane string) (state string, cut bool) {
	resume, _ := c.frame.resumeDir() // none: no resume command moves the session
	all, stop := context.WithCancel(context.Background())
	if wait > 0 {
		all, stop = context.WithTimeout(all, wait)
	}
	defer stop()
	timedOut := false
	cutErr := func(ctx context.Context, err error) error {
		if err != nil && ctx.Err() != nil {
			timedOut = true
			return upgradestate.ErrCut
		}
		return err
	}
	r := herdr.Runner{Group: true, Ctx: all}
	d := upgradestate.Deps{
		Store: c.store, AgentsLog: c.frame.agentsLog, ResumeDir: resume, Projects: c.frame.claudeProjects,
		Bound: tellStateBound(c, wait), Herdr: list, Stderr: c.stderr,
		ReadHerdr: func(b time.Duration) ([]byte, error) {
			ctx, cancel := context.WithTimeout(all, b)
			defer cancel()
			out, err := herdr.Runner{Group: true, Ctx: ctx}.Agents(b)
			return out, cutErr(ctx, err)
		},
		ReadPane: func(pane string, b time.Duration) (string, error) {
			text, cutOff, err := r.ReadPane(pane, b)
			if cutOff || err != nil && all.Err() != nil {
				timedOut = true
				return "", upgradestate.ErrCut
			}
			return text, err
		},
		ReadClaude: func(b time.Duration) ([]byte, error) {
			ctx, cancel := context.WithTimeout(all, b)
			defer cancel()
			out, err := r.ClaudeAgents(ctx)
			return out, cutErr(ctx, err)
		},
	}
	state = d.State(name, pane)
	return state, timedOut && wait > 0
}

// tellStateBound is wait when it is set, else UPGRADE_READ_MS: SWARM_UPGRADE_READ_MS when it matches
// ^[1-9][0-9]*$ and is tellReadMinMs or more, as lifecycle.sh takes it, else tellReadMs.
func tellStateBound(c *call, wait time.Duration) time.Duration {
	if wait > 0 {
		return wait
	}
	ms := tellReadMs
	v := c.frame.env[tellReadVar]
	if n, err := strconv.Atoi(v); err == nil && n >= tellReadMinMs && strconv.Itoa(n) == v {
		ms = n
	}
	return time.Duration(ms) * time.Millisecond
}

// note is tell_agent's note branch: internal/notes' Note, a gone conductor refused as tell_gone does.
func (w *tellWire) note(name, file, pane string) tell.Result {
	line, err := notes.Note(w.noteDeps(), name, pane, file)
	switch {
	case errors.Is(err, notes.ErrGone):
		return tell.Gone(w.deps, name, notes.ErrGone.Error(), pane)
	case err != nil:
		return tell.Result{Die: "tell: " + name + " was not noted: " + err.Error()}
	}
	return tell.Result{Line: line}
}

// noteSender is who a note is from, by the pane running this (HERDR_PANE_ID): the full name of the
// conductor or the review agent paneagent's Name finds there, else "", the lead.
func (w *tellWire) noteSender() string {
	p := redScanPane(w.c, w.deps.PaneID, report.AgentName)
	list := func() []byte {
		data, err := w.runner.Agents(w.listBound())
		if err != nil {
			return nil
		}
		return data
	}
	for _, role := range []string{paneagent.Conduct, paneagent.Review} {
		if name := p.Name(role, list); name != "" {
			return name
		}
	}
	return ""
}

// noteDeps is notes' Deps: the queue's note_lock, the conductor's state read in process (its
// first read NoteGone's), between_turns, conduct_epic (conductorEpic), a prompt sent once, cut at --herdr-wait when
// the tell has it (bound_herdr cut bash's there), and the later wake started as a detached
// `_note-wake`, given --herdr-wait too.
func (w *tellWire) noteDeps() notes.Deps {
	c := w.c
	secs := tellWakeDefault
	if n, err := strconv.Atoi(c.frame.env[tellWakeVar]); err == nil && n >= 0 {
		secs = n
	}
	return notes.Deps{
		Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Project: c.frame.project, WakeSecs: secs, Sender: w.noteSender(),
		Lock: w.queue.Lock, Unlock: w.queue.Unlock,
		UpgradeState: func(name, pane string) (string, bool) {
			if u := w.upgraded; u != nil {
				w.upgraded = nil
				return u.state, u.cut
			}
			return w.upgradeState(name, pane)
		},
		Between:     func(name string) bool { return w.between(nil, "", name, "", false) },
		ConductEpic: func(name string) string { return conductorEpic(c, name) },
		Deliver: func(name, pane, text string) error {
			r := w.runner
			if w.wait > 0 {
				ctx, cancel := context.WithTimeout(context.Background(), w.wait)
				defer cancel()
				r.Ctx = ctx
			}
			return prompt.DeliverOnce(r, name, pane, text)
		},
		StartLater: func(name, base, token string) error {
			_, err := c.bridgeStart(bridgeDetach{}, "_note-wake", append(w.waitArgs(), name, base, token)...)
			return err
		},
		Rand: func() int { return waitPrJitter(tellRandom) },
		Say:  func(line string) { _, _ = io.WriteString(c.stderr, line+"\n") },
	}
}

// rounds is tellrounds' Deps: the events log, build_started, the ladder's settings and tell-arms' arms.
// With escalate_ladder empty Gates runs no ladder arm.
func (w *tellWire) rounds() tellrounds.Deps {
	c := w.c
	step, _ := strconv.Atoi(c.frame.setting("step_up_findings"))
	top, _ := strconv.Atoi(c.frame.setting("top_rung_rounds"))
	return tellrounds.Deps{
		Store: c.store, Events: c.frame.eventsLog,
		BuildStarted: func(slug string) string {
			return eventreads.BuildStarted(c.store, c.frame.eventsLog, slug, report.AgentName(slug))
		},
		Rules: tellRules{w}, Ladder: c.frame.setting("escalate_ladder"), StepUpFindings: step, TopRungFindings: top,
		Log: events.New(c.store, c.frame.project, c.frame.home, c.stderr), Now: clock.Real,
	}
}

// gates is tellrounds' Gates for a findings tell: the round, and the tell's end when a gate stops it.
func (w *tellWire) gates(slug, name, file string) (string, *tell.Result) {
	g := w.rounds().Gates(slug, name, tell.KindFindings, file)
	w.round = g.Round
	if !g.Stop {
		return g.Round, nil
	}
	return g.Round, &tell.Result{Die: g.Die, Fields: g.Fields}
}

// deliver is the tell's send. A findings tell with goal on sends in its goal step (w.goal), after that
// step reads its since; any other sends here.
func (w *tellWire) deliver(d tell.Delivery) tell.Result {
	if w.deps.GoalOn && d.Kind == tell.KindFindings {
		return tell.Result{}
	}
	return tell.Result{Die: tellErr(w.send(d))}
}

// tellErr is err's text, "" for none.
func tellErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// goal is tellrounds' goal step: since, the delivery, then `_findings-goal` to the same pane (TELL_PANE),
// its goal file in a temp folder of its own, removed after.
func (w *tellWire) goal(slug, _ string, d tell.Delivery, from, round string) tell.Result {
	c := w.c
	dir, err := c.store.MkdirTemp(tellTmp(), tellTemp)
	if err != nil {
		return tell.Result{Die: "tell: " + d.Name + " was not told: its goal file could not be made: " + err.Error()}
	}
	defer func() { _ = c.store.RemoveAll(dir) }()
	w.qpane = d.QPane
	err = w.rounds().Goal(tellrounds.GoalStep{Slug: slug, Round: round, File: filepath.Join(dir, "msg.goal"), From: from,
		Deliver: func() error { return w.send(d) }})
	return tell.Result{Die: tellErr(err)}
}

// tellTmp is ${TMPDIR:-/tmp}, where tell_agent's mktemp makes its files.
func tellTmp() string {
	if d := os.Getenv("TMPDIR"); d != "" {
		return d
	}
	return "/tmp"
}

// send is tell_deliver: telldeliver's Deliver of d's message through deliver_prompt, to d.QPane (a
// delivery from the queue) or the pane tell found.
func (w *tellWire) send(d tell.Delivery) error {
	c := w.c
	reads := w.reads(nil, "")
	deps := telldeliver.Deps{
		Deliver: func(target string) error { return w.prompt(d, target) },
		Say:     func(line string) { _, _ = io.WriteString(c.stderr, line+"\n") },
		Now:     clock.Real, PaneClear: reads.PaneClear,
		AgentsLog: func() ([]byte, error) { return c.store.ReadFile(c.frame.agentsLog) },
		Argv: func(session string) ([]byte, error) {
			dir, err := c.frame.resumeDir()
			if err != nil {
				return nil, err
			}
			return c.store.ReadFile(filepath.Join(dir, session+".argv"))
		},
		RestartSession: func(session string) (string, error) {
			dir, err := c.frame.resumeDir()
			if err != nil {
				return "", err
			}
			id, ok := restart.Session(c.store, dir, session)
			if !ok {
				return "", errors.New(session + "'s resume command is not the shape resume_file writes")
			}
			return id, nil
		},
		Report: w.runner.ReportAgentWithin,
		Incident: func(name, outcome string) {
			_ = c.swarm(c.stdout, "_record-incident", name, outcome)
		},
		RoundFields: func() { w.fields = append(w.fields, tellrounds.RoundFields(w.round)...) },
	}
	return telldeliver.Deliver(deps, telldeliver.Args{Name: d.Name, Kind: d.Kind, Pane: d.Pane, Target: d.QPane})
}

// prompt is deliver_prompt for d's message to target, else to own_target's pane: its text with NULs and
// trailing newlines dropped, as $(cat) gives it, confirmed by d.Line, else the message's first line. Its
// error is the die's line.
func (w *tellWire) prompt(d tell.Delivery, target string) error {
	c := w.c
	if target == "" {
		pane, err := w.ownTarget(d.Name)
		if err != nil {
			return err
		}
		target = pane
	}
	ms, err := c.frame.promptTimeoutMs()
	if err != nil {
		return err
	}
	reads, err := c.frame.settleReads()
	if err != nil {
		return err
	}
	n, ok := deliverPromptNums(ms, reads)
	if !ok {
		return errors.New("tell: the prompt timeout " + ms + " and reads " + reads + " are not whole numbers, the timeout over 0")
	}
	line := d.Line
	if line == "" {
		line = prompt.FirstLine(d.Msg)
	}
	dd := deliverPromptDeps{agents: w.runner, nap: clock.Nap, claude: func() ([]byte, error) {
		return w.runner.ClaudeAgents(context.Background())
	}}
	text := strings.TrimRight(strings.ReplaceAll(string(d.Msg), "\x00", ""), "\n")
	return prompt.Deliver(deliverPromptWith(c, dd, d.Name, line), prompt.DeliverArgs{Name: d.Name, Target: target, Text: text,
		Timeout: time.Duration(n[0]) * time.Millisecond, Reads: n[1], Retries: tellBriefRetries, Backoff: tellStartBackoff})
}

// ownTarget is own_target: the pane of this project's agent called name in a list read now, not the one
// tell read before its state reads and gates, so a send never reaches an agent that has left its pane
// since. A list that cannot be read holds no pane.
func (w *tellWire) ownTarget(name string) (string, error) {
	list, _ := w.runner.Agents(w.listBound())
	pane, _ := agentnames.Field(list, agentnames.OwnPanes(w.c.store, w.state), agentnames.Query{Name: name, Field: agentnames.FieldPane})
	if pane == "" {
		return "", errors.New(name + ": no agent this project started holds this name now: it has exited or its pane was closed, or another project holds the name, which is never addressed")
	}
	return pane, nil
}

// tellRules are the ladder's rules a findings tell runs: tell-arms' arms, each run as tell_agent runs it.
type tellRules struct{ w *tellWire }

func (r tellRules) ReviewRound(slug string) string {
	out, _ := r.w.read(r.w.c, 0, "_review-round", slug)
	return out
}

// TopRung is topRungRead for slug: a frame AGENT_NAME_MAX that is no whole number holds no top rung, said
// on stderr, as bash's top_rung printed builder_model's line and returned 1.
func (r tellRules) TopRung(slug string) bool {
	top, err := topRungRead(r.w.c, slug)
	if err != nil {
		_, _ = io.WriteString(r.w.c.stderr, "swarm: _top-rung: "+err.Error()+"\n")
	}
	return top
}

// TopRungSince is eventreads.TopRungSince under the agent name rounds' BuildStarted reads.
func (r tellRules) TopRungSince(slug string) string {
	c := r.w.c
	return eventreads.TopRungSince(c.store, c.frame.eventsLog, slug, report.AgentName(slug))
}

// TopRungHold is topRungHoldRun, the hold leadblock.Hold runs in this process: held, or nothing held
// (its refusal already said on stderr), so the findings go; or its die, which the tell prints as its own.
func (r tellRules) TopRungHold(slug, findings string, round int) (tellrounds.Hold, string) {
	held, err := topRungHoldRun(r.w.c, slug, findings, strconv.Itoa(round))
	switch {
	case err != nil:
		return tellrounds.HoldDied, err.Error()
	case held:
		return tellrounds.Held, ""
	}
	return tellrounds.NotHeld, ""
}

// LadderStep is newLadderStep's step on the tell's call: a frame it cannot read is its die, already printed.
func (r tellRules) LadderStep(slug, trigger, findings string) int {
	step, err := newLadderStep(r.w.c)
	if err != nil {
		return r.w.c.die(1, "_ladder-step: "+err.Error())
	}
	return step(slug, trigger, findings)
}

// FindingsGoal is `_findings-goal` to the delivery's pane (TELL_PANE): its die, already printed, on a failure.
func (r tellRules) FindingsGoal(slug, since, goalFile, from string) error {
	c := r.w.c.bridgeWith(bridgeVars{set: []string{"TELL_PANE=" + r.w.qpane}})
	code, last := c.bridgeLast(func(b *call) int { return b.swarm(b.stdout, "_findings-goal", slug, since, goalFile, from) })
	if code == 0 {
		return nil
	}
	if last == "" {
		last = "_findings-goal failed (exit " + strconv.Itoa(code) + ")"
	} else {
		r.w.printed = last
	}
	return errors.New(last)
}
