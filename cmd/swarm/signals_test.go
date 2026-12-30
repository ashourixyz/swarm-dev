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
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadwait"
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
//	lead*    leadSignals and leadQuiet (signalsLeadFixture)
//	upgrade  upgradeSignals (signalsUpgradeFixture)
//	upgrade-start <home> <log> <epic>
//	         startUpgradeWorker, under workerStartSignals (upgradeStartFixture)
//	frame-*  frameStop (frameStopFixture)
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
	case "lead", "lead-quiet":
		return signalsLeadFixture(in, say, c.args[0])
	case "upgrade":
		return signalsUpgradeFixture(in, say)
	case "frame-tree", "frame-released", "frame-own", "frame-hold", "frame-ignore", "frame-ignoring", "frame-merge", "frame-conduct", "frame-conduct-tree", "frame-stop-tree", "frame-stop-wait", "frame-stop-armed", "frame-stop-ignoring", "frame-merge-call", "frame-late", "frame-urg":
		return frameStopFixture(in, say, c.args[0])
	}
	if len(c.args) == 4 && c.args[0] == "upgrade-start" {
		return upgradeStartFixture(in, say, c.args[1], c.args[2], c.args[3])
	}
	return exitUsage
}

// signalsUpgradeFixture is the child for upgradeSignals: it prints "armed" once upgradeSignals has run,
// and "caught <n>" for each signal the channel sends, n its number. A line on stdin makes it call the
// stop and print "stopped"; a second makes it print "alive" and exit 0.
func signalsUpgradeFixture(in *bufio.Scanner, say func(string)) int {
	sigs, stop := upgradeSignals()
	go func() {
		for s := range sigs {
			say(fmt.Sprintf("caught %d", s))
		}
	}()
	say("armed")
	if !in.Scan() {
		return 1
	}
	stop()
	say("stopped")
	if !in.Scan() {
		return 1
	}
	say("alive")
	return 0
}

// signalsLeadFixture is the child for leadSignals: it prints "caught <n>" for each signal the channel
// sends, n as internal/leadwait numbers it. In lead mode it prints "armed" once leadSignals has run; in
// lead-quiet mode it runs leadQuiet after it, then prints "quiet". A line on stdin then makes it print
// "alive" and exit 0.
func signalsLeadFixture(in *bufio.Scanner, say func(string), mode string) int {
	sigs := leadSignals()
	go func() {
		for s := range sigs {
			say(fmt.Sprintf("caught %d", s))
		}
	}()
	if mode == "lead-quiet" {
		leadQuiet()
		say("quiet")
	} else {
		say("armed")
	}
	if !in.Scan() {
		return 1
	}
	say("alive")
	return 0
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
	return startChildVia(t, nil, args...)
}

// startChildVia is startChild with the fixture run through via, a program that execs the rest of its
// arguments, so the child is this test binary still.
func startChildVia(t *testing.T, via []string, args ...string) *child {
	t.Helper()
	c := &child{t: t, lines: make(chan string, 16), exited: make(chan struct{})}
	argv := append(append(slices.Clone(via), os.Args[0], signalsFixture), args...)
	c.cmd = exec.Command(argv[0], argv[1:]...)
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

// signalsLeadVia is a perl that puts the four signals wait --lead catches back at their default, then
// ignores those its first argument names (a comma-separated list), and execs the rest. A child would
// otherwise inherit the INT and HUP this test process may ignore after an earlier test's ignoreStops.
var signalsLeadVia = []string{"perl", "-e",
	`$SIG{$_} = "DEFAULT" for qw(USR1 TERM INT HUP); $SIG{$_} = "IGNORE" for split /,/, shift; exec @ARGV or die "exec: $!"`}

// signalsLeadCases are the four signals wait --lead catches, each as internal/leadwait names it. They
// are written out here, not taken from signals.go, so a change there goes red.
var signalsLeadCases = []struct {
	sig  syscall.Signal
	lead leadwait.Signal
}{{syscall.SIGUSR1, leadwait.SigUSR1}, {syscall.SIGTERM, leadwait.SigTERM}, {syscall.SIGINT, leadwait.SigINT},
	{syscall.SIGHUP, leadwait.SigHUP}}

// startLeadChild runs the lead fixture in mode with the four signals at their default but those
// ignored names, which it starts with ignored.
func startLeadChild(t *testing.T, mode, ignored string) *child {
	t.Helper()
	return startChildVia(t, append(slices.Clone(signalsLeadVia), ignored), mode)
}

// If leadSignals misses one of USR1, TERM, INT and HUP, the signal ends the child at its default; if it
// sends one as another, the child prints the wrong line. Each goes red.
func TestLeadSignalsSendsEach(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "lead", "")
	c.expect("armed")
	for _, tc := range signalsLeadCases {
		if err := c.cmd.Process.Signal(tc.sig); err != nil {
			t.Fatal(err)
		}
		c.expect(fmt.Sprintf("caught %d", tc.lead))
	}
	c.next()
	c.expect("alive")
	if st := c.ends(); st.ExitCode() != 0 {
		t.Errorf("the child ended %s, want exit 0", c.state())
	}
}

// If leadSignals catches a signal the process started with ignored, a run under nohup would end on a
// HUP that bash's trap leaves ignored, and this goes red. A TERM after them shows the catch is armed.
func TestLeadSignalsLeavesAnIgnoredOneIgnored(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "lead", "HUP,INT")
	c.expect("armed")
	c.survive(syscall.SIGHUP, syscall.SIGINT)
	c.silent()
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	c.expect(fmt.Sprintf("caught %d", leadwait.SigTERM))
	c.next()
	c.expect("alive")
}

// If leadQuiet leaves one of the four caught, the channel still sends it and the child prints it; if
// it gives one back its default, the child ends on it. Each goes red.
func TestLeadQuietIgnoresAllFour(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "lead-quiet", "")
	c.expect("quiet")
	for _, tc := range signalsLeadCases {
		c.survive(tc.sig)
	}
	c.silent()
	c.next()
	c.expect("alive")
	if st := c.ends(); st.ExitCode() != 0 {
		t.Errorf("the child ended %s, want exit 0", c.state())
	}
}

// If upgradeSignals stops sending after the first of two TERMs, as stopContext does, a second stop
// could not cut the unwind short; if it misses an INT or a HUP, or sends one as another, the child
// ends on it or prints the wrong line; if its stop leaves the catch in place, a TERM after it does not
// end the child. Each goes red. Each signal waits for the line of the one before, as the system keeps
// one of a kind pending at a time.
func TestUpgradeSignalsSendsEveryStop(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "upgrade", "")
	c.expect("armed")
	for _, s := range []syscall.Signal{syscall.SIGTERM, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		if err := c.cmd.Process.Signal(s); err != nil {
			t.Fatal(err)
		}
		c.expect(fmt.Sprintf("caught %d", s))
	}
	c.next()
	c.expect("stopped")
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if ws, ok := c.ends().Sys().(syscall.WaitStatus); !ok || ws.Signal() != syscall.SIGTERM {
		t.Errorf("after the stop, a TERM left the child %s; want it ended by the TERM", c.state())
	}
}

// If upgradeSignals catches a HUP or INT the process started with ignored, a worker started under
// nohup would stop on a HUP that bash leaves ignored, and this goes red. A TERM after them shows the
// catch is armed.
func TestUpgradeSignalsLeavesAnIgnoredOneIgnored(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "upgrade", "HUP,INT")
	c.expect("armed")
	c.survive(syscall.SIGHUP, syscall.SIGINT)
	c.silent()
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	c.expect(fmt.Sprintf("caught %d", syscall.SIGTERM))
	c.next()
	c.expect("stopped")
	c.next()
	c.expect("alive")
}

// signalsEndGrace is the grace the group-end cases give signalsEndGroup.
const signalsEndGrace = 500 * time.Millisecond

// signalsEndFixture is the child the group-end case a TERM ends runs: it prints armed, then sleeps.
// Go's runtime takes TERM at its default whatever the child inherits, where a sh would keep a TERM this
// test process ignores (ignoreStops) ignored, and live through it.
const signalsEndFixture = "signals-end-fixture"

func init() {
	register(signalsEndFixture, entry{fixture: true, run: func(c *call) int {
		_, _ = fmt.Fprintln(c.stdout, "armed")
		time.Sleep(childWait)
		return 1
	}})
}

// If signalsEndGroup sends the group no TERM, sends no KILL once grace has passed on a child that
// ignores the TERM, or waits out grace on a child the TERM ended, this goes red.
func TestSignalsEndGroupEndsTheGroup(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		argv []string
		by   syscall.Signal // the signal that is to end the child
	}{
		{"a TERM ends it at once", []string{os.Args[0], signalsEndFixture}, syscall.SIGTERM},
		{"deaf to a TERM, a KILL after grace", []string{"sh", "-c", "trap '' TERM; echo armed; exec sleep 60"}, syscall.SIGKILL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(tc.argv[0], tc.argv[1:]...)
			cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") }), runMainEnv+"=1")
			cmd.SysProcAttr = signalsGroupAttr()
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			// armed comes once the trap, or Go's runtime, is in, so the TERM below finds it.
			line, err := bufio.NewReader(out).ReadString('\n')
			waited := make(chan struct{})
			go func() { _ = cmd.Wait(); close(waited) }()
			t.Cleanup(func() { _ = signalsKillGroup(cmd.Process.Pid); <-waited })
			if line != "armed\n" {
				t.Fatalf("the child printed %q, %v; want armed", line, err)
			}
			start := time.Now()
			signalsEndGroup(cmd.Process.Pid, signalsEndGrace, 10*time.Millisecond)
			took := time.Since(start)
			select {
			case <-waited:
			case <-time.After(5 * time.Second):
				t.Fatalf("the child still runs 5 s after signalsEndGroup returned, %v after it began", took)
			}
			if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != tc.by {
				t.Errorf("the child ended %s; want it ended by %v", cmd.ProcessState, tc.by)
			}
			if deaf := tc.by == syscall.SIGKILL; deaf != (took >= signalsEndGrace) {
				t.Errorf("signalsEndGroup took %v; want %v at least only for a child deaf to its TERM", took, signalsEndGrace)
			}
		})
	}
}

// frameStopOwnCode is the code the own-stop fixture's run gives: no signal's, so the test tells it from
// one frameStop made.
const frameStopOwnCode = 7

// frameStopFixture is the child for frameStop: run and line are the mode's, and it exits with the code
// frameStop gives.
//
//	frame-tree     run starts a sh with a sleep under it, prints "tree <sh's pid> <sleep's pid>" and
//	               waits. line prints "line", then waits for a line on stdin.
//	frame-released run arms stopContext and releases it, then does as frame-tree's. line is the same.
//	frame-own      run arms upgradeSignals, starts a sleep and prints "armed", then "caught <n>" for each
//	               of two signals. A line on stdin makes it kill the sleep, print how it ended and give
//	               frameStopOwnCode. line prints "line".
//	frame-hold     run prints "inside" in holdStops, waits for a line on stdin and prints "written".
//	frame-ignore   run prints "armed", and once line has been called does the same in ignoreStops. line
//	               prints "line" and returns once run is in there.
//	frame-ignoring run prints "inside" in ignoreStops, as frame-hold's does in holdStops.
//	frame-late     run prints "ready", and arms upgradeSignals only once line has been called, then
//	               prints "caught <n>" and gives frameStopOwnCode. line returns once it is armed.
//	frame-merge, frame-conduct
//	               run arms merge's or conduct's catch, whose exit is os.Exit, and prints "armed". line
//	               takes settle, then prints "line".
//	frame-conduct-tree, frame-stop-tree
//	               run arms conduct's catch as conduct does, or stopContext, starts frame-tree's processes
//	               outside its context and waits for them. It then gives frameStopOwnCode, or 1 when the
//	               context is not cancelled yet. line prints "line".
//	frame-stop-wait
//	               run starts a cat, arms two stops, the first ended by a send that only a wait on it takes,
//	               and prints "armed". Once a signal has come and the first has ended, it prints what the cat
//	               echoes, or how that failed, ends the second and prints how the cat ended. It gives
//	               frameStopOwnCode, or 1 when nothing waits on the first.
//	frame-stop-armed
//	               run arms stopContext, then merge's catch, and prints for each whether frameStop waits on
//	               that context's end. It gives frameStopOwnCode.
//	frame-stop-ignoring
//	               run arms stopContext, starts a sleep in ignoreStops, as step-up's failure note runs its
//	               tell, and prints "inside". A line on stdin makes it kill the sleep, print how it ended
//	               and give frameStopOwnCode, or 1 when the context is not cancelled soon after.
//	frame-merge-call
//	               run arms merge's catch in its queue's hold, prints "armed", and once stopped starts a
//	               sleep, as the call that takes the PR out of the queue, and prints "calling". A line on
//	               stdin makes it kill the sleep, print how it ended and give frameStopOwnCode.
func frameStopFixture(in *bufio.Scanner, say func(string), mode string) int {
	line := func() { say("line") }
	var run func() int
	write := func() { say("inside"); in.Scan(); say("written") }
	idle := func() int { time.Sleep(childWait); return 1 }
	switch mode {
	case "frame-tree", "frame-released":
		line = func() { say("line"); in.Scan() }
		run = func() int {
			if mode == "frame-released" {
				_, release := stopContext(context.Background())
				release()
			}
			return frameStopFixtureTree(say, func(*exec.Cmd) int { return idle() })
		}
	case "frame-own":
		run = func() int { return frameStopOwnRun(in, say) }
	case "frame-urg":
		ignoreStops(func() {}) // leaves all three ignored, as the story says, so none is left to catch
		run = func() int { say("running"); in.Scan(); return frameStopUrgCode }
	case "frame-hold":
		run = func() int { holdStops(write); return idle() }
	case "frame-ignore":
		said, inside := make(chan struct{}), make(chan struct{})
		line = func() { say("line"); close(said); <-inside }
		run = func() int { say("armed"); <-said; ignoreStops(func() { close(inside); write() }); return idle() }
	case "frame-ignoring":
		run = func() int { ignoreStops(write); return idle() }
	case "frame-late":
		said, armed := make(chan struct{}), make(chan struct{})
		line = func() { say("line"); close(said); <-armed }
		run = func() int {
			say("ready")
			<-said
			sigs, stop := upgradeSignals()
			defer stop()
			close(armed)
			say(fmt.Sprintf("caught %d", <-sigs))
			return frameStopOwnCode
		}
	case "frame-merge":
		line = func() { time.Sleep(settle); say("line") }
		run = func() int {
			ctx, _, stop := signalsMergeCatch(context.Background(), func() {}, os.Exit)
			say("armed")
			<-ctx.Done()
			stop() // merge has returned, so its catch exits at once
			return 1
		}
	case "frame-conduct":
		line = func() { time.Sleep(settle); say("line") }
		run = func() int {
			defer conductCatch(&conductTab{}, os.Exit)()
			say("armed")
			return idle()
		}
	case "frame-conduct-tree":
		run = func() int {
			defer conductCatch(&conductTab{}, frameStopExit)()
			return frameStopFixtureTree(say, func(sh *exec.Cmd) int { _ = sh.Wait(); return idle() })
		}
	case "frame-stop-tree":
		run = func() int {
			ctx, release := stopContext(context.Background())
			defer release()
			return frameStopFixtureTree(say, func(sh *exec.Cmd) int {
				_ = sh.Wait()
				if ctx.Err() == nil {
					return 1
				}
				return frameStopOwnCode
			})
		}
	case "frame-stop-wait":
		run = func() int { return frameStopWaitRun(say) }
	case "frame-stop-armed":
		run = func() int {
			waits := func(ctx context.Context) bool { to := frameStopTo(); return to[len(to)-1].stopped == ctx.Done() }
			ctx, release := stopContext(context.Background())
			defer release()
			say(fmt.Sprintf("stopContext %t", waits(ctx)))
			ctx, _, stop := signalsMergeCatch(context.Background(), func() {}, os.Exit)
			defer stop()
			say(fmt.Sprintf("merge %t", waits(ctx)))
			return frameStopOwnCode
		}
	case "frame-stop-ignoring":
		run = func() int {
			ctx, release := stopContext(context.Background())
			defer release()
			code := 1
			ignoreStops(func() { code = frameStopSleep(in, say, "inside") })
			select {
			case <-ctx.Done():
				return code
			case <-time.After(childWait):
				return 1
			}
		}
	case "frame-merge-call":
		run = func() int {
			ctx, m, stop := signalsMergeCatch(context.Background(), func() {}, os.Exit)
			defer stop()
			m.Hold(true)
			say("armed")
			<-ctx.Done()
			return frameStopSleep(in, say, "calling")
		}
	}
	return frameStop(run, line)
}

// frameStopFixtureTree starts a sh with a sleep under it, says both pids and then waits in wait.
func frameStopFixtureTree(say func(string), wait func(sh *exec.Cmd) int) int {
	sh := exec.Command("sh", "-c", "sleep "+signalsReadSeconds+" & echo $!; wait")
	out, err := sh.StdoutPipe()
	if err != nil {
		return 1
	}
	if err := sh.Start(); err != nil {
		return 1
	}
	kid, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		return 1
	}
	say(fmt.Sprintf("tree %d %s", sh.Process.Pid, strings.TrimSpace(kid)))
	return wait(sh)
}

// frameStopWaitRun is frame-stop-wait's run. No step of it turns on how long another takes: the send ends only
// once frameStop waits on it, and a cat sent a TERM before the echo is asked for never gives it.
func frameStopWaitRun(say func(string)) int {
	cat := exec.Command("cat")
	in, inErr := cat.StdinPipe()
	out, outErr := cat.StdoutPipe()
	if inErr != nil || outErr != nil || cat.Start() != nil {
		return 1
	}
	caught, first, second := make(chan os.Signal, 1), make(chan struct{}), make(chan struct{})
	frameStopCatch(caught, stopSignals(), first)
	frameStopCatch(make(chan os.Signal, 1), stopSignals(), second)
	say("armed")
	<-caught
	select {
	case first <- struct{}{}:
	case <-time.After(childWait / 2):
		say("frameStop does not wait")
		return 1
	}
	_, _ = fmt.Fprintln(in, "alive")
	echo, err := bufio.NewReader(out).ReadString('\n')
	say(fmt.Sprintf("cat %q %v", echo, err))
	close(second)
	_ = cat.Wait()
	say("cat " + cat.ProcessState.String())
	return frameStopOwnCode
}

// frameStopOwnRun is a run with a stop of its own that counts two signals, as upgrade's does.
func frameStopOwnRun(in *bufio.Scanner, say func(string)) int {
	sigs, stop := upgradeSignals()
	defer stop()
	return frameStopSleep(in, say, "armed", sigs, sigs)
}

// frameStopSleep starts a sleep and says started, then "caught <n>" for a signal off each of sigs. A line
// on stdin makes it kill the sleep, say how it ended and give frameStopOwnCode.
func frameStopSleep(in *bufio.Scanner, say func(string), started string, sigs ...<-chan os.Signal) int {
	kid := exec.Command("sleep", signalsReadSeconds)
	if err := kid.Start(); err != nil {
		return 1
	}
	say(started)
	for _, c := range sigs {
		say(fmt.Sprintf("caught %d", <-c))
	}
	if !in.Scan() {
		return 1
	}
	_ = kid.Process.Kill()
	_ = kid.Wait()
	say("child " + kid.ProcessState.String())
	return frameStopOwnCode
}

// send sends the child sig.
func (c *child) send(sig syscall.Signal) {
	c.t.Helper()
	if err := c.cmd.Process.Signal(sig); err != nil {
		c.t.Fatalf("sending %s: %v (%s)", sig, err, c.state())
	}
}

// frameStopPids are the pids of the child's "tree" line, which the test's cleanup kills.
func frameStopPids(c *child) []int {
	c.t.Helper()
	select {
	case got := <-c.lines:
		var pids []int
		for _, f := range strings.Fields(strings.TrimPrefix(got, "tree ")) {
			pid, err := strconv.Atoi(f)
			if err != nil || pid < 2 {
				c.t.Fatalf("the child printed %q, want its tree's pids", got)
			}
			pids = append(pids, pid)
			c.t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		}
		if len(pids) != 2 {
			c.t.Fatalf("the child printed %q, want two pids", got)
		}
		return pids
	case <-time.After(childWait):
		c.t.Fatalf("the child printed no tree in %s", childWait)
		return nil
	}
}

// frameStopGone fails the test unless pid ends within childWait, long before its sleep does.
func frameStopGone(t *testing.T, what string, pid int) {
	t.Helper()
	for end := time.Now().Add(childWait); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
	}
	t.Errorf("the %s, pid %d, is still running after the stop", what, pid)
}

// If a TERM, HUP or INT leaves the entry's child or the child's own child running, calls line twice or
// ends the process on anything but that signal (which a shell reads as 143, 129 or 130), this goes red.
// So it does if a second signal during the stop ends the process before line has returned.
func TestFrameStopEndsTheTree(t *testing.T) {
	t.Parallel()
	for _, tc := range signalsReportCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			frameStopEnds(t, "frame-tree", tc.sig, tc.code)
		})
	}
}

// If an entry that goes on once its own stop is released, as _ready-tell does after its reconcile, runs on
// through a TERM though the log says it was interrupted, this goes red.
func TestFrameStopEndsARunWhoseStopIsReleased(t *testing.T) {
	t.Parallel()
	frameStopEnds(t, "frame-released", syscall.SIGTERM, 143)
}

// frameStopEnds sends a mode child with a tree sig, and fails the test unless it says line once, ends by
// sig, whose exit is code, and leaves nothing of its tree running.
func frameStopEnds(t *testing.T, mode string, sig syscall.Signal, code int) {
	t.Helper()
	c := startLeadChild(t, mode, "")
	pids := frameStopPids(c)
	c.send(sig)
	c.expect("line")
	c.survive(allStops...)
	c.next()
	c.done(childWait)
	ws, ok := c.ends().Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() || signalsExitBase+int(ws.Signal()) != code {
		t.Errorf("the child ended %s, want it ended by %s, exit %d", c.state(), sig, code)
	}
	frameStopGone(t, "child", pids[0])
	frameStopGone(t, "child's child", pids[1])
}

// If the processes an entry with its own stop started outlive it, conduct's, which exits at once, or one
// that runs them outside its context, this goes red. So it does if they end before the entry has the signal,
// as it would then go on as if its call had failed.
func TestFrameStopEndsAnOwnStopsTree(t *testing.T) {
	t.Parallel()
	for mode, code := range map[string]int{"frame-conduct-tree": 143, "frame-stop-tree": frameStopOwnCode} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			c := startLeadChild(t, mode, "")
			pids := frameStopPids(c)
			c.send(syscall.SIGTERM)
			c.expect("line")
			c.done(childWait)
			if st := c.ends(); st.ExitCode() != code {
				t.Errorf("the child ended %s, want exit %d", c.state(), code)
			}
			frameStopGone(t, "child", pids[0])
			frameStopGone(t, "child's child", pids[1])
		})
	}
}

// If frameStop TERMs a run's processes before each of its stops has stopped the run, a killed call reads as a
// failed one, as the run does not know yet that it was stopped, and this goes red. So it does if the processes
// get no TERM.
func TestFrameStopWaitsForEachStop(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "frame-stop-wait", "")
	c.expect("armed")
	c.send(syscall.SIGTERM)
	c.expect("line")
	c.expect(`cat "alive\n" <nil>`)
	c.expect("cat signal: terminated")
	c.done(childWait)
	if st := c.ends(); st.ExitCode() != frameStopOwnCode {
		t.Errorf("the child ended %s, want exit %d", c.state(), frameStopOwnCode)
	}
}

// If stopContext or merge's catch arms its stop without the end of its context, frameStop TERMs a run's call
// before the run is stopped, which only a slow scheduler shows, and this goes red.
func TestFrameStopWaitsOnEachStopsContext(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "frame-stop-armed", "")
	c.expect("stopContext true")
	c.expect("merge true")
	c.done(childWait)
	if st := c.ends(); st.ExitCode() != frameStopOwnCode {
		t.Errorf("the child ended %s, want exit %d", c.state(), frameStopOwnCode)
	}
}

// If a second TERM ends the call a stop has made since the first, such as merge's that takes the PR out of
// the queue, this goes red.
func TestFrameStopLeavesACallTheStopMade(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "frame-merge-call", "")
	c.expect("armed")
	c.send(syscall.SIGTERM)
	c.expect("line")
	c.expect("calling")
	c.send(syscall.SIGTERM)
	time.Sleep(settle) // a TERM sent on in error has this long to land
	c.next()
	c.expect("child signal: killed")
	c.done(childWait)
}

// If frameStop ignores or takes the second of two TERMs, stops the child of an entry that stops its own,
// calls line twice or gives another code than the entry's, this goes red.
func TestFrameStopLeavesAnOwnStop(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "frame-own", "")
	c.expect("armed")
	frameStopOwnEnds(c)
}

// frameStopOwnEnds sends an armed frame-own child two TERMs and fails the test unless it gets both, line
// is said once, and it stops its child and ends with its own code.
func frameStopOwnEnds(c *child) {
	c.t.Helper()
	c.send(syscall.SIGTERM)
	var first []string // frameStop's line and the entry's own, in either order
	for range 2 {
		select {
		case got := <-c.lines:
			first = append(first, got)
		case <-time.After(childWait):
		}
	}
	slices.Sort(first)
	if want := []string{"caught 15", "line"}; !slices.Equal(first, want) {
		c.t.Fatalf("on the first TERM the child printed %q, want %q in either order: %s", first, want, c.state())
	}
	c.send(syscall.SIGTERM)
	c.expect("caught 15")
	c.next()
	c.expect("child signal: killed")
	c.done(childWait)
	if st := c.ends(); st.ExitCode() != frameStopOwnCode {
		c.t.Errorf("the child ended %s, want exit %d", c.state(), frameStopOwnCode)
	}
}

// If a signal that comes just before an entry arms its own stop never reaches that stop, the entry runs on
// though the log says it was interrupted, and this goes red.
func TestFrameStopHandsOnASignalFromBeforeTheCatch(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "frame-late", "")
	c.expect("ready")
	c.send(syscall.SIGTERM)
	c.expect("line")
	c.expect("caught 15")
	c.done(childWait)
	if st := c.ends(); st.ExitCode() != frameStopOwnCode {
		t.Errorf("the child ended %s, want exit %d", c.state(), frameStopOwnCode)
	}
}

// frameStopUrgCode is the exit code frame-urg's run ends with, which no signal gives.
const frameStopUrgCode = 7

// If frameStop catches every signal when TERM, HUP and INT are all ignored in the process, as Notify does with none
// listed, Go's own SIGURG ends the run as a stop (exit 144), and this goes red.
func TestFrameStopWithNoSignalLeft(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "frame-urg", "")
	c.expect("running")
	c.survive(syscall.SIGURG)
	c.next()
	if st := c.ends(); st.ExitCode() != frameStopUrgCode {
		t.Errorf("the child ended %s, want exit %d", c.state(), frameStopUrgCode)
	}
}

// If frameStop catches a HUP the process started with ignored, a command under nohup would stop on it,
// or an entry with a stop of its own would be logged as interrupted, and this goes red.
func TestFrameStopLeavesAnIgnoredHup(t *testing.T) {
	t.Parallel()
	t.Run("ended by frameStop", func(t *testing.T) {
		t.Parallel()
		c := startLeadChild(t, "frame-tree", "HUP")
		frameStopPids(c)
		c.survive(syscall.SIGHUP)
		c.silent()
		c.send(syscall.SIGTERM) // the catch is armed
		c.expect("line")
	})
	t.Run("own stop", func(t *testing.T) {
		t.Parallel()
		c := startLeadChild(t, "frame-own", "HUP")
		c.expect("armed")
		c.survive(syscall.SIGHUP)
		c.silent()
		frameStopOwnEnds(c)
	})
}

// If frameStop ends the run while a hold's write is in flight, an item's state is left half written or
// its lock held, and this goes red. So it does if an ignoreStops leaves the run going, or drops a signal that
// comes inside it, as reset's does while it waits for a story's lock: the log would then say ok.
func TestFrameStopWaitsForAHold(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		mode string
		step []string // what the child prints up to its write, the signal sent after the first
	}{{"frame-hold", []string{"inside", "line"}}, {"frame-ignore", []string{"armed", "line", "inside"}},
		{"frame-ignoring", []string{"inside", "line"}}} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Parallel()
			c := startLeadChild(t, tc.mode, "")
			c.expect(tc.step[0])
			c.send(syscall.SIGTERM)
			for _, want := range tc.step[1:] {
				c.expect(want)
			}
			c.send(syscall.SIGTERM)
			select { // past frameStopRaise, which ends a run that ignores the signal
			case <-c.exited:
				t.Fatalf("the child ended before its write was done: %s", c.state())
			case <-time.After(frameStopRaise + 2*settle):
			}
			c.next()
			c.expect("written")
			c.done(childWait)
			ws, _ := c.ends().Sys().(syscall.WaitStatus)
			if ws.Signal() != syscall.SIGTERM && ws.ExitStatus() != 143 {
				t.Errorf("the child ended %s, want 143", c.state())
			}
		})
	}
}

// If a first TERM is dropped while an entry with its own stop runs an ignoreStops of its own accord, as
// step-up's failure note and merge's stop at the wait's limit do, the log never says it was interrupted,
// and this goes red. So it does if that TERM ends the call made in there, or never reaches the entry's stop.
func TestFrameStopSaysItsLineInAnOwnStopsHold(t *testing.T) {
	t.Parallel()
	c := startLeadChild(t, "frame-stop-ignoring", "")
	c.expect("inside")
	c.send(syscall.SIGTERM)
	c.expect("line")
	time.Sleep(settle) // a TERM sent on in error has this long to land
	c.next()
	c.expect("child signal: killed")
	c.done(childWait)
	if st := c.ends(); st.ExitCode() != frameStopOwnCode {
		t.Errorf("the child ended %s, want exit %d", c.state(), frameStopOwnCode)
	}
}

// If merge's or conduct's catch exits before frameStop's line is said, the log never says the run was
// interrupted, and this goes red.
func TestFrameStopSaysItsLineBeforeAnOwnExit(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"frame-merge", "frame-conduct"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			c := startLeadChild(t, mode, "")
			c.expect("armed")
			c.send(syscall.SIGTERM)
			c.expect("line")
			c.done(childWait)
			if st := c.ends(); st.ExitCode() != 143 {
				t.Errorf("the child ended %s, want exit 143", c.state())
			}
		})
	}
}
