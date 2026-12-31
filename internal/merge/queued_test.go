package merge

import (
	"bytes"
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants of the queued tests are python3 3.14's: the Python ci_gate's queued on the same gh answers, with
// gh answering from a table, a clock that only its sleep moves, and each signal raised as on_signal
// raises it (the PR shows the harness and its output). The pyFloatStr, sleepLength and pyEqual wants are
// python3's float(), time.sleep and ==.

// seqHost answers each call from the answers recorded for its args, in order, and the last again once
// all are used, as the case test's gh stub does. It runs onCall first, with the call's number from 1,
// and cuts a call whose context has ended short, as the gh adapter does.
type seqHost struct {
	t       *testing.T
	answers []recorded
	used    map[int]bool
	calls   [][]string
	cut     []bool
	onCall  func(n int)
	onEnd   func(n int) // runs once the call's answer is taken, as a signal that lands as gh exits on its own
}

func (h *seqHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if h.onCall != nil {
		h.onCall(len(h.calls) + 1)
	}
	h.calls, h.cut = append(h.calls, args), append(h.cut, ctx.Err() != nil)
	if ctx.Err() != nil {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	pick := -1
	for i, a := range h.answers {
		if slices.Equal(a.args, args) {
			if pick = i; !h.used[i] {
				break
			}
		}
	}
	if pick < 0 {
		h.t.Errorf("gh ran %q, which has no recorded answer", args)
		return failed(1, "no recorded answer")
	}
	if h.used == nil {
		h.used = map[int]bool{}
	}
	h.used[pick] = true
	if h.onEnd != nil {
		h.onEnd(len(h.calls))
	}
	return h.answers[pick].result
}

// kinds names each call: read, autoOff or dequeue, with " (cut short)" after one whose context had
// ended.
func (h *seqHost) kinds() []string {
	var out []string
	for i, args := range h.calls {
		kind := Repr(args)
		switch {
		case slices.Equal(args, readArgs("12")):
			kind = "read"
		case slices.Equal(args, mutation(autoOff, iface.GhResult{}).args):
			kind = "autoOff"
		case slices.Equal(args, mutation(dequeue, iface.GhResult{}).args):
			kind = "dequeue"
		}
		if h.cut[i] {
			kind += " (cut short)"
		}
		out = append(out, kind)
	}
	return out
}

// fakeStops stands in for signals.go's stopContext: signal does to each context it made what a TERM,
// HUP or INT does, cancelling it with the signal's name, and early cancels one as it is made.
type fakeStops struct {
	cancels []context.CancelCauseFunc
	early   string
}

func (f *fakeStops) context(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	f.cancels = append(f.cancels, cancel)
	if f.early != "" {
		cancel(errors.New(f.early))
	}
	return ctx, func() { cancel(nil) }
}

func (f *fakeStops) signal(name string) {
	for _, cancel := range f.cancels {
		cancel(errors.New(name))
	}
}

// testClock is a clock that only its sleep moves: by step, or by the length asked when step is 0.
// onSleep runs at the start of each sleep, with its number from 1. queued sleeps in the background,
// so a mutex guards it.
type testClock struct {
	mu      sync.Mutex
	at      time.Time
	step    time.Duration
	sleeps  []time.Duration
	onSleep func(n int)
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *testClock) sleep(d time.Duration) {
	c.mu.Lock()
	c.sleeps = append(c.sleeps, d)
	n := len(c.sleeps)
	c.mu.Unlock()
	if c.onSleep != nil {
		c.onSleep(n)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(cmpOr(c.step, d))
}

// cmpOr is a, or b when a is 0.
func cmpOr(a, b time.Duration) time.Duration {
	if a != 0 {
		return a
	}
	return b
}

// runQueued runs `queued o/r 12 <qHead> main 0 <secs> <poll>` in-process through CIGate.
func runQueued(host *seqHost, stops *fakeStops, clock *testClock, secs, poll string) printed {
	var stdout, stderr bytes.Buffer
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr, Now: clock.now, Sleep: clock.sleep,
		StopContext: stops.context, IgnoreStops: func(f func()) { f() }}
	code := CIGate(d, []string{"queued", "o/r", "12", qHead, "main", "0", secs, poll})
	return printed{code, stdout.String(), stderr.String()}
}

// queueRead is graphql's answer for PR_1, open at qHead, with fields' JSON members after those.
func queueRead(fields string) recorded {
	return recorded{args: readArgs("12"), result: answered(`{"data": {"repository": {"pullRequest": {"id": "PR_1", "state": "OPEN", ` +
		`"headRefOid": "` + qHead + `"` + fields + `}}}}`)}
}

// The reads the tests answer with.
const (
	waitingTurn = `, "isInMergeQueue": true, "mergeQueueEntry": {"state": "QUEUED", "headCommit": null}`
	autoQueued  = `, "isInMergeQueue": true, "autoMergeRequest": {"enabledAt": "2026-12-05T10:00:00Z"}`
	bothStopped = "auto-merge is off and it is out of the merge queue"
)

// stopSteps are the answers to the stop's two steps on PR_1.
var stopSteps = []recorded{mutation(autoOff, answered("{}")), mutation(dequeue, answered("{}"))}

// checkQueued fails the test unless the run printed want and made the calls kinds names.
func checkQueued(t *testing.T, host *seqHost, got, want printed, kinds ...string) {
	t.Helper()
	if got != want {
		t.Errorf("queued printed %+v\nwant %+v", got, want)
	}
	if !slices.Equal(host.kinds(), kinds) {
		t.Errorf("queued made the calls %q\nwant %q", host.kinds(), kinds)
	}
}

// A TERM the moment queued starts catching. If the TERM escaped the stop as an error,
// the run would end in error with the PR still queued; if the stop ran on the context the TERM ended,
// its steps would be cut short. Either goes red.
func TestQueuedTakesASignalAsItStartsCatchingAsAStop(t *testing.T) {
	host := &seqHost{t: t, answers: append([]recorded{{args: readArgs("12"), result: answered(stopRead)}}, stopSteps...)}
	got := runQueued(host, &fakeStops{early: "SIGTERM"}, &testClock{}, "600", "0")
	checkQueued(t, host, got, printed{queuedStopped, "stopped by SIGTERM\n" + bothStopped + "\n", ""},
		"read (cut short)", "read", "autoOff", "dequeue")
}

// A HUP during a read's gh call cuts the call short, and the stop that follows runs to the end
// though a TERM and an INT come while it runs. If the reads ran on a context the signal does not end,
// the call would finish; if the stop ran on the context the HUP ended, or on a new one a later signal
// ends, its steps would be cut short. Each goes red.
func TestQueuedCutsAGhCallShortAndStopsToTheEnd(t *testing.T) {
	stops := &fakeStops{}
	host := &seqHost{t: t, answers: append([]recorded{queueRead(waitingTurn)}, stopSteps...)}
	host.onCall = func(n int) {
		switch {
		case n == 2:
			stops.signal("SIGHUP")
		case n > 2:
			stops.signal("SIGTERM")
			stops.signal("SIGINT")
		}
	}
	got := runQueued(host, stops, &testClock{}, "600", "0")
	checkQueued(t, host, got, printed{queuedStopped, "stopped by SIGHUP\n" + bothStopped + "\n", ""},
		"read", "read (cut short)", "autoOff", "dequeue")
}

// An INT while a timeout's stop runs: Python's runs with its handler still in, so the INT cuts that
// stop short and the full stop runs in its place. If the timeout's stop ran on a context no signal
// ends, it would run to its end and the full stop would do its steps again; if the run took the cut
// step for its answer, it would end in error. Either goes red.
func TestQueuedSignalDuringATimeoutsStopStopsInFull(t *testing.T) {
	stops := &fakeStops{}
	host := &seqHost{t: t, answers: append([]recorded{queueRead(autoQueued)}, stopSteps...)}
	host.onCall = func(n int) {
		if n == 2 {
			stops.signal("SIGINT")
		}
	}
	got := runQueued(host, stops, &testClock{}, "0", "0")
	checkQueued(t, host, got, printed{queuedStopped, "stopped by SIGINT\n" + bothStopped + "\n", ""},
		"read", "autoOff (cut short)", "autoOff", "dequeue")
}

// A TERM that lands as the third failed read's gh exits on its own, so the call is not cut short: the
// wait ends on its own error, but the signal came first, so it is a stop, with stopPR's read and both
// steps. If only a wait that ended in error counted as stopped, the run would exit 3 with the PR's
// state unknown and auto-merge left on: this goes red.
func TestQueuedSignalAsAReadEndsIsAStop(t *testing.T) {
	stops := &fakeStops{}
	bad := failed(1, "HTTP 502: Bad Gateway (https://api.github.com/graphql)\n")
	host := &seqHost{t: t, answers: append([]recorded{{args: readArgs("12"), result: bad}, {args: readArgs("12"), result: bad},
		{args: readArgs("12"), result: bad}, {args: readArgs("12"), result: answered(stopRead)}}, stopSteps...)}
	host.onEnd = func(n int) {
		if n == 3 {
			stops.signal("SIGTERM")
		}
	}
	got := runQueued(host, stops, &testClock{}, "600", "0")
	checkQueued(t, host, got, printed{queuedStopped, "stopped by SIGTERM\n" + bothStopped + "\n", ""},
		"read", "read", "read", "read", "autoOff", "dequeue")
}

// A TERM while queued sleeps between reads ends the sleep. If queued waited for the sleep to end, the
// stop would wait with it; and if the poll reached the sleep as anything but 250 ms, the reads would
// come at another pace. Either goes red.
func TestQueuedSignalEndsItsSleep(t *testing.T) {
	stops, release := &fakeStops{}, make(chan struct{})
	var woke atomic.Bool
	t.Cleanup(func() { close(release) })
	clock := &testClock{onSleep: func(int) {
		stops.signal("SIGTERM")
		select { // held until the test ends, but never past a short bound, so a broken wait still ends
		case <-release:
		case <-time.After(2 * time.Second):
		}
		woke.Store(true)
	}}
	host := &seqHost{t: t, answers: append([]recorded{queueRead(waitingTurn)}, stopSteps...)}
	got := runQueued(host, stops, clock, "600", "0.25")
	checkQueued(t, host, got, printed{queuedStopped, "stopped by SIGTERM\n" + bothStopped + "\n", ""}, "read", "autoOff", "dequeue")
	if woke.Load() {
		t.Error("queued waited for its sleep to end after the TERM; want the TERM to end the sleep")
	}
	clock.mu.Lock()
	defer clock.mu.Unlock()
	if !slices.Equal(clock.sleeps, []time.Duration{250 * time.Millisecond}) {
		t.Errorf("queued slept %v; want one sleep of 250ms", clock.sleeps)
	}
}

// The deadlines, with 100 seconds of CI, on a clock that moves by step a sleep. A merge group's is
// WaitLimit from its start. If it were the 100 seconds, ran from the enqueue, or restarted on each read
// of the same merge group, or a group taken apart left its deadline in place rather than waiting its
// turn afresh (TURNS deadlines from then), the timeout would come at another read: this goes red. A run
// past 50 sleeps is stopped, so a deadline that never comes ends the test.
func TestQueuedDeadlines(t *testing.T) {
	entry := func(state, oid string) string {
		return `, "isInMergeQueue": true, "mergeQueueEntry": {"state": "` + state + `", "headCommit": ` + oid + `}`
	}
	for _, c := range []struct {
		name   string
		step   time.Duration
		reads  []recorded
		last   string
		nreads int
	}{
		{"its group's from its start, not restarted by the same group", WaitLimit / 4,
			[]recorded{queueRead(entry("QUEUED", `{"oid": "G1"}`)), queueRead(entry("AWAITING_CHECKS", `{"oid": "G1"}`))},
			"in the merge queue", 6},
		{"a group taken apart waits its turn afresh", 30 * time.Second,
			[]recorded{queueRead(entry("AWAITING_CHECKS", `{"oid": "G1"}`)), queueRead(entry("QUEUED", `{"oid": "G1"}`)),
				queueRead(entry("QUEUED", "null"))},
			"waiting its turn in the merge queue", 22},
	} {
		t.Run(c.name, func(t *testing.T) {
			stops := &fakeStops{}
			clock := &testClock{at: time.Unix(1796466030, 0), step: c.step, onSleep: func(n int) {
				if n > 50 {
					stops.signal("SIGTERM")
				}
			}}
			host := &seqHost{t: t, answers: append(c.reads, stopSteps...)}
			got := runQueued(host, stops, clock, "100", "30")
			want := slices.Repeat([]string{"read"}, c.nreads)
			checkQueued(t, host, got, printed{queuedTimeout, "timeout (" + c.last + ")\nit is out of the merge queue\n", ""}, append(want, "dequeue")...)
		})
	}
}

// A merge group whose checks stay queued past the 100 seconds of CI, for an hour, and then pass: the PR
// merges, and nothing turns auto-merge off or takes it out of the queue. If the group's wait ended at
// the CI deadline, as it did, the run would stop the PR at its fifth read: this goes red.
func TestQueuedGroupOutlastsTheCIDeadline(t *testing.T) {
	const waits = 120
	reads := append(slices.Repeat([]recorded{queuedRateInGroup}, waits), mergedRead)
	host := &seqHost{t: t, answers: reads}
	got := runQueued(host, &fakeStops{}, &testClock{at: time.Unix(1796466030, 0)}, "100", "30")
	checkQueued(t, host, got, printed{queuedMerged, "merged M1\n", ""}, slices.Repeat([]string{"read"}, waits+1)...)
}

// A read queued's except takes as missed: three in a row are an error, and with no read before them
// the PR's state is unknown. If a read Python's KeyError or TypeError fails on ended the run at once,
// or its line were worded other than Python's, this goes red. So it does if a state that is not a
// string, which Python's .lower() fails on outside that except, were taken as missed.
func TestQueuedReadsAsPython(t *testing.T) {
	unknown := "\nits state is unknown: " + byHand + "\n"
	for _, c := range []struct {
		name, repo, want string
		reads            int
	}{
		{"no pullRequest", `{}`, "error 'pullRequest' (3 reads in a row failed)" + unknown, 3},
		{"null", `{"pullRequest": null}`, "error 'NoneType' object is not subscriptable (3 reads in a row failed)" + unknown, 3},
		{"a list", `{"pullRequest": [1]}`, "error list indices must be integers or slices, not str (3 reads in a row failed)" + unknown, 3},
		{"a string", `{"pullRequest": "x"}`, "error string indices must be integers, not 'str' (3 reads in a row failed)" + unknown, 3},
		{"a number", `{"pullRequest": 5}`, "error 'int' object is not subscriptable (3 reads in a row failed)" + unknown, 3},
		{"a float", `{"pullRequest": 5.5}`, "error 'float' object is not subscriptable (3 reads in a row failed)" + unknown, 3},
		{"a bool", `{"pullRequest": true}`, "error 'bool' object is not subscriptable (3 reads in a row failed)" + unknown, 3},
		{"no state", `{"pullRequest": {}}`, "error 'state' (3 reads in a row failed)" + unknown, 3},
		{"a state not a string", `{"pullRequest": {"id": "PR_1", "state": 5, "headRefOid": "` + qHead + `"}}`,
			"error 'int' object has no attribute 'lower'\n", 1},
	} {
		host := &seqHost{t: t, answers: []recorded{{args: readArgs("12"), result: answered(`{"data": {"repository": ` + c.repo + `}}`)}}}
		got := runQueued(host, &fakeStops{}, &testClock{}, "600", "0")
		if got != (printed{ciError, c.want, ""}) || len(host.calls) != c.reads {
			t.Errorf("%s: queued printed %+v after %d calls\nwant exit 3, %q after %d", c.name, got, len(host.calls), c.want, c.reads)
		}
	}
}

// What Python fails on before any gh call: a missing argument, a float() or int() refuses, a repo
// that is not <owner>/<name>. Python reads the arguments in order, so a float it refuses comes before
// a missing argument after it. If any of these ran a read, or failed with another text, this goes red.
func TestQueuedRefusesItsArgumentsBeforeAnyCall(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"o/r", "12", qHead}, "error list index out of range\n"},
		{[]string{"o/r", "12", qHead, "main", "0", "600"}, "error list index out of range\n"},
		{[]string{"o/r", "12", qHead, "main", "0", "x"}, "error could not convert string to float: 'x'\n"},
		{[]string{"o/r", "12", qHead, "main", "soon", "600", "0"}, "error could not convert string to float: 'soon'\n"},
		{[]string{"o", "12", qHead, "main", "0", "600", "0"}, "error not enough values to unpack (expected 2, got 1)\n"},
		{[]string{"o/r", "1x", qHead, "main", "0", "600", "0"}, "error invalid literal for int() with base 10: '1x'\n"},
	} {
		host := &seqHost{t: t}
		var stdout bytes.Buffer
		code := CIGate(Deps{Host: host, Stdout: &stdout, Now: (&testClock{}).now, StopContext: (&fakeStops{}).context}, append([]string{"queued"}, c.args...))
		if code != ciError || stdout.String() != c.want || len(host.calls) != 0 {
			t.Errorf("%q: exit %d, printed %q, ran %q; want exit 3, %q, no call", c.args, code, stdout.String(), host.calls, c.want)
		}
	}
}

// If pyFloatStr read a number float() refuses, refused one it reads, or worded its error other than
// Python's way, queued would wait on another deadline or poll than Python: this goes red.
func TestPyFloatStrReadsAsPython(t *testing.T) {
	refused := func(repr string) string { return "could not convert string to float: " + repr }
	for _, c := range []struct {
		in   string
		want any // a float64, or the error's text
	}{
		{"1", 1.0}, {" 1.5 ", 1.5}, {"1_000.5", 1000.5}, {"1e3", 1000.0}, {".5", 0.5}, {"5.", 5.0}, {"+.5e-3", 0.0005},
		{"1e1_0", 1e10}, {"١.٥", 1.5}, {" 1 ", 1.0}, {"1e400", math.Inf(1)}, {"-Infinity", math.Inf(-1)}, {"inf", math.Inf(1)},
		{"1__0", refused("'1__0'")}, {"1_e3", refused("'1_e3'")}, {"1e_3", refused("'1e_3'")}, {"_1", refused("'_1'")},
		{"0x10", refused("'0x10'")}, {"", refused("''")}, {"1 2", refused("'1 2'")}, {"infinit", refused("'infinit'")},
		{"1.5\x00", refused(`'1.5\x00'`)}, {"\x7f1", refused(`'\x7f1'`)},
	} {
		got, err := pyFloatStr(c.in)
		var have any = got
		if err != nil {
			have = err.Error()
		}
		if have != c.want {
			t.Errorf("pyFloatStr(%q) = %v; want %v", c.in, have, c.want)
		}
	}
	for _, in := range []string{"nan", "NaN", "+nan", "-nan"} {
		if got, err := pyFloatStr(in); err != nil || !math.IsNaN(got) {
			t.Errorf("pyFloatStr(%q) = %v, %v; want NaN", in, got, err)
		}
	}
}

// If sleepLength rounded a length other than away from zero, or let a length time.sleep refuses
// through, or checked its refusals in another order, queued would sleep where Python fails, or fail
// with another text: this goes red.
func TestSleepLengthAsPython(t *testing.T) {
	const neg, nan, overflow = "sleep length must be non-negative", "Invalid value NaN (not a number)", "timestamp out of range for C PyTime_t"
	for _, c := range []struct {
		in   float64
		want any // a time.Duration, or the error's text
	}{
		{0.25, 250 * time.Millisecond}, {math.Copysign(0, -1), time.Duration(0)}, {1e-10, time.Nanosecond}, {-1e-10, neg},
		{-1, neg}, {math.NaN(), nan}, {math.Inf(1), overflow}, {math.Inf(-1), overflow}, {1e30, overflow}, {-1e30, overflow},
	} {
		got, err := sleepLength(c.in)
		var have any = got
		if err != nil {
			have = err.Error()
		}
		if have != c.want {
			t.Errorf("sleepLength(%v) = %v; want %v", c.in, have, c.want)
		}
	}
}

// If pyEqual told apart values Python's == holds equal (5 and 5.0, True and 1, an object's keys in
// another order), or held equal ones it tells apart, queued would restart a merge group's deadline
// where Python does not, or the reverse: this goes red.
func TestPyEqualAsPython(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{`"G1"`, `"G1"`, true}, {`"G1"`, `"G2"`, false}, {`null`, `"G1"`, false}, {`5`, `5.0`, true}, {`true`, `1`, true},
		{`[1]`, `[1.0]`, true}, {`[true]`, `[1]`, true}, {`{"a": 1, "b": 2}`, `{"b": 2, "a": 1}`, true},
		{`{"a": 1}`, `{"a": 2}`, false}, {`[1]`, `[1, 2]`, false}, {`["G1"]`, `["G2"]`, false}, {`[1]`, `"x"`, false}, {`{"a": 1}`, `[1]`, false},
	} {
		if got := pyEqual(gqlRead(t, c.a), gqlRead(t, c.b)); got != c.want {
			t.Errorf("pyEqual(%s, %s) = %v; want %v", c.a, c.b, got, c.want)
		}
	}
}

// queueStart is the epoch second the queue-state tests enqueue at, and their clock's start.
const queueStart = 1796466030

// runQueuedAt runs `queued o/r 12 <qHead> main <queueStart> 600 60` on a clock that starts at the
// enqueue and moves 60 seconds a sleep, a TERM stopping a run past 20 sleeps, so a wait that never ends
// ends the test.
func runQueuedAt(host *seqHost) printed {
	stops := &fakeStops{}
	clock := &testClock{at: time.Unix(queueStart, 0), step: time.Minute, onSleep: func(n int) {
		if n > 20 {
			stops.signal("SIGTERM")
		}
	}}
	var stdout, stderr bytes.Buffer
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr, Now: clock.now, Sleep: clock.sleep,
		StopContext: stops.context, IgnoreStops: func(f func()) { f() }}
	code := CIGate(d, []string{"queued", "o/r", "12", qHead, "main", strconv.Itoa(queueStart), "600", "60"})
	return printed{code, stdout.String(), stderr.String()}
}

// The reads of an auto-merge PR the queue does not hold, in a mergeStateStatus.
func autoOutOfQueue(state string) string {
	return `, "isInMergeQueue": false, "autoMergeRequest": {"enabledAt": "2026-12-09T01:35:22Z"}, "mergeQueueEntry": null, "mergeStateStatus": "` + state + `"`
}

// mergedRead is the read of PR_1 merged at qHead with merge commit M1.
var mergedRead = recorded{args: readArgs("12"), result: answered(`{"data": {"repository": {"pullRequest": {"id": "PR_1", "state": "MERGED", ` +
	`"headRefOid": "` + qHead + `", "isInMergeQueue": false, "mergeCommit": {"oid": "M1"}, "mergeQueueEntry": null}}}}`)}

// What PR 1633 read for 26 minutes: auto-merge on, no queue entry, DIRTY. If queued waited on it as
// auto-merge waiting for checks, or refused without turning auto-merge off, or gave it another exit
// than the one merge resolves a conflict on, or worded the refusal so it no longer ends with the
// merge-in the review agent sends the builder, this goes red.
func TestQueuedStopsAtOnceOnAConflictTheQueueNeverTakes(t *testing.T) {
	host := &seqHost{t: t, answers: append([]recorded{queueRead(autoOutOfQueue(dirty))}, stopSteps...)}
	got := runQueuedAt(host)
	checkQueued(t, host, got, printed{queuedConflict, "#12 conflicts with main (GitHub reads it DIRTY), and the merge queue never takes a PR " +
		"that conflicts (auto-merge is off), which only the builder can resolve: merge origin/main in, push, and merge the new head\n", ""},
		"read", "autoOff")
}

// A PR with a queue entry waits as before, whatever its mergeStateStatus reads, and so does an
// auto-merge PR that something holds back (BLOCKED) or that GitHub has had under entryWait to
// enqueue, counted from its first clear read after a held-back one. If the conflict stop ignored the
// entry, or the dropped-enqueue error came before entryWait, for a held-back PR, or counted from the
// enqueue, the run would stop before the merge: this goes red.
func TestQueuedWaitsWithAnEntryOrWhileAutoMergeMayYetEnqueue(t *testing.T) {
	inQueue := `, "isInMergeQueue": true, "mergeStateStatus": "DIRTY", "mergeQueueEntry": {"state": "AWAITING_CHECKS", "headCommit": {"oid": "G1"}}`
	for _, c := range []struct {
		name  string
		reads []recorded
	}{
		{"an entry, DIRTY", []recorded{queueRead(inQueue), queueRead(inQueue)}},
		{"auto-merge, BLOCKED past entryWait", slices.Repeat([]recorded{queueRead(autoOutOfQueue("BLOCKED"))}, 7)},
		{"auto-merge, BLOCKED and APPROVED", slices.Repeat([]recorded{queueRead(autoOutOfQueue("BLOCKED") + `, "reviewDecision": "APPROVED"`)}, 7)},
		{"in the queue, REVIEW_REQUIRED", slices.Repeat([]recorded{queueRead(autoQueued + queuedReviewRequired)}, 2)},
		{"auto-merge, CLEAN under entryWait", slices.Repeat([]recorded{queueRead(autoOutOfQueue("CLEAN"))}, 5)},
		{"auto-merge, BLOCKED past entryWait, then CLEAN under it", append(slices.Repeat([]recorded{queueRead(autoOutOfQueue("BLOCKED"))}, 7),
			slices.Repeat([]recorded{queueRead(autoOutOfQueue("CLEAN"))}, 5)...)},
	} {
		t.Run(c.name, func(t *testing.T) {
			host := &seqHost{t: t, answers: append(c.reads, mergedRead)}
			got := runQueuedAt(host)
			checkQueued(t, host, got, printed{queuedMerged, "merged M1\n", ""}, slices.Repeat([]string{"read"}, len(c.reads)+1)...)
		})
	}
}

// An auto-merge PR GitHub reads CLEAN but never adds to the queue: the read entryWait after the
// first one (the sixth, a minute apart) is an error, with auto-merge off. If queued waited on it to its
// turns bound, as it did before, the run would end on the test's TERM: this goes red.
func TestQueuedErrsWhenGitHubNeverEnqueuesAClearPR(t *testing.T) {
	host := &seqHost{t: t, answers: append([]recorded{queueRead(autoOutOfQueue("CLEAN"))}, stopSteps...)}
	got := runQueuedAt(host)
	checkQueued(t, host, got, printed{ciError, "error auto-merge is on and GitHub reads #12 as CLEAN, but has not added it to the merge queue " +
		"in 300 seconds\nauto-merge is off\n", ""}, "read", "read", "read", "read", "read", "read", "autoOff")
}

// The conflict stop when auto-merge will not turn off: the builder's push could then merge before its
// review, so it is an error with what is left by hand, and no merge-in for the builder. If the
// refusal went out whatever the stop did, this goes red.
func TestQueuedConflictWithAutoMergeStillOnIsAnError(t *testing.T) {
	host := &seqHost{t: t, answers: []recorded{queueRead(autoOutOfQueue(dirty)), mutation(autoOff, failed(1, "HTTP 502: Bad Gateway\n"))}}
	got := runQueuedAt(host)
	checkQueued(t, host, got, printed{ciError, "error #12 conflicts with main (GitHub reads it DIRTY), and the merge queue never takes a PR " +
		"that conflicts\ndisablePullRequestAutoMerge failed (gh api graphql -f id=PR_1 -f " + autoOff + ": HTTP 502: Bad Gateway): " + byHand + "\n", ""}, "read", "autoOff")
}

// queuedReviewRequired is the member of a read of a PR that lacks a review the repo requires.
const queuedReviewRequired = `, "reviewDecision": "REVIEW_REQUIRED"`

// Auto-merge on, no queue entry, and a required review missing: the first read ends the wait with
// auto-merge off. If queued waited on it as auto-merge waiting for checks, the run would end on the
// test's TERM: this goes red.
func TestQueuedHoldsAPRThatWaitsOnARequiredReview(t *testing.T) {
	host := &seqHost{t: t, answers: append([]recorded{queueRead(autoOutOfQueue("BLOCKED") + queuedReviewRequired)}, stopSteps...)}
	got := runQueuedAt(host)
	checkQueued(t, host, got, printed{queuedReview, "#12 waits on an approving review the repo requires (GitHub reads it REVIEW_REQUIRED)\n" +
		"auto-merge is off\n", ""}, "read", "autoOff")
	if !strings.Contains(queueQuery, " reviewDecision ") {
		t.Error("queued's read asks GitHub for no reviewDecision")
	}
}

// The review hold when auto-merge will not turn off: a later push could merge once the review comes, so
// it is an error with what is left by hand. If the hold went out whatever the stop did, this goes red.
func TestQueuedReviewWithAutoMergeStillOnIsAnError(t *testing.T) {
	host := &seqHost{t: t, answers: []recorded{queueRead(autoOutOfQueue("BLOCKED") + queuedReviewRequired), mutation(autoOff, failed(1, "HTTP 502: Bad Gateway\n"))}}
	got := runQueuedAt(host)
	checkQueued(t, host, got, printed{ciError, "error #12 waits on an approving review the repo requires (GitHub reads it REVIEW_REQUIRED)\n" +
		"disablePullRequestAutoMerge failed (gh api graphql -f id=PR_1 -f " + autoOff + ": HTTP 502: Bad Gateway): " + byHand + "\n", ""}, "read", "autoOff")
}

// The reads of the removal-reason tests: PR_1 in the queue in merge group queuedGroup, then out of it
// with a removal since the enqueue for reason.
const queuedGroup = "group0123456789"

var queuedInGroup = queueRead(`, "isInMergeQueue": true, "mergeQueueEntry": {"state": "AWAITING_CHECKS", "headCommit": {"oid": "` + queuedGroup + `"}}`)

func queuedRemovedFor(reason string) recorded {
	return queueRead(`, "isInMergeQueue": false, "mergeQueueEntry": null, "timelineItems": {"nodes": [{"reason": "` + reason + `", "createdAt": "` + after + `"}]}`)
}

// queuedGroupChecks are dequeued's reads of the merge group's checks, all green, and the kinds
// seqHost names them by.
func queuedGroupChecks() ([]recorded, []string) {
	reads := commitReads(queuedGroup, []string{okRun}, nil)
	var kinds []string
	for _, r := range reads {
		kinds = append(kinds, Repr(r.args))
	}
	return reads, kinds
}

// PR 2012 on 2026-12-13: the queue removed it with the reason merged while GitHub still read it
// open, and the next read had it MERGED. If queued took every removal for a dequeue, as it did, the
// run would end on the open read with dequeued's line and merge would skip main's CI and reconcile:
// this goes red, in either case of the reason.
func TestQueuedRemovalForMergedWaitsForTheMerge(t *testing.T) {
	for _, reason := range []string{"MERGED", "merged"} {
		t.Run(reason, func(t *testing.T) {
			host := &seqHost{t: t, answers: []recorded{queuedInGroup, queuedRemovedFor(reason), mergedRead}}
			got := runQueuedAt(host)
			checkQueued(t, host, got, printed{queuedMerged, "merged M1\n", ""}, "read", "read", "read")
		})
	}
}

// A PR that still reads open readTries reads after a removal for merged is a dequeue, as before the
// wait for the merge, so a lag that lasts cannot hang the run. If the wait had no bound, the run would
// end on the test's TERM; if it gave up sooner, it would make fewer reads: either goes red.
func TestQueuedRemovalForMergedStillOpenIsADequeue(t *testing.T) {
	checks, kinds := queuedGroupChecks()
	host := &seqHost{t: t, answers: append([]recorded{queuedInGroup, queuedRemovedFor("merged")}, checks...)}
	got := runQueuedAt(host)
	reads := slices.Repeat([]string{"read"}, 1+readTries)
	checkQueued(t, host, got, printed{queuedOut, "dequeued (merged): no red check on the merge group's commit group01\n", ""}, append(reads, kinds...)...)
}

// A removal for any other reason is a dequeue on the read that first shows it, as it always was. If
// the wait for the merge took in other reasons too, the run would read the PR again; if a conflict had
// any other dequeue's exit, merge would not try to resolve it: either goes red.
func TestQueuedRemovalForAnotherReasonIsADequeueAtOnce(t *testing.T) {
	for reason, code := range map[string]int{"failed_checks": queuedOut, "MERGE_CONFLICT": queuedConflict, "merge_conflict": queuedConflict} {
		t.Run(reason, func(t *testing.T) {
			checks, kinds := queuedGroupChecks()
			host := &seqHost{t: t, answers: append([]recorded{queuedInGroup, queuedRemovedFor(reason)}, checks...)}
			got := runQueuedAt(host)
			checkQueued(t, host, got, printed{code, "dequeued (" + reason + "): no red check on the merge group's commit group01\n", ""},
				append([]string{"read", "read"}, kinds...)...)
		})
	}
}

// A dequeue for a conflict whose auto-merge will not turn off is no conflict merge may resolve: the head
// it would push could merge before its CI and the dropped-lines hold. If it gave the conflict exit
// whatever the stop did, this goes red.
func TestQueuedConflictDequeueWithAutoMergeStillOnIsADequeue(t *testing.T) {
	checks, kinds := queuedGroupChecks()
	removed := queueRead(`, "isInMergeQueue": false, "autoMergeRequest": {"enabledAt": "x"}, "mergeQueueEntry": null, ` +
		`"timelineItems": {"nodes": [{"reason": "merge_conflict", "createdAt": "` + after + `"}]}`)
	answers := append([]recorded{queuedInGroup, removed}, checks...)
	host := &seqHost{t: t, answers: append(answers, mutation(autoOff, failed(1, "HTTP 502: Bad Gateway\n")))}
	got := runQueuedAt(host)
	checkQueued(t, host, got, printed{queuedOut, "dequeued (merge_conflict): no red check on the merge group's commit group01; " +
		"disablePullRequestAutoMerge failed (gh api graphql -f id=PR_1 -f " + autoOff + ": HTTP 502: Bad Gateway): " + byHand + "\n", ""},
		append(append([]string{"read", "read"}, kinds...), "autoOff")...)
}

// runQueuedNaps runs queued on a clock that moves by each sleep's length, with a poll of 20 seconds
// and SWARM_MERGE_POLL as set (empty for none), and returns the sleeps it made.
func runQueuedNaps(t *testing.T, poll string, set map[string]string, reads ...recorded) []time.Duration {
	t.Helper()
	t.Setenv("SWARM_SLEEP_SCALE", "") // the in-queue nap is scaled by the process's own scale, so pin it
	host := &seqHost{t: t, answers: reads}
	clock := &testClock{at: time.Unix(queueStart, 0)}
	var stdout, stderr bytes.Buffer
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr, Now: clock.now, Sleep: clock.sleep, Getenv: func(k string) string { return set[k] },
		StopContext: (&fakeStops{}).context, IgnoreStops: func(f func()) { f() }}
	code := CIGate(d, []string{"queued", "o/r", "12", qHead, "main", strconv.Itoa(queueStart), "6000", poll})
	if code != queuedMerged {
		t.Fatalf("queued exited %d: %s", code, stdout.String())
	}
	return clock.sleeps
}

// While the PR is in the queue the nap is 60 seconds with no poll set, the poll when it is longer,
// and the set poll when one is set; before the queue and after the merge it is the poll. If the nap
// stayed at the poll, or ignored a set poll, this goes red.
func TestQueuedNapsAMinuteInTheQueue(t *testing.T) {
	inQueue := []recorded{queueRead(waitingTurn), queueRead(waitingTurn), queueRead(waitingTurn), mergedRead}
	sec := time.Second
	set := map[string]string{queuedPollVar: "20"}
	checkNaps(t, "no poll set", runQueuedNaps(t, "20", nil, inQueue...), []time.Duration{60 * sec, 60 * sec, 60 * sec})
	checkNaps(t, "a longer poll", runQueuedNaps(t, "120", nil, inQueue...), []time.Duration{120 * sec, 120 * sec, 120 * sec})
	checkNaps(t, "a poll set", runQueuedNaps(t, "20", set, inQueue...), []time.Duration{20 * sec, 20 * sec, 20 * sec})
	notYet := []recorded{queueRead(""), queueRead(""), mergedRead}
	checkNaps(t, "before the queue", runQueuedNaps(t, "20", nil, notYet...), []time.Duration{20 * sec, 20 * sec})
	lag := []recorded{queueRead(waitingTurn), {args: mergedRead.args, result: answered(`{"data": {"repository": {"pullRequest": {"id": "PR_1", ` +
		`"state": "MERGED", "headRefOid": "` + qHead + `", "mergeCommit": null}}}}`)}, mergedRead}
	checkNaps(t, "after the merge", runQueuedNaps(t, "20", nil, lag...), []time.Duration{60 * sec, 20 * sec})
}

// checkNaps fails the test unless got is want.
func checkNaps(t *testing.T, why string, got, want []time.Duration) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: queued napped %v; want %v", why, got, want)
	}
}
