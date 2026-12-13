package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// signalsFixture is the entry the signals tests run in a child process: this test binary, run as the
// command through TestMain.
const signalsFixture = "signals-fixture"

// childWait bounds each wait of the child and of the test on it, so a child the test lost ends.
const childWait = 30 * time.Second

// settle is how long the test waits after sending a signal that must not end the child. A signal at
// Go's default ends the process in far less, so a child that outlives it lived through the signal.
const settle = 500 * time.Millisecond

func init() {
	register(signalsFixture, entry{fixture: true, run: signalsFixtureRun})
}

// signalsFixtureRun is the child. Its argument picks the helper it runs, and it prints a line at each
// step, then waits for a line on stdin, so the test sends its signals at a known step. At stdin's end,
// or after childWait for a signal, it exits 1.
//
//	context  stopContext: "armed", then on the cancel it releases and prints "cancelled by <cause>",
//	         then "alive"
//	span     ignoreStops: "inside" the span, "after" it returns, "alive", then a last wait
//	report-* signalsReportCatch (signalsReportFixture)
func signalsFixtureRun(c *call) int {
	in := bufio.NewScanner(c.stdin)
	say := func(line string) { _, _ = fmt.Fprintln(c.stdout, line) }
	switch strings.Join(c.args, " ") {
	case "context":
		ctx, release := stopContext(context.Background())
		say("armed")
		select {
		case <-ctx.Done():
		case <-time.After(childWait):
			return 1
		}
		release()
		say("cancelled by " + context.Cause(ctx).Error())
		if !in.Scan() {
			return 1
		}
		say("alive")
		return 0
	case "span":
		read := false
		ignoreStops(func() {
			say("inside")
			read = in.Scan()
		})
		if !read {
			return 1
		}
		say("after")
		if !in.Scan() {
			return 1
		}
		say("alive")
		in.Scan()
		return 0
	case "report-read", "report-hung", "report-stopped":
		return signalsReportFixture(in, say, c.args[0])
	}
	return exitUsage
}

// signalsReadSeconds is how long the report fixture's read runs unless the cancel kills it: longer
// than childWait, so a read the cancel missed is still running when the test gives up on it.
const signalsReadSeconds = "60"

// signalsReportFixture is the child for signalsReportCatch, as a report entry calls it. Its cleanup
// prints "cleanup" and its exit "exit <code>", and returns, so the test sees each run and the child
// goes on. After its mode's steps, a line on stdin makes it return: it calls the stop, as the entry's
// defer does, and prints "stopped".
//
//	report-read     starts a read (sleep) under the context and prints "armed". Once the cancel has
//	                ended the read, it prints "cancelled by <cause>".
//	report-hung     prints "armed" and starts no read: the entry does not return on the cancel.
//	report-stopped  calls the stop at once and prints "stopped", then waits on stdin, where a signal
//	                finds no catch.
func signalsReportFixture(in *bufio.Scanner, say func(string), mode string) int {
	ctx, stop := signalsReportCatch(context.Background(), func() { say("cleanup") },
		func(code int) { say(fmt.Sprintf("exit %d", code)) })
	switch mode {
	case "report-stopped":
		stop()
		say("stopped")
		in.Scan()
		return 1
	case "report-read":
		read := exec.CommandContext(ctx, "sleep", signalsReadSeconds)
		if err := read.Start(); err != nil {
			return 1
		}
		say("armed")
		_ = read.Wait()
		if ctx.Err() == nil {
			return 1
		}
		say("cancelled by " + context.Cause(ctx).Error())
	default:
		say("armed")
	}
	if !in.Scan() {
		return 1
	}
	stop()
	say("stopped")
	return 0
}

// child is a running signalsFixture.
type child struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	lines  chan string   // what it prints, closed at the end of its stdout
	exited chan struct{} // closed once it has exited
	stderr bytes.Buffer  // read only once exited is closed
}

// startChild runs signalsFixture with args in a child process, which the test's cleanup kills.
func startChild(t *testing.T, args ...string) *child {
	t.Helper()
	c := &child{t: t, lines: make(chan string, 16), exited: make(chan struct{})}
	c.cmd = exec.Command(os.Args[0], append([]string{signalsFixture}, args...)...)
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	c.cmd.Env = append(base, runMainEnv+"=1")
	c.cmd.Stderr = &c.stderr
	stdin, err := c.cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	c.stdin = stdin
	out, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c.cmd.Stdout = w
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = w.Close() // the child holds its own copy
	go func() {
		defer close(c.lines)
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			c.lines <- sc.Text()
		}
	}()
	go func() {
		_ = c.cmd.Wait()
		close(c.exited)
	}()
	t.Cleanup(func() {
		_ = c.cmd.Process.Kill()
		<-c.exited
		_ = out.Close()
	})
	return c
}

// state is how the child ended, for a failure's message.
func (c *child) state() string {
	select {
	case <-c.exited:
		return fmt.Sprintf("%s, stderr %q", c.cmd.ProcessState, c.stderr.String())
	default:
		return "still running"
	}
}

// expect fails the test unless the child's next line is want.
func (c *child) expect(want string) {
	c.t.Helper()
	select {
	case got, ok := <-c.lines:
		if !ok {
			c.ends()
			c.t.Fatalf("the child ended before it printed %q: %s", want, c.state())
		}
		if got != want {
			c.t.Fatalf("the child printed %q, want %q", got, want)
		}
	case <-time.After(childWait):
		c.t.Fatalf("the child printed nothing in %s, want %q", childWait, want)
	}
}

// survive sends sigs one by one, then fails the test if the child ends within settle.
func (c *child) survive(sigs ...syscall.Signal) {
	c.t.Helper()
	for _, s := range sigs {
		if err := c.cmd.Process.Signal(s); err != nil {
			c.t.Fatalf("sending %s: %v (%s)", s, err, c.state())
		}
	}
	select {
	case <-c.exited:
		c.t.Fatalf("the child ended on %v: %s", sigs, c.state())
	case <-time.After(settle):
	}
}

// next lets the child go on to its next step.
func (c *child) next() {
	c.t.Helper()
	if _, err := io.WriteString(c.stdin, "\n"); err != nil {
		c.t.Fatalf("writing to the child: %v (%s)", err, c.state())
	}
}

// ends fails the test unless the child exits within childWait, and returns how.
func (c *child) ends() *os.ProcessState {
	c.t.Helper()
	select {
	case <-c.exited:
		return c.cmd.ProcessState
	case <-time.After(childWait):
		c.t.Fatalf("the child did not end in %s", childWait)
		return nil
	}
}

// silent fails the test if the child has printed a line it has not read yet.
func (c *child) silent() {
	c.t.Helper()
	select {
	case got, ok := <-c.lines:
		if ok {
			c.t.Fatalf("the child printed %q, want nothing yet", got)
		}
		c.t.Fatalf("the child ended: %s", c.state())
	default:
	}
}

// done fails the test unless the child ends its output with no further line within wait.
func (c *child) done(wait time.Duration) {
	c.t.Helper()
	select {
	case got, ok := <-c.lines:
		if ok {
			c.t.Fatalf("the child printed %q, want no more lines", got)
		}
	case <-time.After(wait):
		c.t.Fatalf("the child's output did not end in %s", wait)
	}
}

// allStops is the three signals the Python ci_gate's queued takes as a stop and its stop ignores.
var allStops = []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT}

// If a TERM, HUP or INT while the context is armed ends the process, or does not cancel the context,
// or the cause does not name the signal as the Python ci_gate's Stopped does, this goes red. So it does if the
// three are not ignored from that first signal on: after the release, a second signal would end the
// run in the middle of the stop the first one started.
func TestStopContextCatchesEachSignal(t *testing.T) {
	// The names are written out here, not taken from signals.go, so a change there goes red.
	cases := []struct {
		sig  syscall.Signal
		name string
	}{{syscall.SIGTERM, "SIGTERM"}, {syscall.SIGHUP, "SIGHUP"}, {syscall.SIGINT, "SIGINT"}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "context")
			c.expect("armed")
			if err := c.cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			c.expect("cancelled by " + tc.name)
			c.survive(allStops...)
			c.next()
			c.expect("alive")
			if st := c.ends(); st.ExitCode() != 0 {
				t.Errorf("the child ended %s, want exit 0", c.state())
			}
		})
	}
}

// If a TERM, HUP or INT inside ignoreStops' span ends the process, a stop would be cut off with the
// PR half undone; if the span gives them back their default when it ends, a late signal would end the
// run before it prints what the stop did; and if it ignores SIGQUIT too, a QUIT would no longer end
// the run. Each goes red.
func TestIgnoreStopsIgnoresTheStopsAlone(t *testing.T) {
	c := startChild(t, "span")
	c.expect("inside")
	c.survive(allStops...)
	c.next()
	c.expect("after")
	c.survive(allStops...)
	c.next()
	c.expect("alive")
	if err := c.cmd.Process.Signal(syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	if st := c.ends(); st.Success() {
		t.Errorf("the child ended %s on SIGQUIT, want a failure", c.state())
	}
}

// signalsReportCases are the three signals a report's catch takes, each with the name its cause
// carries and the exit code bash's report ends with on it. They are written out here, not taken from
// signals.go, so a change there goes red.
var signalsReportCases = []struct {
	sig  syscall.Signal
	name string
	code int
}{{syscall.SIGTERM, "SIGTERM", 143}, {syscall.SIGHUP, "SIGHUP", 129}, {syscall.SIGINT, "SIGINT", 130}}

// If a TERM, HUP or INT does not cancel the report's context (with the signal's name as its cause),
// the read under it is never killed; if the catch runs its cleanup and exit before the entry returns,
// a real exit would often leave that read running; if a signal after the first ends the run, the
// cleanup is cut short; if the cleanup runs twice, or the exit code is not 128+N, the report does
// not end as bash's does. Each goes red.
func TestSignalsReportCatchEndsTheReport(t *testing.T) {
	t.Parallel()
	for _, tc := range signalsReportCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "report-read")
			c.expect("armed")
			if err := c.cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			c.expect("cancelled by " + tc.name)
			c.survive(allStops...)
			c.silent()
			c.next()
			c.expect("cleanup")
			c.expect(fmt.Sprintf("exit %d", tc.code))
			c.expect("stopped")
			c.done(childWait)
			if st := c.ends(); st.ExitCode() != 0 {
				t.Errorf("the child ended %s, want exit 0", c.state())
			}
		})
	}
}

// If the catch waits for the entry with no bound, a report whose read ignores the cancel never ends
// after a TERM, and this goes red.
func TestSignalsReportCatchBoundsTheWait(t *testing.T) {
	t.Parallel()
	c := startChild(t, "report-hung")
	c.expect("armed")
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	c.expect("cleanup")
	c.expect("exit 143")
	c.next()
	c.expect("stopped")
	c.done(childWait)
}

// If the stop leaves the catch running, a TERM, HUP or INT after the report has ended would run its
// cleanup, and this goes red. The test waits past the catch's bound, so a catch that waits for a
// return that never comes is caught too. How the child then ends is left alone: one started with
// the signals ignored, as a test after ignoreStops starts it, lives through them.
func TestSignalsReportStopEndsTheCatch(t *testing.T) {
	t.Parallel()
	for _, tc := range signalsReportCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := startChild(t, "report-stopped")
			c.expect("stopped")
			if err := c.cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			select {
			case got, ok := <-c.lines:
				if ok {
					t.Fatalf("after the stop, %s made the child print %q, want no cleanup", tc.name, got)
				}
			case <-time.After(signalsReportUnwind + settle):
			}
		})
	}
}
