// Package leadwait is wait --lead's loop, its poll order and its exit lines, rule for rule from
// bin/lib/lifecycle.sh's wait_lead, lead_poll, lead_drive, lead_wake, poll_ps, lead_exit, lead_say and
// lead_signal. Every step comes in as a func in Deps, which the wiring fills; the loop holds the order,
// the cadence, what a failure ends and the lines the run itself says.
package leadwait

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The defaults bash gives an unset or empty value (`${SWARM_LEAD_POLL:-30}` and the rest).
const (
	loopTimeoutDefault = "3600000"
	loopPollDefault    = "30"
	loopHeadsDefault   = "300"
	loopUsageDefault   = "600"
	loopDriveDefault   = loopDriveOn
)

// The two values SWARM_LEAD_DRIVE takes.
const (
	loopDriveOn  = "on"
	loopDriveOff = "off"
)

// DriveNeed is the drive tick's exit when it printed a need: line (DRIVE_NEED, driveNeedExit in
// cmd/swarm/drive.go).
const DriveNeed = 10

// The patterns wait_lead checks its values by: whole numbers, and whole numbers of at least 1.
var (
	loopWhole    = regexp.MustCompile(`^[0-9]+$`)
	loopPositive = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// Settings are the run's values as given, each "" for its default, as bash's `:-` reads an empty one.
type Settings struct {
	Timeout    string // the argument: milliseconds, read as decimal (090000 is not octal)
	Poll       string // SWARM_LEAD_POLL: seconds between polls, at least 1
	HeadsEvery string // SWARM_LEAD_HEADS_EVERY: seconds between heads passes, at least 1
	UsageEvery string // SWARM_USAGE_EVERY: whole seconds, checked here, read by the usage step
	Drive      string // SWARM_LEAD_DRIVE: on or off
	UsageWarn  string // the config's usage_warn_percent: the usage step runs only when it is set
}

// loopValues are Settings checked and read.
type loopValues struct {
	timeout, poll, heads int64
	drive, usage         bool
}

// Deps are the run's steps and the world it reads. Each step's own failure is its own to say, and
// lets the poll go on, but the queue's.
type Deps struct {
	Store   iface.Store
	Project string // the project folder: .swarm/lead/seen and the rest are under it
	Stdout  io.Writer
	Stderr  io.Writer
	// Now is the clock. After gives a channel that fires once d has passed (time.After); the pause
	// selects on it and on Signals.
	Now     func() time.Time
	After   func(d time.Duration) <-chan time.Time
	Signals <-chan Signal
	// Rate is the budget file's loop, named "wait --lead", whose Backoff stretches each pause.
	Rate *ghrate.Loop
	// Die says a die's message (`swarm: <msg>` on stderr, and kept for the log); the run then exits 1.
	Die func(msg string)
	// Lock makes this run the one wait --lead (lead_lock); its error is a die. Release frees the lock
	// while it still names this run, on every exit.
	Lock    func() error
	Release func()

	LoadHeld func() bool                     // the load hold would hold a new build (load_hold drive)
	Tick     func(loadHeld bool) int         // one tick of the drive (`_drive tick`), its exit
	Agents   func() bool                     // herdr's agent list (lead_agents): true when it was read
	Idle     func() bool                     // the last agent read worked and shows no agent but the lead
	Events   func() bool                     // the events fold (lead_events): true when a merge line came
	Heads    func() error                    // the PR heads (lead_heads)
	OpenPRs  func() ([]byte, error)          // the open story PRs' rows (open_story_prs)
	Threads  func() error                    // the open PRs' review-bot threads (leadHeadsPRThreads)
	Dropped  func() error                    // the PRs the merge queue dropped (queue_dropped_read)
	Bases    func() error                    // the bases' heads and CI (lead_bases)
	FixRuns  func() error                    // the fix-main runs (main_red_fix)
	Queue    func(prsAt int64) (string, int) // the lead's queue (lead_queue): its lines and exit
	Resend   func(Reads, *Procs) error       // the resend pass (resend_pass)
	Unsent   func() string                   // the .unsent markers' lines (unsent_lines)
	Wanted   func() bool                     // a pane wants its prompt lines (lw-lines-go's Wanted)
	Prompt   func(Reads, *Procs) string      // the prompt lines (prompt_lines)
	Strays   func() string                   // the tell strays and their undelivered lines (_tell-strays)
	Usage    func() string                   // the usage line (usage_line)
	PS       func() (string, error)          // the process list (ps -A -ww -o command=)
	// Fold is lw-lines-go's Fold: it saves the queue as seen and prints the new lines, true when it
	// printed one. quiet is the first poll with no seen yet.
	Fold func(lines string, quiet bool) bool
	// Notify shows the user a desktop notification of what newly waits on them, once a poll. Its reads have
	// bound; its post, past them, has a bound of its own. ctx ends both when a signal comes. Its error is a
	// warning, and changes nothing else.
	Notify func(ctx context.Context, bound time.Duration) error
}

// loopRun is one run's state from poll to poll.
type loopRun struct {
	d       Deps
	v       loopValues
	origin  time.Time // the run's start, which its whole seconds count from (bash's SECONDS)
	ended   bool      // the run has said why it ends, or ends silent by design (LEAD_ENDED)
	sig     Signal    // the signal that ends the run, 0 for none
	stopped bool      // a signal came, also one that changes nothing as the run has said why it ends
	headsAt int64     // the whole second of the last heads pass, -1 before the first (LEAD_HEADS_AT)
	prsAt   int64     // the epoch second the last heads pass that wrote the rows started (LEAD_PRS_AT)
	start   int64     // the whole second this timeout's period started
	ps      Procs
}

// Run is wait_lead: check the values, take the lock, poll at once, then every Poll seconds (stretched
// by the budget's back-off, never past the timeout) until a poll ends the run. It gives the run's exit
// code: 0 when a poll printed a line for the lead, 1 at the timeout or on a die, the queue's code when
// it failed, a signal's code.
func Run(s Settings, d Deps) int {
	r := &loopRun{d: d, origin: d.Now(), headsAt: -1}
	r.ps.read = d.PS
	return r.exit(r.run(s))
}

// run is wait_lead's body, its exit code before the exit path.
func (r *loopRun) run(s Settings) int {
	v, msg := loopCheck(s)
	if msg != "" {
		r.d.Die(msg)
		return 1
	}
	r.v = v
	// A signal while the lock waits on an earlier run ends the run, its die or not, as bash's trap
	// fires between lead_lock's commands.
	var err error
	r.do(func() { err = r.d.Lock() })
	if r.sig != 0 {
		return r.signalled()
	}
	if err != nil {
		r.d.Die(err.Error())
		return 1
	}
	r.start = r.secs()
	if end, code := r.poll(!r.d.Store.IsFile(r.path(pollSeen))); end {
		return code
	}
	for {
		for (r.secs()-r.start)*1000 < v.timeout {
			left := r.left()
			times, wait := r.d.Rate.Backoff(ghrate.ViaLead)
			pause := wait
			if pause <= 0 {
				pause = v.poll * int64(times)
			}
			if !r.pause(min(left, pause)) {
				return r.signalled()
			}
			if end, code := r.poll(false); end {
				return code
			}
		}
		// The default timeout starts another period, silently, while the last agent read worked and
		// shows no agent: a timeout line then would only cost the lead a turn. A timeout given ends it.
		if s.Timeout != "" || v.timeout == 0 || !r.d.Idle() {
			break
		}
		r.start = r.secs()
	}
	r.ended = true
	if v.timeout != 0 {
		exitsSay(r.d.Stdout, fmt.Sprintf(exitsTimeout, (v.timeout+59999)/60000))
	}
	return 1
}

// pause is lead_sleep: false when a signal ended it first.
func (r *loopRun) pause(seconds int64) bool {
	select {
	case <-r.d.After(time.Duration(seconds) * time.Second):
		return true
	case s := <-r.d.Signals:
		r.take(s)
		return r.sig == 0
	}
}

// left is the whole seconds the timeout has left, rounded up.
func (r *loopRun) left() int64 { return (r.v.timeout+999)/1000 - (r.secs() - r.start) }

// secs is the whole seconds since the run started, as bash's SECONDS counts them.
func (r *loopRun) secs() int64 {
	return int64(r.d.Now().Sub(r.origin) / time.Second)
}

// loopCheck is wait_lead's checks, in its order: the values read, or the first one's die message.
func loopCheck(s Settings) (loopValues, string) {
	timeout := loopOr(s.Timeout, loopTimeoutDefault)
	poll := loopOr(s.Poll, loopPollDefault)
	heads := loopOr(s.HeadsEvery, loopHeadsDefault)
	usage := loopOr(s.UsageEvery, loopUsageDefault)
	drive := loopOr(s.Drive, loopDriveDefault)
	var v loopValues
	var ok bool
	if v.timeout, ok = loopNumber(loopWhole, timeout); !ok {
		return v, "wait --lead: the timeout is in milliseconds, not '" + timeout + "'"
	}
	if v.poll, ok = loopNumber(loopPositive, poll); !ok {
		return v, "SWARM_LEAD_POLL is whole seconds, at least 1, not '" + poll + "'"
	}
	if v.heads, ok = loopNumber(loopPositive, heads); !ok {
		return v, "SWARM_LEAD_HEADS_EVERY is whole seconds, at least 1, not '" + heads + "'"
	}
	if !loopWhole.MatchString(usage) {
		return v, "SWARM_USAGE_EVERY is whole seconds, not '" + usage + "'"
	}
	if drive != loopDriveOn && drive != loopDriveOff {
		return v, "SWARM_LEAD_DRIVE is on or off, not '" + drive + "'"
	}
	v.drive = drive == loopDriveOn
	v.usage = s.UsageWarn != ""
	return v, ""
}

// loopNumber is value read as a decimal whole number when pattern matches it. ponytail: a value past
// int64 fails as a bad one, where bash's arithmetic would wrap it.
func loopNumber(pattern *regexp.Regexp, value string) (int64, bool) {
	if !pattern.MatchString(value) {
		return 0, false
	}
	n, err := strconv.ParseInt(value, 10, 64)
	return n, err == nil
}

// loopOr is value, or def when value is empty.
func loopOr(value, def string) string {
	if value == "" {
		return def
	}
	return value
}
