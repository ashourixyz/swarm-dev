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
