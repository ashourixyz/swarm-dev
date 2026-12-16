package waitagent

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// The fakes here answer as bash's herdr_wait was recorded answering (bin/lib/agents.sh, run with a
// stub herdr and STALL_POLL_MS=100): a herdr agent wait that only timed out prints
// {"error":{"code":"timeout",...}} on stderr and exits 1, and its reply on success is
// {"result":{"agent":{"agent_status":...}}}.

const (
	herdrPane = "w:7"
	herdrPoll = 100 * time.Millisecond
)

// herdrIdleReply is herdr agent wait's reply for an idle agent.
const herdrIdleReply = `{"id":"cli","result":{"agent":{"pane_id":"w:7","agent_status":"idle"}}}`

// herdrTimeoutErr is herdr agent wait's stderr when the nth wait timed out.
func herdrTimeoutErr(n int) string {
	return fmt.Sprintf(`{"error":{"code":"timeout","message":"step %d"}}`+"\n", n)
}

// herdrGoneErr is herdr agent wait's stderr when it failed with the pane gone.
const herdrGoneErr = `{"error":{"code":"pane_not_found","message":"no pane"}}` + "\n"

var errHerdrNoSocket = errors.New("no socket")

// herdrStreamAnswer is one Stream call's answer.
type herdrStreamAnswer struct {
	word string
	left time.Duration
	err  error
}

// herdrWaitAnswer is one AgentWait call's answer.
type herdrWaitAnswer struct {
	out, stderr string
	err         error
}

// herdrFake is HerdrDeps' world: the nth Stream and AgentWait calls answer with the nth entry of
// their lists (the last one after that), and every call is logged in order.
type herdrFake struct {
	streams  []herdrStreamAnswer
	waits    []herdrWaitAnswer
	endsAt   int    // the WaitEnds read, counted from 1, that ends the wait; 0 for none
	endsLine string // what that read prints
	stallAt  int    // the Stalled read, counted from 1, that says stalled; 0 for none
	quietAt  int    // the PaneQuiet read, counted from 1, that says quiet; 0 for none
	pushAt   int    // the Pushed read, counted from 1, that says pushed; 0 for none
	since    bool   // a wait with <since>: WaitEnds and Stalled are set
	past     bool   // a wait --past: Pushed is set
	now      time.Time
	calls    []string
	n        map[string]int
}

// count logs the call and gives how many of its kind ran, this one included.
func (f *herdrFake) count(kind, call string) int {
	if f.n == nil {
		f.n = map[string]int{}
	}
	f.n[kind]++
	f.calls = append(f.calls, call)
	return f.n[kind]
}

// herdrNth is list's nth entry, counted from 1, its last past its end, and the zero answer when it is
// empty.
func herdrNth[T any](list []T, n int) T {
	var zero T
	if len(list) == 0 {
		return zero
	}
	return list[min(n, len(list))-1]
}

func (f *herdrFake) deps() HerdrDeps {
	d := HerdrDeps{
		Stream: func(target string, d time.Duration) (string, time.Duration, error) {
			n := f.count("stream", fmt.Sprintf("stream %s %v", target, d))
			a := herdrNth(f.streams, n)
			return a.word, a.left, a.err
		},
		AgentWait: func(target string, d time.Duration) ([]byte, string, error) {
			n := f.count("wait", fmt.Sprintf("agent wait %s %v", target, d))
			a := herdrNth(f.waits, n)
			return []byte(a.out), a.stderr, a.err
		},
		PaneCheck: func() { f.count("check", "pane_check") },
		PaneQuiet: func() (string, bool) {
			n := f.count("quiet", "pane_quiet")
			return "stuck: no output for 30m (w:7)", n == f.quietAt
		},
		Now:  func() time.Time { return f.now },
		Poll: herdrPoll,
	}
	if f.since {
		d.WaitEnds = func() (string, bool) {
			n := f.count("ends", "wait_ends")
			return f.endsLine, n == f.endsAt
		}
		d.Stalled = func() (string, bool) {
			n := f.count("stall", "stalled")
			return "stalled: working 31 min with no commit, edit, own work in the session log or PR update\nbg=0 test=0 sign=0", n == f.stallAt
		}
	}
	if f.past {
		d.Pushed = func(end time.Time) (string, bool) {
			n := f.count("pushed", "past_pushed "+end.Sub(f.now).String())
			return strings.Repeat("a", 40), n == f.pushAt
		}
	}
	return d
}

// herdrTimesOut is a world where the stream fails at once and every herdr agent wait times out.
func herdrTimesOut() *herdrFake {
	f := &herdrFake{streams: []herdrStreamAnswer{{err: errHerdrNoSocket}}}
	for n := 1; n <= 5; n++ {
		f.waits = append(f.waits, herdrWaitAnswer{stderr: herdrTimeoutErr(n), err: errors.New("exit 1")})
	}
	return f
}

func herdrCheck(t *testing.T, got, want HerdrResult, f *herdrFake, calls []string) {
	t.Helper()
	if got != want {
		t.Errorf("result = %+v\nwant     %+v", got, want)
	}
	if calls != nil && !slices.Equal(f.calls, calls) {
		t.Errorf("calls =\n  %s\nwant\n  %s", strings.Join(f.calls, "\n  "), strings.Join(calls, "\n  "))
	}
}

// A stream that answers idle ends the step and the wait, with no herdr agent wait.
func TestHerdrStreamIdle(t *testing.T) {
	f := &herdrFake{streams: []herdrStreamAnswer{{word: "idle"}}}
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "idle"}, f, []string{"stream w:7 100ms"})
}

// With no socket, the step polls herdr agent wait for the whole step, and reads its status.
func TestHerdrNoSocketAgentWaitIdle(t *testing.T) {
	f := &herdrFake{streams: []herdrStreamAnswer{{err: errHerdrNoSocket}}, waits: []herdrWaitAnswer{{out: herdrIdleReply}}}
	got := f.deps().Step(herdrPane, herdrPoll)
	herdrCheck(t, got, HerdrResult{Out: "idle"}, f, []string{"stream w:7 100ms", "agent wait w:7 100ms"})
}

// A stream that fails with time left hands only that time to herdr agent wait.
func TestHerdrStreamFailsWithTimeLeft(t *testing.T) {
	f := &herdrFake{
		streams: []herdrStreamAnswer{{left: 40 * time.Millisecond, err: errors.New("stream ended")}},
		waits:   []herdrWaitAnswer{{out: `{"result":{"agent":{"agent_status":"blocked"}}}`}},
	}
	got := f.deps().Step(herdrPane, herdrPoll)
	herdrCheck(t, got, HerdrResult{Out: "blocked"}, f, []string{"stream w:7 100ms", "agent wait w:7 40ms"})
}

// A step shorter than a millisecond is given one, as bash's is.
func TestHerdrStepAtLeastOneMillisecond(t *testing.T) {
	f := &herdrFake{streams: []herdrStreamAnswer{{word: "done"}}}
	got := f.deps().Step(herdrPane, -5*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "done"}, f, []string{"stream w:7 1ms"})
}

// The stream's timeout is the step's: no herdr agent wait.
func TestHerdrStreamTimesOut(t *testing.T) {
	f := &herdrFake{streams: []herdrStreamAnswer{{}}}
	got := f.deps().Step(herdrPane, herdrPoll)
	herdrCheck(t, got, HerdrResult{Code: HerdrTimedOut}, f, []string{"stream w:7 100ms"})
}

// herdr agent wait that fails other than by timing out, or answers with no status, fails the step
// with 2.
func TestHerdrStepFailures(t *testing.T) {
	for _, c := range []struct {
		name string
		wait herdrWaitAnswer
		want HerdrResult
	}{
		{"pane gone", herdrWaitAnswer{stderr: herdrGoneErr, err: errors.New("exit 1")}, HerdrResult{Err: herdrGoneErr, Code: HerdrFailed}},
		{"no status", herdrWaitAnswer{out: `{"result":{"agent":{}}}`}, HerdrResult{Code: HerdrFailed}},
		{"a status that is no string", herdrWaitAnswer{out: `{"result":{"agent":{"agent_status":null}}}`}, HerdrResult{Code: HerdrFailed}},
		{"not JSON", herdrWaitAnswer{out: "oops"}, HerdrResult{Code: HerdrFailed}},
	} {
		f := &herdrFake{streams: []herdrStreamAnswer{{err: errHerdrNoSocket}}, waits: []herdrWaitAnswer{c.wait}}
		if got := f.deps().Step(herdrPane, herdrPoll); got != c.want {
			t.Errorf("%s: Step = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Every step timing out runs Poll steps to the timeout, the last for what is left, and fails with 1
// and the last step's stderr; the pane is checked between steps, not after the last.
func TestHerdrTimesOutEveryStep(t *testing.T) {
	f := herdrTimesOut()
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Err: herdrTimeoutErr(4), Code: HerdrTimedOut}, f, []string{
		"stream w:7 100ms", "agent wait w:7 100ms", "pane_check", "pane_quiet",
		"stream w:7 100ms", "agent wait w:7 100ms", "pane_check", "pane_quiet",
		"stream w:7 100ms", "agent wait w:7 100ms", "pane_check", "pane_quiet",
		"stream w:7 50ms", "agent wait w:7 50ms",
	})
}

// A step failing with 2 mid-way ends the stepping; the last step runs for what is left by the clock,
// and the wait fails with 1, the failed step's stderr, then the last step's.
func TestHerdrStepFailsMidway(t *testing.T) {
	f := herdrTimesOut()
	f.waits[1] = herdrWaitAnswer{stderr: herdrGoneErr, err: errors.New("exit 1")}
	d := f.deps()
	now := d.Now
	d.Now = func() time.Time { t := now(); f.now = f.now.Add(30 * time.Millisecond); return t }
	got := d.HerdrWait(herdrPane, 350*time.Millisecond)
	// Now is read at the start (0) and after the failed step (30 ms): 320 ms are left.
	herdrCheck(t, got, HerdrResult{Err: herdrGoneErr + herdrTimeoutErr(3), Code: HerdrTimedOut}, f, []string{
		"stream w:7 100ms", "agent wait w:7 100ms", "pane_check", "pane_quiet",
		"stream w:7 100ms", "agent wait w:7 100ms",
		"stream w:7 320ms", "agent wait w:7 320ms",
	})
}

// A failed step's stderr keeps one newline before the last step's, as bash's $(cat) then echo does.
func TestHerdrStepFailsMidwayNewlines(t *testing.T) {
	f := herdrTimesOut()
	f.waits[0] = herdrWaitAnswer{stderr: "refused\n\n", err: errors.New("exit 1")}
	f.waits[1] = herdrWaitAnswer{stderr: "", err: errors.New("exit 1")}
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Err: "refused\n", Code: HerdrTimedOut}, f, nil)
}

// With <since>, an agent stalled after the second step ends the wait with the stall's lines, before
// any pane check of that step; wait_ends is read first.
func TestHerdrStallAfterSecondStep(t *testing.T) {
	f := herdrTimesOut()
	f.since, f.stallAt = true, 2
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "stalled: working 31 min with no commit, edit, own work in the session log or PR update\nbg=0 test=0 sign=0"}, f, []string{
		"stream w:7 100ms", "agent wait w:7 100ms", "wait_ends", "stalled", "pane_check", "pane_quiet",
		"stream w:7 100ms", "agent wait w:7 100ms", "wait_ends", "stalled",
	})
}

// With <since>, wait_ends' line ends the wait after a step that timed out, before the stall.
func TestHerdrWaitEnds(t *testing.T) {
	f := herdrTimesOut()
	f.since, f.endsAt, f.endsLine = true, 1, "ended: story merged"
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "ended: story merged"}, f, []string{"stream w:7 100ms", "agent wait w:7 100ms", "wait_ends"})
}

// With <since>, wait_ends' line takes the place of a last step's failure.
func TestHerdrWaitEndsAfterLastStep(t *testing.T) {
	f := herdrTimesOut()
	f.since, f.endsAt, f.endsLine = true, 4, "done"
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "done"}, f, nil)
	if f.n["stream"] != 4 {
		t.Errorf("ran %d step(s), want 4", f.n["stream"])
	}
}

// A pane quiet for stall_minutes ends the wait with its stuck line, read after pane_check.
func TestHerdrQuietPane(t *testing.T) {
	f := herdrTimesOut()
	f.quietAt = 1
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "stuck: no output for 30m (w:7)"}, f, []string{
		"stream w:7 100ms", "agent wait w:7 100ms", "pane_check", "pane_quiet",
	})
}

// On a wait --past, past_pushed is asked after every step, the last too, with the wait's end, and a
// push seen after the last step ends the wait with it in place of the timeout.
func TestHerdrPushAfterLastStep(t *testing.T) {
	f := herdrTimesOut()
	f.past, f.pushAt = true, 4
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "pushed " + strings.Repeat("a", 40)}, f, []string{
		"stream w:7 100ms", "agent wait w:7 100ms", "past_pushed 350ms", "pane_check", "pane_quiet",
		"stream w:7 100ms", "agent wait w:7 100ms", "past_pushed 350ms", "pane_check", "pane_quiet",
		"stream w:7 100ms", "agent wait w:7 100ms", "past_pushed 350ms", "pane_check", "pane_quiet",
		"stream w:7 50ms", "agent wait w:7 50ms", "past_pushed 350ms",
	})
}

// A push seen after a step that answered ends the wait as pushed, not with herdr's word.
func TestHerdrPushBeforeWord(t *testing.T) {
	f := &herdrFake{streams: []herdrStreamAnswer{{word: "idle"}}, past: true, pushAt: 1}
	got := f.deps().HerdrWait(herdrPane, 350*time.Millisecond)
	herdrCheck(t, got, HerdrResult{Out: "pushed " + strings.Repeat("a", 40)}, f, nil)
}

// A timeout no longer than one step is the last step alone, with no pane check.
func TestHerdrShortTimeout(t *testing.T) {
	f := herdrTimesOut()
	got := f.deps().HerdrWait(herdrPane, herdrPoll)
	herdrCheck(t, got, HerdrResult{Err: herdrTimeoutErr(1), Code: HerdrTimedOut}, f, []string{"stream w:7 100ms", "agent wait w:7 100ms"})
}
