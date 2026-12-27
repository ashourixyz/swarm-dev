// Package upgraderun is swarm.sh upgrade's run, rule for rule from bin/lib/lifecycle.sh: its
// arguments (upgrade_agents' parse, Args), its lock (upgrade_busy, upgrade_lock and upgrade_unlock, in
// lock.go), and the run itself (Run): its start line, its time limit and its stop. The rounds, the
// stop's leftovers and its unwind, the record's summary, tally and exit code, the detached start, the
// end of a process group and the clock come in as Deps, and the stops (TERM, INT, HUP) as a channel
// the wiring feeds. The upgrade entry (cmd/swarm/upgrade.go) runs it.
package upgraderun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

const (
	// WaitMsDefault is UPGRADE_WAIT_MS's default: the run's time limit from its start, in ms. No
	// round starts after it.
	WaitMsDefault = 7200000
	// StopMsDefault is UPGRADE_STOP_MS's default: how long past the limit the work under way may
	// still take before the run is stopped there.
	StopMsDefault = 120000
	// TickSeconds is UPGRADE_TICK_SECONDS: how often the run reads the wall clock while it waits.
	TickSeconds = 1
	// KillSeconds is UPGRADE_KILL_SECONDS: how long a stopped group's work has to end once its
	// group is ended.
	KillSeconds = 1
	// UnwindSeconds is UPGRADE_UNWIND_SECONDS: how long a stop's unwind has.
	UnwindSeconds = 10
	// ExitStopped is the run's exit on a stop by TERM or INT.
	ExitStopped = 143
	// exitSignalled is the highest exit code that is no signal's.
	exitSignalled = 128
	// rcFromRecord asks stop for the record's exit code (Deps.Rc), as upgrade_stopped's ${3:-...}.
	rcFromRecord = -1
	msPerSecond  = 1000
)

// The phrases and labels of a stop, as upgrade_agents passes them to upgrade_stopped.
const (
	phraseStopped = "was stopped"
	phraseLimit   = "reached its time limit"
	labelStopped  = "stopped"
	labelLimit    = "stopped (time limit)"
	labelFailed   = "stopped (failed)"
	labelDone     = "done"
)

// The arguments, the scope words and the dies, word for word.
const (
	argForeground = "--foreground"
	argBacklog    = "--backlog"
	epicBacklog   = "backlog"
	dieOneEpic    = "upgrade: one epic at a time: swarm.sh upgrade [<epic>|backlog] [--foreground]"
	dieNoEpic     = "upgrade: no epic %s (backlog moves the stories with no epic)"
	dieTempDir    = "upgrade: cannot make a folder in %s"
	tmpDefault    = "/tmp"
	tempPattern   = "swarm-upgrade-run.*"
	startStamp    = "2006-01-02 15:04:05"
)

// epicSlug is the form an epic's name must have.
var epicSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// stopMsForm is the form SWARM_UPGRADE_STOP_MS must have to stand: a whole number of at least 1.
var stopMsForm = regexp.MustCompile(`^[1-9][0-9]*$`)

// Group names a process group the run ends on a stop: the rounds' calls, or the unwind's.
type Group int

const (
	// GroupRounds is the group of the rounds' calls (upgrade_work's).
	GroupRounds Group = iota
	// GroupUnwind is the group of a stop's unwind calls (upgrade_unwind's).
	GroupUnwind
)

// Plan is what the run hands each of its Deps' steps: its record folder (UPGRADE_DIR), epic, the
// version it moves agents to, its agents (upgrade_want's), and the end of its rounds in wall-clock
// ms since the epoch.
type Plan struct {
	Dir, Epic, Version, Want string
	End                      int64
}

// Rounds is how the rounds ended: their exit code, 0 when they ran to their end (upgrade_work's ended
// mark), and Limit when they reached the plan's End (its limit mark).
type Rounds struct {
	Rc    int
	Limit bool
}

// Input is the run's arguments and the settings it reads from the environment.
type Input struct {
	// Args is upgrade's arguments; Worker is SWARM_UPGRADE_WORKER=1, which counts as --foreground.
	Args   []string
	Worker bool
	// Board and Project are BOARD and PROJECT_DIR. Tmp is TMPDIR, /tmp when empty.
	Board, Project, Tmp string
	// WaitMs and StopMs are SWARM_UPGRADE_WAIT_MS and SWARM_UPGRADE_STOP_MS as they are set.
	WaitMs, StopMs string
}

// Deps is what the run needs from its caller.
type Deps struct {
	// Lock is the pid lock's, its Pid the frame's ($$), its Store the run's for the epic file check
	// and its record folder too. PidFile is UPGRADE_PID.
	Lock    pidlock.Deps
	PidFile string
	// Out gets the run's lines.
	Out io.Writer
	// HerdrVersion is require_herdr_version, and Version the plugin's version: each error is a die.
	HerdrVersion func() error
	Version      func() (string, error)
	// Detach starts the run again as its detached worker and gives its exit (upgrade_detach); an
	// error is a die.
	Detach func(log, epic string) (int, error)
	// Want is the run's agents (upgrade_want).
	Want func(epic string) string
	// Work is the rounds (upgrade_work), run while the run waits; a stop cancels ctx.
	Work func(ctx context.Context, p Plan) Rounds
	// Leftovers is the stop's first step once the rounds are stopped: each agent not moved is left
	// for "the upgrade <phrase>".
	Leftovers func(p Plan, phrase string)
	// Unwind is the stop's reads and prompts (upgrade_unwind), bounded by UnwindSeconds and cut by a
	// second stop, which cancel ctx.
	Unwind func(ctx context.Context, p Plan, phrase string)
	// Untold is the stop's step after the unwind: each conductor not told by then loses its pause
	// marker and is left.
	Untold func(p Plan, phrase string)
	// Summary is the record's summary text, Tally its tally lines (upgrade_tally), and Rc its exit
	// code (upgrade_rc).
	Summary func(p Plan) string
	Tally   func(p Plan, label string, rc int) string
	Rc      func(p Plan) int
	// EndGroup ends a group's calls: TERM, then KILL after KillSeconds.
	EndGroup func(g Group)
	// Now is the wall clock; After gives a channel that fires once d has passed (time.After).
	Now   func() time.Time
	After func(d time.Duration) <-chan time.Time
	// Stops gets one value for each TERM, INT or HUP.
	Stops <-chan struct{}
}

// Args is upgrade's arguments, as upgrade_agents reads them: --foreground anywhere, and one epic, or
// backlog (--backlog too) for the stories with no epic, or none for every agent. Worker counts as
// --foreground. The error is the die for a second epic, or for an epic that is no slug with a file
// under the board's epics.
func Args(d Deps, in Input) (epic string, foreground bool, err error) {
	foreground = in.Worker
	for _, a := range in.Args {
		if a == argForeground {
			foreground = true
			continue
		}
		if epic != "" {
			return "", false, errors.New(dieOneEpic)
		}
		epic = a
	}
	if epic == argBacklog {
		epic = epicBacklog
	}
	if epic == "" || epic == epicBacklog {
		return epic, foreground, nil
	}
	file := in.Board + "/epics/" + epic + ".md"
	if info, err := d.Lock.Store.Stat(file); !epicSlug.MatchString(epic) || err != nil || !info.Mode().IsRegular() {
		return "", false, fmt.Errorf(dieNoEpic, file)
	}
	return epic, foreground, nil
}

// Run is upgrade_agents: it reads the arguments, checks herdr, and names an upgrade already running
// here (Busy), which ends it, 0 when that one covers this one and 1 when not; a pid file whose upgrade ps
// could not read is a die. Unless foreground, it
// gives Detach's exit. Else it takes the lock (Lock), makes its record folder, prints its start line,
// and runs the rounds until they end, a stop comes, or the halt (the plan's End plus the stop time)
// has passed on the wall clock, read every TickSeconds, so a machine that slept stops when it wakes.
// Rounds that ran to their end give the summary and the tally, done or stopped (time limit), and the
// record's exit. The error is a die, and its exit 1. The record folder is removed and the lock let go
// on every path once taken.
func Run(d Deps, in Input) (int, error) {
	epic, foreground, err := Args(d, in)
	if err != nil {
		return 1, err
	}
	if err := d.HerdrVersion(); err != nil {
		return 1, err
	}
	version, err := d.Version()
	if err != nil {
		return 1, err
	}
	log := in.Project + "/.swarm/upgrade-" + version + ".log"
	switch code, err := Busy(d, epic); {
	case err != nil:
		return 1, err
	case code == BusyCovers:
		return 0, nil
	case code == BusyOther:
		return 1, nil
	}
	if !foreground {
		return d.Detach(log, epic)
	}
	switch code, err := Lock(d, log, epic); {
	case err != nil:
		return 1, err
	case code == LockCovered:
		return 0, nil
	case code == LockOther:
		return 1, nil
	}
	tmp := in.Tmp
	if tmp == "" {
		tmp = tmpDefault
	}
	dir, err := d.Lock.Store.MkdirTemp(tmp, tempPattern)
	if err != nil {
		Unlock(d)
		return 1, fmt.Errorf(dieTempDir, tmp)
	}
	defer Unlock(d)
	defer func() { _ = d.Lock.Store.RemoveAll(dir) }()
	return runRounds(d, in, Plan{Dir: dir, Epic: epic, Version: version, Want: d.Want(epic)}), nil
}

// runRounds prints the start line, runs the rounds and waits on them, and gives the run's exit.
func runRounds(d Deps, in Input, p Plan) int {
	now := d.Now()
	scope := ""
	if p.Epic != "" {
		scope = " " + p.Epic
	}
	_, _ = fmt.Fprintf(d.Out, "swarm.sh upgrade%s to %s: pid %d, started %s\n", scope, p.Version, d.Lock.Pid, now.Format(startStamp))
	p.End = now.UnixMilli() + runWaitMs(in.WaitMs)
	halt := p.End + runStopMs(in.StopMs)
	r := &run{d: d, p: p}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.cancel = cancel
	r.done = make(chan struct{})
	go func() { r.rounds = d.Work(ctx, p); close(r.done) }()
	switch r.wait(r.done, halt, d.Stops) {
	case waitStopped:
		return r.stop(phraseStopped, labelStopped, ExitStopped)
	case waitPassed:
		return r.stop(phraseLimit, labelLimit, rcFromRecord)
	}
	if rc := r.rounds.Rc; rc > exitSignalled { // a signal to the rounds themselves is a stop too
		return r.stop(phraseStopped, labelStopped, ExitStopped)
	} else if rc != 0 {
		return r.stop("failed (exit "+strconv.Itoa(rc)+")", labelFailed, rc)
	}
	_, _ = io.WriteString(d.Out, d.Summary(p))
	rc, label := d.Rc(p), labelDone
	if r.rounds.Limit {
		label = labelLimit
	}
	_, _ = io.WriteString(d.Out, d.Tally(p, label, rc))
	return rc
}

// runWaitMs is UPGRADE_WAIT_MS: SWARM_UPGRADE_WAIT_MS, WaitMsDefault when empty, read as a decimal
// whole number. ponytail: any other value counts as the default, where bash's $(( )) reads 0100 as
// octal, 0x10 as hex and a word as a name (0 when unset); nothing sets those, and the wiring can
// refuse them if one ever does.
func runWaitMs(v string) int64 {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return WaitMsDefault
	}
	return n
}

// runStopMs is UPGRADE_STOP_MS: SWARM_UPGRADE_STOP_MS when a whole number of at least 1, else
// StopMsDefault.
func runStopMs(v string) int64 {
	n, err := strconv.ParseInt(v, 10, 64)
	if !stopMsForm.MatchString(v) || err != nil {
		return StopMsDefault
	}
	return n
}

// run is one run's state while its rounds go.
type run struct {
	d      Deps
	p      Plan
	cancel func()
	done   chan struct{}
	rounds Rounds
}

// waitEnd is how a wait ended.
type waitEnd int

const (
	waitDone waitEnd = iota
	waitStopped
	waitPassed
)

// wait waits for done, a value on stops (nil for none) or the wall clock to reach until (ms since
// the epoch), whichever comes first. It reads the clock every TickSeconds, never as one timer to
// until, which a machine that slept would hold past it; done and stops win over a tick.
func (r *run) wait(done <-chan struct{}, until int64, stops <-chan struct{}) waitEnd {
	for {
		select {
		case <-done:
			return waitDone
		case <-stops:
			return waitStopped
		default:
		}
		if r.d.Now().UnixMilli() >= until {
			return waitPassed
		}
		select {
		case <-done:
			return waitDone
		case <-stops:
			return waitStopped
		case <-r.d.After(TickSeconds * time.Second):
		}
	}
}

// stop ends the run early, as upgrade_stopped does, one stop at a time: the rounds' calls are ended
// (EndGroup) and the rounds given KillSeconds to return; then the leftovers; then the unwind, within
// UnwindSeconds, cut at once by another stop, and its calls then ended the same way; then the
// untold, the summary and the tally (label) with rc, or the record's exit for rcFromRecord. A stop
// that came before the unwind's wait is dropped, as the bash ignored it.
func (r *run) stop(phrase, label string, rc int) int {
	r.cancel()
	r.d.EndGroup(GroupRounds)
	r.wait(r.done, r.d.Now().UnixMilli()+KillSeconds*msPerSecond, nil)
	r.d.Leftovers(r.p, phrase)
	r.drain()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	unwound := make(chan struct{})
	go func() { r.d.Unwind(ctx, r.p, phrase); close(unwound) }()
	if r.wait(unwound, r.d.Now().UnixMilli()+UnwindSeconds*msPerSecond, r.d.Stops) != waitDone {
		cancel()
		r.d.EndGroup(GroupUnwind)
		r.wait(unwound, r.d.Now().UnixMilli()+KillSeconds*msPerSecond, nil)
	}
	r.d.Untold(r.p, phrase)
	_, _ = io.WriteString(r.d.Out, r.d.Summary(r.p))
	if rc == rcFromRecord {
		rc = r.d.Rc(r.p)
	}
	_, _ = io.WriteString(r.d.Out, r.d.Tally(r.p, label, rc))
	return rc
}

// drain drops each stop already on the channel.
func (r *run) drain() {
	for {
		select {
		case <-r.d.Stops:
		default:
			return
		}
	}
}
