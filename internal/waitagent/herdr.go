package waitagent

import (
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/herdrwait"
)

// The exit codes of a herdr step and of a herdr wait past success.
const (
	HerdrTimedOut = 1 // the step, or the wait, timed out; a herdr wait gives it on any failure
	HerdrFailed   = 2 // herdr failed, or answered with no agent status
)

// herdrTimeoutWord is what herdr's stderr holds when its failed agent wait only timed out (bash's
// timed_out).
const herdrTimeoutWord = `"timeout"`

// herdrMinStep is the least time a step is given, as bash's herdr_step gives a step under 1 ms 1 ms.
const herdrMinStep = time.Millisecond

// HerdrResult is what a herdr step or wait ends on: Out, the state it prints (no newline), Err, the
// text it writes to stderr, and Code, its exit code (0, HerdrTimedOut or HerdrFailed).
type HerdrResult struct {
	Out  string
	Err  string
	Code int
}

// HerdrDeps is what a herdr step and a herdr wait read, each a func that wait-agent-switch fills.
type HerdrDeps struct {
	// Stream is herdr's event stream for the pane for d (bash's herdr_events, the binary's
	// _herdr-events): idle, blocked, done or gone; "" with no error at the timeout; and on any other
	// failure, no socket included, an error with what is left of d (0 when not known).
	Stream func(target string, d time.Duration) (word string, left time.Duration, err error)
	// AgentWait is herdr agent wait <target> --timeout d under its bound: its stdout, its stderr, and
	// an error when it failed.
	AgentWait func(target string, d time.Duration) (out []byte, stderr string, err error)
	// WaitEnds is wait_ends' line (`ended: ...`, or herdr's done or idle) and whether it ends the wait;
	// nil on a wait with no <since>.
	WaitEnds func() (string, bool)
	// Stalled is the state a stalled agent ends the wait on (agent_stalled, then stalled_state's
	// lines) and whether it stalled; nil on a wait with no <since>.
	Stalled func() (string, bool)
	// PaneCheck reads the pane once and keeps its record (pane_check).
	PaneCheck func()
	// PaneQuiet is the `stuck: ...` state of a pane quiet for stall_minutes since PaneCheck's read, and
	// whether it is (pane_quiet).
	PaneQuiet func() (string, bool)
	// Pushed is the HEAD a builder pushed past the wait's sha, and whether it has, asked with the
	// wait's end (past_pushed); nil on any wait but a wait --past.
	Pushed func(end time.Time) (string, bool)
	// Now is the time.
	Now func() time.Time
	// Poll is the length of each step but the last (STALL_POLL_MS).
	Poll time.Duration
}

// Step is one step of HerdrWait (bash's herdr_step): the event stream for d, or, when it has no
// stream or fails any other way, herdr agent wait for what the stream left of d, its stderr in Err.
// It gives the agent's state with 0; HerdrTimedOut when the step timed out; and HerdrFailed when herdr
// failed or answered with no agent status.
func (h HerdrDeps) Step(target string, d time.Duration) HerdrResult {
	d = max(d, herdrMinStep)
	word, left, err := h.Stream(target, d)
	switch {
	case err == nil && word != "":
		return HerdrResult{Out: word}
	case err == nil:
		return HerdrResult{Code: HerdrTimedOut}
	case left > 0:
		d = left
	}
	out, stderr, err := h.AgentWait(target, d)
	if err != nil {
		if strings.Contains(stderr, herdrTimeoutWord) {
			return HerdrResult{Err: stderr, Code: HerdrTimedOut}
		}
		return HerdrResult{Err: stderr, Code: HerdrFailed}
	}
	status, err := herdrwait.AgentWaitStatus(out)
	if err != nil || status == "" {
		return HerdrResult{Err: stderr, Code: HerdrFailed}
	}
	return HerdrResult{Out: status, Err: stderr}
}

// HerdrWait is the wait for an agent with no Claude session to read (bash's herdr_wait): Step in Poll
// steps until timeout. After each step that timed out, WaitEnds ends it, then Stalled, then a pane
// quiet for stall_minutes (PaneCheck, then PaneQuiet). A step that fails other than by timing out
// ends the stepping, and the last step, for what is left of timeout, then fails as one unbroken wait
// does: HerdrTimedOut, with herdr's stderr from the step that failed and from the last. On a wait
// --past, after every step, the last too, a push past the sha (Pushed) ends it first, with
// `pushed <sha>`. After a last step that failed or timed out, WaitEnds ends it in place of that
// failure.
func (h HerdrDeps) HerdrWait(target string, timeout time.Duration) HerdrResult {
	end := h.Now().Add(timeout)
	left, why := timeout, ""
	for left > h.Poll {
		step := h.Step(target, h.Poll)
		if sha, ok := h.pushed(end); ok {
			return HerdrResult{Out: "pushed " + sha}
		}
		if step.Code == 0 {
			return HerdrResult{Out: step.Out}
		}
		if step.Code != HerdrTimedOut {
			why, left = step.Err, end.Sub(h.Now())
			break
		}
		left -= h.Poll
		if out, ok := herdrCall(h.WaitEnds); ok {
			return HerdrResult{Out: out}
		}
		if state, ok := herdrCall(h.Stalled); ok {
			return HerdrResult{Out: state}
		}
		h.PaneCheck()
		if state, ok := h.PaneQuiet(); ok {
			return HerdrResult{Out: state}
		}
	}
	return h.herdrLast(target, left, end, why)
}

// herdrLast is HerdrWait's last step, for left, with why the stderr of a step that failed before it.
func (h HerdrDeps) herdrLast(target string, left time.Duration, end time.Time, why string) HerdrResult {
	step := h.Step(target, left)
	if sha, ok := h.pushed(end); ok {
		return HerdrResult{Out: "pushed " + sha}
	}
	if step.Code == 0 {
		return HerdrResult{Out: step.Out}
	}
	if out, ok := herdrCall(h.WaitEnds); ok {
		return HerdrResult{Out: out}
	}
	// bash says why through $(cat), which drops its trailing newlines, then echo, which adds one.
	if why = strings.TrimRight(why, "\n"); why != "" {
		why += "\n"
	}
	return HerdrResult{Out: step.Out, Err: why + step.Err, Code: HerdrTimedOut}
}

// pushed is Pushed's read, false on any wait but a wait --past.
func (h HerdrDeps) pushed(end time.Time) (string, bool) {
	if h.Pushed == nil {
		return "", false
	}
	return h.Pushed(end)
}

// herdrCall is f's read, false when f is nil (a wait with no <since>).
func herdrCall(f func() (string, bool)) (string, bool) {
	if f == nil {
		return "", false
	}
	return f()
}
