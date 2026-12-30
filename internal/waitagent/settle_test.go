package waitagent

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// The cases follow bash's settle (bin/lib/agents.sh) rule for rule. The wakes, sleeps, reads, exit
// codes and the unknown line of the busy, unknown, wake and deadline cases are as bash's settle was
// recorded giving them, run with STALL_POLL_MS=100, a file-backed clock and stubs for its reads.

const settlePoll = 100

// settleEqual fails t, going on, when got is not want.
func settleEqual(t *testing.T, want, got any, msg ...string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: got %#v, want %#v", strings.Join(msg, " "), got, want)
	}
}

// settleRig is a fake clock and a script of session reads: each wake that is due early advances the
// clock by step (by the whole slice when step is 0), and each sleep by what it sleeps.
type settleRig struct {
	now      int64
	step     int64
	sessions []string
	reads    int
	wakes    []int64
	sleeps   []int64
	paneArgs []SettleWake
	stderr   strings.Builder
}

// session gives the next scripted read; the last one repeats.
func (r *settleRig) session(string) string {
	i := min(r.reads, len(r.sessions)-1)
	r.reads++
	return r.sessions[i]
}

// deps is SettleDeps over the rig, every rule that can be off off and every read giving nothing.
func (r *settleRig) deps() SettleDeps {
	return SettleDeps{
		Err:         &r.stderr,
		NowMs:       func() int64 { return r.now },
		Sleep:       func(ms int64) { r.sleeps = append(r.sleeps, ms); r.now += max(ms, 0) },
		StallPollMs: settlePoll,
		Session:     r.session,
		Herdr:       func(AgentSettle) HerdrResult { panic("herdr_wait on a Claude session") },
		Ends:        func(AgentSettle) (string, bool) { return "", false },
		Wake: func(_ AgentSettle, ms, _ int64) (SettleWake, bool) {
			r.wakes = append(r.wakes, ms)
			r.now += ms
			if r.step > 0 {
				r.now += r.step - ms
			}
			return SettleWake{Seen: "1700", Sum: "42 9"}, true
		},
		AgentWait:  func(string, int64) (string, error) { panic("herdr agent wait with poll_loop up") },
		UsageState: func(string) (string, bool) { return "", false },
		PaneCheck: func(_ AgentSettle, w SettleWake) SettlePane {
			r.paneArgs = append(r.paneArgs, w)
			return SettlePane{}
		},
		Stalled:   func(AgentSettle) (string, bool) { return "", false },
		PaneQuiet: func(AgentSettle, int64) (string, bool) { return "", false },
	}
}

func settleArgs() AgentSettle {
	return AgentSettle{Target: "w:1", Name: "b1", Timeout: 1000}
}

func TestSettleIdleAtOnce(t *testing.T) {
	r := &settleRig{sessions: []string{"idle"}}
	state, rc := r.deps().Settle(settleArgs())
	settleEqual(t, "idle", state)
	settleEqual(t, 0, rc)
	settleEqual(t, []int64(nil), r.wakes)
}

func TestSettleBusyThenIdle(t *testing.T) {
	r := &settleRig{sessions: []string{"busy", "busy", "idle"}}
	state, rc := r.deps().Settle(settleArgs())
	settleEqual(t, "idle", state)
	settleEqual(t, 0, rc)
	settleEqual(t, []int64{settlePoll, settlePoll}, r.wakes)
}

func TestSettleUnknownSaidOnce(t *testing.T) {
	r := &settleRig{sessions: []string{"unknown", "unknown", "unknown", "waiting: permission"}}
	state, rc := r.deps().Settle(settleArgs())
	settleEqual(t, "waiting: permission", state)
	settleEqual(t, 0, rc)
	settleEqual(t, "swarm: b1: Claude Code gives no state for its session (unknown); waiting on\n", r.stderr.String())
}

func TestSettleHerdr(t *testing.T) {
	r := &settleRig{sessions: []string{"herdr"}}
	d := r.deps()
	var got AgentSettle
	d.Herdr = func(s AgentSettle) HerdrResult {
		got = s
		return HerdrResult{Err: "herdr: timeout\n", Code: HerdrTimedOut}
	}
	state, rc := d.Settle(settleArgs())
	settleEqual(t, "", state)
	settleEqual(t, HerdrTimedOut, rc)
	settleEqual(t, "herdr: timeout\n", r.stderr.String())
	settleEqual(t, settleArgs(), got)
	settleEqual(t, []int64(nil), r.wakes)
}

func TestSettleHerdrWaitFails(t *testing.T) {
	for _, tc := range []struct {
		name, stderr, state string
		rc                  int
	}{
		{"fails", "error: no such pane\n", "busy", 1},
		{"times out", `{"error":"timeout"}` + "\n", "idle", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &settleRig{sessions: []string{"busy", "busy", "idle"}}
			d := r.deps()
			var waited []int64
			d.Wake = func(AgentSettle, int64, int64) (SettleWake, bool) { return SettleWake{Wait: 70}, false }
			d.AgentWait = func(target string, ms int64) (string, error) {
				settleEqual(t, "w:1", target)
				waited = append(waited, ms)
				r.now += ms
				return tc.stderr, errors.New("exit status 1")
			}
			state, rc := d.Settle(settleArgs())
			settleEqual(t, tc.state, state)
			settleEqual(t, tc.rc, rc)
			if tc.rc != 0 {
				settleEqual(t, tc.stderr, r.stderr.String())
				settleEqual(t, []int64{70}, waited)
				return
			}
			settleEqual(t, "", r.stderr.String())
		})
	}
}

func TestSettleUsageLimit(t *testing.T) {
	r := &settleRig{sessions: []string{"busy"}}
	d := r.deps()
	d.UsageState = func(target string) (string, bool) { return "dialog 2", target == "w:1" }
	d.PaneCheck = func(AgentSettle, SettleWake) SettlePane { return SettlePane{Kind: settleAPIKind} }
	state, rc := d.Settle(settleArgs())
	settleEqual(t, "usage-limit dialog 2", state)
	settleEqual(t, 0, rc)
}

func TestSettlePaneStops(t *testing.T) {
	for _, tc := range []struct {
		kind, line, want string
	}{
		{settleAPIKind, "API Error: 529 overloaded", "api error"},
		{settleModelKind, "API Error: 404 model: claude-x", "model error API Error: 404 model: claude-x"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r := &settleRig{sessions: []string{"busy"}}
			d := r.deps()
			var resumed string
			var seen SettleWake
			d.PaneCheck = func(s AgentSettle, w SettleWake) SettlePane {
				resumed, seen = s.ResumedSum, w
				return SettlePane{Kind: tc.kind, Line: tc.line}
			}
			s := settleArgs()
			s.ResumedSum = "7 3"
			state, rc := d.Settle(s)
			settleEqual(t, tc.want, state)
			settleEqual(t, 0, rc)
			settleEqual(t, "7 3", resumed)
			settleEqual(t, SettleWake{Seen: "1700", Sum: "42 9"}, seen)
		})
	}
}

func TestSettleStall(t *testing.T) {
	const stalled = "stalled: working 30 min with no commit, edit, own work in the session log or PR update\nbg=0 test=0 sign=-"
	r := &settleRig{sessions: []string{"busy"}}
	d := r.deps()
	d.Stalled = func(s AgentSettle) (string, bool) { return stalled, s.Since == 1700 }
	s := settleArgs()
	s.Timeout = 250
	state, rc := d.Settle(s)
	settleEqual(t, "busy", state, "with no <since>, no stall is asked")
	settleEqual(t, 1, rc)

	s.Since = 1700
	state, rc = d.Settle(s)
	settleEqual(t, stalled, state)
	settleEqual(t, 0, rc)
}

func TestSettleQuietPane(t *testing.T) {
	r := &settleRig{sessions: []string{"busy"}}
	d := r.deps()
	d.PaneCheck = func(AgentSettle, SettleWake) SettlePane { return SettlePane{At: 1234} }
	d.PaneQuiet = func(s AgentSettle, at int64) (string, bool) {
		return "stuck: no output for 45m (w:1)", at == 1234 && s.Name == "b1"
	}
	state, rc := d.Settle(settleArgs())
	settleEqual(t, "stuck: no output for 45m (w:1)", state)
	settleEqual(t, 0, rc)
}

func TestSettleWakeHeldASlice(t *testing.T) {
	r := &settleRig{step: 30, sessions: []string{"idle"}}
	s := settleArgs()
	s.Wake = true
	state, rc := r.deps().Settle(s)
	settleEqual(t, "idle", state)
	settleEqual(t, 0, rc)
	settleEqual(t, 3, r.reads, "the first read, one inside the slice, one past it")
	settleEqual(t, []int64{settlePoll - 30}, r.sleeps)
	settleEqual(t, true, r.now >= settlePoll)
}

// TestSettleWakeRelease holds the wake past the deadline, which comes before the slice's end, so the
// idle read at the deadline ends it 0 only when a read between released the hold.
func TestSettleWakeRelease(t *testing.T) {
	for _, tc := range []struct {
		between string
		rc      int
	}{
		{"idle", 1},
		{"unknown", 1},
		{"busy", 0},
	} {
		t.Run(tc.between, func(t *testing.T) {
			r := &settleRig{step: 10, sessions: []string{"idle", tc.between, "idle"}}
			s := settleArgs()
			s.Wake, s.Timeout = true, 50
			state, rc := r.deps().Settle(s)
			settleEqual(t, "idle", state)
			settleEqual(t, tc.rc, rc)
		})
	}
}

func TestSettlePushed(t *testing.T) {
	t.Run("first read", func(t *testing.T) {
		r := &settleRig{now: 5, sessions: []string{"busy"}}
		d := r.deps()
		var ends []int64
		d.Pushed = func(end int64) (string, bool) { ends = append(ends, end); return "abc", true }
		state, rc := d.Settle(settleArgs())
		settleEqual(t, "pushed abc", state)
		settleEqual(t, 0, rc)
		settleEqual(t, []int64{1005}, ends)
		settleEqual(t, []int64(nil), r.wakes)
	})
	t.Run("last read", func(t *testing.T) {
		r := &settleRig{sessions: []string{"busy"}}
		d := r.deps()
		d.Pushed = func(end int64) (string, bool) { return "def", end == 150 && r.now >= end }
		s := settleArgs()
		s.Timeout = 150
		state, rc := d.Settle(s)
		settleEqual(t, "pushed def", state)
		settleEqual(t, 0, rc)
		settleEqual(t, []int64{settlePoll, 50}, r.wakes)
	})
}

func TestSettleDeadlineBusy(t *testing.T) {
	r := &settleRig{sessions: []string{"busy"}}
	s := settleArgs()
	s.Timeout = 250
	state, rc := r.deps().Settle(s)
	settleEqual(t, "busy", state)
	settleEqual(t, 1, rc)
	settleEqual(t, []int64{settlePoll, settlePoll, 50}, r.wakes, "the last slice runs only to the deadline")
	settleEqual(t, int64(250), r.now)
	settleEqual(t, []int64{0, 0}, r.sleeps)
}

func TestSettleEnded(t *testing.T) {
	for _, tc := range []struct {
		name, first, want string
		since             int64
		stopped, idle     bool
	}{
		{"stopped on busy", "busy", "done", 0, true, false},
		{"stopped on unknown", "unknown", "done", 0, true, false},
		{"wait_ends with since", "busy", "ended: story left the board", 1700, false, false},
		{"turn_idle on busy", "busy", "idle", 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &settleRig{sessions: []string{tc.first}}
			d := r.deps()
			if tc.stopped {
				d.Stopped = func(name string) (string, bool) { return "done", name == "b1" }
			}
			d.Ends = func(AgentSettle) (string, bool) { return "ended: story left the board", true }
			if tc.idle {
				d.Idle = func(string) bool { return true }
			}
			s := settleArgs()
			s.Since = tc.since
			state, rc := d.Settle(s)
			settleEqual(t, tc.want, state)
			settleEqual(t, 0, rc)
			settleEqual(t, []int64(nil), r.wakes, "the first read ends it")
		})
	}
}

// Just after a nudge or resume the log still ends on the turn before it, so Stopped is not asked until a
// whole slice has passed, though the session already reads busy; after that it ends the wait.
func TestSettleStoppedHeldAfterWake(t *testing.T) {
	r := &settleRig{step: 30, sessions: []string{"busy"}}
	d := r.deps()
	var asked []int64
	d.Stopped = func(string) (string, bool) { asked = append(asked, r.now); return "done", true }
	s := settleArgs()
	s.Wake = true
	state, rc := d.Settle(s)
	settleEqual(t, "done", state)
	settleEqual(t, 0, rc)
	settleEqual(t, []int64{settlePoll + 30}, asked, "asked once, past the slice after the nudge")
}

// settleHeld is one Held call: the conductor and the seconds its hold ran.
type settleHeld struct {
	who  string
	secs int64
}

// settleHolds is what a hold's deps were asked: Conductor's reads, the seconds run Hold was given, and
// each Held call.
type settleHolds struct {
	reads int
	asked []int64
	held  []settleHeld
}

// busyHold is the rig's deps with wake_action_floor on: Conductor gives who, Hold gives secs, and h
// keeps what each was asked.
func (r *settleRig) busyHold(who string, secs int64, h *settleHolds) SettleDeps {
	d := r.deps()
	d.Floor = 25
	d.Conductor = func() string { h.reads++; return who }
	d.Hold = func(ran int64) int64 { h.asked = append(h.asked, ran); return secs }
	d.Held = func(c string, s int64) { h.held = append(h.held, settleHeld{c, s}) }
	return d
}

// If a conductor's busy wait did not read on through its hold, the wake it was held for comes at the
// deadline; if the hold was not logged, or not with its seconds, flow could not count it.
func TestSettleBusyHoldRunsOut(t *testing.T) {
	r := &settleRig{sessions: []string{"busy"}}
	var h settleHolds
	s := settleArgs()
	s.Timeout = 1000
	state, rc := r.busyHold("conduct-e", 120, &h).Settle(s)
	settleEqual(t, "busy", state)
	settleEqual(t, 1, rc)
	settleEqual(t, int64(1000+120000), r.now, "the hold reads on through its 120 s")
	settleEqual(t, []int64{1}, h.asked, "Hold is asked once, with the second the wait had run")
	settleEqual(t, []settleHeld{{"conduct-e", 120}}, h.held, "one hold that ran out, its 120 s")
	settleEqual(t, 1+(1000+120000)/settlePoll, r.reads, "a read after each slice of the hold, as before it")
}

// If a read during the hold did not end it at once, a builder's end would wait out the conductor's hold.
func TestSettleBusyHoldEndsOnIdle(t *testing.T) {
	sessions := make([]string, 1+(1000+40000)/settlePoll) // busy to 40 s into the hold, then idle
	for i := range sessions {
		sessions[i] = "busy"
	}
	r := &settleRig{sessions: append(sessions, "idle")}
	var h settleHolds
	s := settleArgs()
	s.Timeout = 1000
	state, rc := r.busyHold("conduct-e", 120, &h).Settle(s)
	settleEqual(t, "idle", state)
	settleEqual(t, 0, rc)
	settleEqual(t, int64(1000+40000+settlePoll), r.now, "idle ends the hold at the read that gives it")
	settleEqual(t, []settleHeld(nil), h.held, "no hold ran out")
}

// If an unknown read during the hold kept it going, a wait whose state cannot be read would sit out the
// hold and log it as a busy hold that ran out.
func TestSettleBusyHoldEndsOnUnknown(t *testing.T) {
	sessions := make([]string, 1+(1000+40000)/settlePoll)
	for i := range sessions {
		sessions[i] = "busy"
	}
	r := &settleRig{sessions: append(sessions, "unknown")}
	var h settleHolds
	s := settleArgs()
	s.Timeout = 1000
	state, rc := r.busyHold("conduct-e", 120, &h).Settle(s)
	settleEqual(t, "unknown", state)
	settleEqual(t, 1, rc)
	settleEqual(t, int64(1000+40000+settlePoll), r.now, "unknown ends the hold at the read that gives it")
	settleEqual(t, []settleHeld(nil), h.held, "no hold ran out")
}

// If the hold ran with the floor off or on a wait no conductor runs, a lead's, a review agent's or a
// hand-run wait would print busy late; with the floor off it would read the pane to find out.
func TestSettleBusyHoldNone(t *testing.T) {
	for _, tc := range []struct {
		name  string
		floor int
		who   string
		reads int
	}{
		{"floor off", 0, "conduct-e", 0},
		{"not a conductor's wait", 25, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &settleRig{sessions: []string{"busy"}}
			var h settleHolds
			d := r.busyHold(tc.who, 120, &h)
			d.Floor = tc.floor
			s := settleArgs()
			s.Timeout = 250
			state, rc := d.Settle(s)
			settleEqual(t, "busy", state)
			settleEqual(t, 1, rc)
			settleEqual(t, int64(250), r.now, "busy at the deadline")
			settleEqual(t, 1+3, r.reads, "no read after the deadline")
			settleEqual(t, tc.reads, h.reads, "the conductor's read")
			settleEqual(t, []int64(nil), h.asked, "Hold is never asked")
			settleEqual(t, []settleHeld(nil), h.held)
		})
	}
}
