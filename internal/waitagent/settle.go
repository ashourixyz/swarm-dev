package waitagent

import (
	"fmt"
	"io"
	"regexp"
	"strings"
)

// The session states settle reads, and the line kinds it ends on.
const (
	settleBusy       = "busy"
	settleUnknown    = "unknown"
	settleIdle       = "idle"
	settleHerdr      = "herdr"
	settleAPIKind    = "api-error"
	settleModelKind  = "model-error"
	settleAPIError   = "api error"
	settleModelError = "model error "
	settleUsageLimit = "usage-limit "
	settlePushed     = "pushed "
)

// settleSettled is SETTLED: the session states a wait returns on.
var settleSettled = regexp.MustCompile(`^(idle|waiting|gone)(:|$)`)

// SettleWake is what one wake-up (poll_loop) left: Wait, the ms herdr agent wait is to wait when the
// loop could not; Seen, when the pane last changed by the loop's clock (epoch, "" for none); and Sum,
// the checksum of the screen it last read (`<crc> <len>`, "" for none).
type SettleWake struct {
	Wait int64
	Seen string
	Sum  string
}

// SettlePane is pane_check's read: the stop the turn ended on (Kind and Line, both empty for none) and
// At, when the pane last changed (epoch, 0 for an empty read).
type SettlePane struct {
	Kind string
	Line string
	At   int64
}

// SettleDeps is every read settle makes, each a func that wait-agent-switch fills and each named for
// the bash it stands for. A func that is nil is a rule that is off on this wait.
type SettleDeps struct {
	Err io.Writer
	// NowMs is now_ms; Sleep is sleep_ms, unscaled, nothing for zero or less.
	NowMs func() int64
	Sleep func(ms int64)
	// StallPollMs is STALL_POLL_MS, the length of a slice.
	StallPollMs int64
	// Session is session_state.
	Session func(name string) string
	// Pushed is past_pushed <end-ms>; nil on any wait but a wait --past.
	Pushed func(endMs int64) (string, bool)
	// Herdr is herdr_wait, for an agent with no Claude session to read.
	Herdr func(s AgentSettle) HerdrResult
	// Stopped is turn_stopped (WAIT_STOPPED), on the waits CommandWait.Stopped is set for; nil on any other.
	Stopped func(name string) (string, bool)
	// Ends is wait_ends, asked only with s.Since set.
	Ends func(s AgentSettle) (string, bool)
	// Idle says a busy session's turn is over, so the wait ends idle: turn_idle (WAIT_IDLE) on a builder's
	// wait --idle, a turn that ended on a question on a wait --stall; nil on any other wait.
	Idle func(name string) bool
	// Wake is poll_loop for ms, none past deadline: true when a pass is due; false when herdr agent
	// wait is to wait SettleWake.Wait in its place.
	Wake func(s AgentSettle, ms, deadline int64) (SettleWake, bool)
	// AgentWait is herdr agent wait <target> --timeout <ms> under its bound: its stderr, and an error
	// when it failed.
	AgentWait func(target string, ms int64) (stderr string, err error)
	// UsageState is usage_state: the limit's `dialog <option>` or `waiting`, false on none.
	UsageState func(target string) (string, bool)
	// PaneCheck is pane_check <name> <target> <resumed_sum>, with the wake's pane_seen and pane_sum.
	PaneCheck func(s AgentSettle, w SettleWake) SettlePane
	// Stalled is agent_stalled then stalled_state, asked only with s.Since set.
	Stalled func(s AgentSettle) (string, bool)
	// PaneQuiet is pane_quiet with pane_check's pane_at: its `stuck: ...` state.
	PaneQuiet func(s AgentSettle, at int64) (string, bool)
	// Floor is wake_action_floor's percent, 0 when it is off or no number: with it on, a busy read at
	// the deadline asks Conductor, and on a conductor's wait Hold.
	Floor int
	// Conductor is the cut name of the conductor whose pane runs this wait, "" for any other wait.
	Conductor func() string
	// Hold is the seconds the floor holds that conductor's busy end, given the seconds the wait has run.
	Hold func(ran int64) int64
	// Held logs that conductor's hold that ran out: its wake-held line with the seconds held.
	Held func(conductor string, secs int64)
}

// Settle is bash's settle: block until the agent settles and give its state and exit code. A Claude
// agent has settled when its session says so (idle, waiting or gone); herdr is only the wake-up, in
// StallPollMs slices, and its status is never read. The session is read before the first wake and
// right after each, and every decision is taken on that read. A herdr wait that fails other than by
// timing out fails the wait with its stderr. Unknown is said once on stderr. On busy, the usage limit
// ends it first (`usage-limit <state>`), then pane_check's stop past s.ResumedSum (`api error`,
// `model error <line>`), the stall with s.Since, and a quiet pane. With s.Wake, idle ends it only
// after a whole slice, unless the session read busy, waiting or gone between, and Stopped and Idle are
// asked only after that slice, as the log may still end on the turn before the nudge. The last slice runs
// only to the deadline, where it reads once more, gives that state and fails. On a wait --past, every
// read, the first and the last too, first asks Pushed. An agent with no session hands over to Herdr.
// A busy read at the deadline of a conductor's wait, with Floor on, reads on for Hold's seconds more
// (busyHold): any read but busy ends that hold at once (unknown with exit 1, as at the deadline), and
// only a hold that runs out is logged through Held.
func (d SettleDeps) Settle(s AgentSettle) (string, int) {
	state := d.Session(s.Name)
	if sha, ok := d.pushed(d.NowMs() + s.Timeout); ok {
		return settlePushed + sha, 0
	}
	if state == settleHerdr {
		r := d.Herdr(s)
		_, _ = io.WriteString(d.Err, r.Err)
		return r.Out, r.Code
	}
	if line, ok := d.ended(s, state, !s.Wake); ok {
		return line, 0
	}
	if d.Idle != nil && !s.Wake && state == settleBusy && d.Idle(s.Name) {
		return settleIdle, 0
	}
	start := d.NowMs()
	deadline := start + s.Timeout
	var hold, idleAt, heldAt int64
	held := ""
	if s.Wake {
		hold = d.NowMs() + d.StallPollMs
		idleAt = hold
	}
	said := false
	for hold > 0 || !settleSettled.MatchString(state) {
		t0 := d.NowMs()
		end := min(t0+d.StallPollMs, deadline)
		var w SettleWake
		why, failed := "", false
		if end > t0 {
			w, why, failed = d.wake(s, end-t0, deadline)
		}
		state = d.Session(s.Name)
		if sha, ok := d.pushed(deadline); ok {
			return settlePushed + sha, 0
		}
		turn := idleAt == 0 || d.NowMs() >= idleAt
		if line, ok := d.ended(s, state, turn); ok {
			return line, 0
		}
		if d.Idle != nil && state == settleBusy && turn && d.Idle(s.Name) {
			return settleIdle, 0
		}
		if state != settleIdle && state != settleUnknown {
			hold = 0
		}
		if settleSettled.MatchString(state) && (hold == 0 || d.NowMs() >= hold) {
			return state, 0
		}
		if failed {
			_, _ = io.WriteString(d.Err, why)
			return state, 1
		}
		if state == settleUnknown && !said {
			said = true
			_, _ = fmt.Fprintf(d.Err, "swarm: %s: Claude Code gives no state for its session (unknown); waiting on\n", s.Name)
		}
		if state == settleBusy {
			if line, ok := d.busy(s, w); ok {
				return line, 0
			}
		}
		if heldAt != 0 && state != settleBusy {
			return state, 1 // the deadline had passed: the hold ends at once, and no hold ran out
		}
		t0 = d.NowMs()
		if t0 >= deadline && heldAt == 0 && state == settleBusy {
			if who, ms := d.busyHold(t0 - start); ms > 0 {
				held, heldAt, deadline = who, t0, t0+ms
			}
		}
		if t0 >= deadline {
			if heldAt != 0 {
				d.Held(held, (t0-heldAt)/agentMsPerSecond)
			}
			return state, 1
		}
		d.Sleep(end - t0)
	}
	return state, 0
}

// busyHold is the hold of a busy read at the deadline, ran ms into the wait: the conductor whose wait it
// is and the hold in ms, 0 with Floor off, on any wait but a conductor's, or when Hold gives none.
func (d SettleDeps) busyHold(ran int64) (string, int64) {
	if d.Floor <= 0 {
		return "", 0
	}
	who := d.Conductor()
	if who == "" {
		return "", 0
	}
	return who, d.Hold(ran/agentMsPerSecond) * agentMsPerSecond
}

// wake is one slice's wake-up for ms: poll_loop, else herdr agent wait for what it left. It gives the
// loop's pane clock, and herdr's stderr with true when that wait failed other than by timing out.
func (d SettleDeps) wake(s AgentSettle, ms, deadline int64) (SettleWake, string, bool) {
	w, ok := d.Wake(s, ms, deadline)
	if ok {
		return w, "", false
	}
	stderr, err := d.AgentWait(s.Target, w.Wait)
	if err != nil && !strings.Contains(stderr, herdrTimeoutWord) {
		return w, stderr, true
	}
	return w, "", false
}

// busy is the reads a busy session ends the wait on, in order: the usage limit, pane_check's API or
// model error, the stall (with s.Since) and a quiet pane.
func (d SettleDeps) busy(s AgentSettle, w SettleWake) (string, bool) {
	if lim, ok := d.UsageState(s.Target); ok {
		return settleUsageLimit + lim, true
	}
	pane := d.PaneCheck(s, w)
	switch pane.Kind {
	case settleAPIKind:
		return settleAPIError, true
	case settleModelKind:
		return settleModelError + pane.Line, true
	}
	if s.Since != 0 {
		if line, ok := d.Stalled(s); ok {
			return line, true
		}
	}
	return d.PaneQuiet(s, pane.At)
}

// ended is the line a busy or unknown read ends the wait on: turn_stopped's where Stopped is set, then
// wait_ends' with s.Since. turn is false in the slice after a nudge or resume, when Stopped is not asked.
func (d SettleDeps) ended(s AgentSettle, state string, turn bool) (string, bool) {
	if state != settleBusy && state != settleUnknown {
		return "", false
	}
	if d.Stopped != nil && turn {
		if line, ok := d.Stopped(s.Name); ok {
			return line, true
		}
	}
	if s.Since != 0 {
		return d.Ends(s)
	}
	return "", false
}

// pushed is Pushed's read, false on any wait but a wait --past.
func (d SettleDeps) pushed(endMs int64) (string, bool) {
	if d.Pushed == nil {
		return "", false
	}
	return d.Pushed(endMs)
}
