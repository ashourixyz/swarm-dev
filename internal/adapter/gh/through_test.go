package gh

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// throughStubScript is the stub gh Through runs. It logs, to STUB_LOG, its INT and QUIT dispositions
// as it started (perl's %SIG reads IGNORE for one ignored at start), then does what STUB_MODE says:
// echo prints its args and stdin and exits 3; kill kills itself with KILL; leave starts a sleep that
// holds stdout, logs its pid and exits 0. Otherwise it catches TERM, HUP and INT, logging each, and
// logs ready: trap then exits 5 on a signal, die dies on it, and run keeps going; each exits 4 once
// its time is up (run's a few seconds, so a signal sent at ready lands first).
const throughStubScript = `#!/usr/bin/env perl
use strict; use warnings;
my ($log, $mode) = ($ENV{STUB_LOG}, $ENV{STUB_MODE});
sub note { open(my $f, '>>', $log) or die "$log: $!"; print $f "@_\n"; close $f }
note('ignored', $SIG{INT} // 'DEFAULT', $SIG{QUIT} // 'DEFAULT');
if ($mode eq 'echo') { print "args: @ARGV\n"; print while <STDIN>; print STDERR "to stderr\n"; exit 3 }
if ($mode eq 'kill') { kill 'KILL', $$ }
if ($mode eq 'leave') {
  my $pid = fork() // die "fork: $!";
  exec('sleep', '30') or die "sleep: $!" if $pid == 0;
  note('child', $pid); exit 0;
}
for my $s (qw(TERM HUP INT)) {
  $SIG{$s} = sub {
    note('got', $s);
    exit 5 if $mode eq 'trap';
    if ($mode eq 'die') { $SIG{$s} = 'DEFAULT'; kill $s, $$ }
  };
}
note('ready');
my $end = time + ($mode eq 'run' ? 3 : 20);
sleep 1 while time < $end;
exit 4;
`

// The flags a child test process takes: the stub's path, set only in the child, which runs Through
// on it, and the file the child writes Through's result to.
var (
	throughChildStub = flag.String("through-stub", "", "the stub gh TestThroughChild runs Through on")
	throughChildOut  = flag.String("through-out", "", "the file TestThroughChild writes Through's result to")
)

// The stub's variables.
const (
	throughEnvLog  = "STUB_LOG"
	throughEnvMode = "STUB_MODE"
	throughEnvNone = "THROUGH_IGNORE_ALL" // set: the child ignores TERM, INT and HUP itself, so Go reads all three as ignored
)

// The stub's log lines.
const (
	throughIgnored = "ignored IGNORE IGNORE" // INT and QUIT ignored, as bash's & starts gh
	throughReady   = "ready"
)

const (
	throughChildBound = 60 * time.Second // a child test process's whole run, past the stub's 20 s
	throughReturn     = 10 * time.Second // how soon Through must return once gh exits, well under the leftover sleep's 30 s
	throughGone       = 2 * time.Second  // how soon the stub must log its TERM once its caller has ended without it
)

// throughStub writes the stub gh into a new folder and gives its path and its log's.
func throughStub(t *testing.T) (stub, log string) {
	t.Helper()
	dir := t.TempDir()
	stub, log = filepath.Join(dir, "gh"), filepath.Join(dir, "log")
	if err := os.WriteFile(stub, []byte(throughStubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return stub, log
}

// throughLog gives the stub's log lines, none when it has written nothing.
func throughLog(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// throughFile makes a file in a new folder holding text, opened for reading and writing.
func throughFile(t *testing.T, text string) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "file")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	return f
}

// throughRead gives what f holds from its start.
func throughRead(t *testing.T, f *os.File) string {
	t.Helper()
	b, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// If Through hands gh copies in place of the caller's files, drops an arg or loses gh's exit code,
// this goes red; so does a gh started without INT and QUIT ignored.
func TestThroughPassesFilesArgsAndCode(t *testing.T) {
	stub, log := throughStub(t)
	t.Setenv(throughEnvLog, log)
	t.Setenv(throughEnvMode, "echo")
	in, out, errs := throughFile(t, "the caller's stdin\n"), throughFile(t, ""), throughFile(t, "")
	got, err := Shim{}.Through(stub, []string{"pr", "view", "5"}, iface.GhFiles{Stdin: in, Stdout: out, Stderr: errs})
	if err != nil {
		t.Fatal(err)
	}
	if got != (iface.GhExit{Code: 3}) {
		t.Errorf("Through = %+v; want code 3 and no signal", got)
	}
	if o, e := throughRead(t, out), throughRead(t, errs); o != "args: pr view 5\nthe caller's stdin\n" || e != "to stderr\n" {
		t.Errorf("stdout, stderr = %q, %q; want the args and stdin, then the stub's line", o, e)
	}
	if l := throughLog(t, log); !slices.Equal(l, []string{throughIgnored}) {
		t.Errorf("stub log = %q; want INT and QUIT ignored", l)
	}
}

// If Through reads a gh that a signal killed as anything but 128+N, this goes red.
func TestThroughGhKilledGives137(t *testing.T) {
	stub, log := throughStub(t)
	t.Setenv(throughEnvLog, log)
	t.Setenv(throughEnvMode, "kill")
	got, err := Shim{}.Through(stub, nil, iface.GhFiles{})
	if err != nil {
		t.Fatal(err)
	}
	if got != (iface.GhExit{Code: 128 + int(syscall.SIGKILL)}) {
		t.Errorf("Through = %+v; want code 137 and no signal", got)
	}
}

// If Through waits for gh's output to end, not for gh, a sleep gh leaves holding stdout keeps it
// waiting 30 s, and this goes red.
func TestThroughReturnsOnceGhExits(t *testing.T) {
	stub, log := throughStub(t)
	t.Setenv(throughEnvLog, log)
	t.Setenv(throughEnvMode, "leave")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = r.Close(), w.Close() })
	t.Cleanup(func() { throughKillLeft(t, log) })
	type ran struct {
		got iface.GhExit
		err error
	}
	done := make(chan ran, 1)
	go func() {
		got, err := Shim{}.Through(stub, nil, iface.GhFiles{Stdout: w})
		done <- ran{got, err}
	}()
	select {
	case r := <-done:
		if r.err != nil || r.got != (iface.GhExit{}) {
			t.Errorf("Through = %+v, %v; want code 0 and no signal", r.got, r.err)
		}
	case <-time.After(throughReturn):
		t.Fatalf("Through had not returned %v after gh started, with gh's sleep holding stdout", throughReturn)
	}
}

// throughKillLeft kills the sleep the leave stub logged, so nothing outlives the test.
func throughKillLeft(t *testing.T, log string) {
	for _, l := range throughLog(t, log) {
		if pid, ok := strings.CutPrefix(l, "child "); ok {
			if n, err := strconv.Atoi(pid); err == nil {
				_ = syscall.Kill(n, syscall.SIGKILL) // gone already is fine
			}
		}
	}
}

// throughSignalCase is one signal sent to a child test process while its Through runs the stub.
type throughSignalCase struct {
	name   string
	mode   string         // the stub's STUB_MODE
	ignore string         // the signal the child starts with ignored, or none
	send   syscall.Signal // the signal the child gets once the stub is ready
	want   string         // the child's result, as throughChildResult writes it
	log    []string       // the stub's log after ready
}

// Each case goes red when Through forwards a signal other than its own (INT as INT), catches one
// ignored at its start, or loses gh's code or the signal it caught.
var throughSignalCases = []throughSignalCase{
	{name: "TERM forwarded, the stub's own code back", mode: "trap", send: syscall.SIGTERM, want: "5|TERM", log: []string{"got TERM"}},
	{name: "a stub that dies on TERM gives 143", mode: "die", send: syscall.SIGTERM, want: "143|TERM", log: []string{"got TERM"}},
	{name: "HUP forwarded as HUP gives 129", mode: "die", send: syscall.SIGHUP, want: "129|HUP", log: []string{"got HUP"}},
	{name: "INT reaches the stub as TERM and gives 130", mode: "die", send: syscall.SIGINT, want: "130|INT", log: []string{"got TERM"}},
	{name: "HUP ignored at start is not caught", mode: "run", ignore: "HUP", send: syscall.SIGHUP, want: "4|"},
	{name: "INT ignored at start is not caught", mode: "run", ignore: "INT", send: syscall.SIGINT, want: "4|"},
}

// If Through catches every signal when TERM, HUP and INT are all ignored, as Notify does with none listed,
// it swallows a QUIT (as it would Go's own SIGURG, which it drops with no trace) that must end the process
// with Go's dump, and this goes red.
func TestThroughWithNoSignalLeft(t *testing.T) {
	t.Setenv(throughEnvNone, "1")
	child, log, _ := throughStartChild(t, "trap", "") // ends on its first TERM: Linux can send it more than one
	if err := child.Process.Signal(syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	if child.ProcessState.ExitCode() != 2 {
		t.Errorf("the child ended %s, want it ended by QUIT's dump, exit status 2", child.ProcessState)
	}
	throughWaitTerm(t, log)
}

func TestThroughSignals(t *testing.T) {
	for _, c := range throughSignalCases {
		t.Run(c.name, func(t *testing.T) {
			child, log, out := throughStartChild(t, c.mode, c.ignore)
			if err := child.Process.Signal(c.send); err != nil {
				t.Fatal(err)
			}
			if err := child.Wait(); err != nil {
				t.Fatalf("child test process: %v", err)
			}
			b, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != c.want {
				t.Errorf("Through gave %q; want %q (code|signal)", b, c.want)
			}
			if l, want := throughLog(t, log), append([]string{throughIgnored, throughReady}, c.log...); !slices.Equal(l, want) {
				t.Errorf("stub log = %q; want %q", l, want)
			}
		})
	}
}

// If the watcher is gone, a shim killed outright, as a Python caller's timeout kills it, leaves gh
// running, and this goes red.
func TestThroughKilledCallerEndsGh(t *testing.T) {
	child, log, _ := throughStartChild(t, "trap", "")
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait() // killed, as meant
	throughWaitTerm(t, log)
}

// throughWaitTerm waits for the stub to log the TERM it is sent once its caller has ended without it.
// The stub must be a trap one: it exits on its first TERM and writes nothing after that line, however
// many more it is sent, so the test's folder can then go. A run stub goes on and logs each TERM, and a
// write while the folder is being removed fails the test's cleanup.
func throughWaitTerm(t *testing.T, log string) {
	t.Helper()
	want := []string{throughIgnored, throughReady, "got TERM"}
	for end := time.Now().Add(throughGone); time.Now().Before(end); time.Sleep(pollEvery) {
		if slices.Equal(throughLog(t, log), want) {
			return
		}
	}
	t.Errorf("stub log %v after its caller ended = %q; want %q, gh sent a TERM", throughGone, throughLog(t, log), want)
}

// throughNoFd is a macOS sandbox that refuses a write under /dev/fd, as codex's does.
const throughNoFd = `(version 1)(allow default)(deny file-write* (regex #"^/dev/fd/"))`

// If Through opened the watcher's pipe by a /dev/fd path, a sandbox that refuses one would end the sh
// before it runs gh, or put a line on its stderr; if Through wrote the watcher's ok to a fixed fd 3, it
// would land in the file the caller holds there. Either way this goes red.
func TestThroughNoFdSandbox(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), throughChildBound)
	t.Cleanup(cancel)
	if err := exec.CommandContext(ctx, "sandbox-exec", "-p", "(version 1)(allow default)", "/usr/bin/true").Run(); err != nil {
		t.Skipf("sandbox-exec cannot run here: %v", err)
	}
	if exec.CommandContext(ctx, "sandbox-exec", "-p", throughNoFd, "/bin/sh", "-c", "echo > /dev/fd/1").Run() == nil {
		t.Fatal("the sandbox lets a write under /dev/fd through, so this test shows nothing")
	}
	stub, log := throughStub(t)
	out, fd3, stderr := filepath.Join(t.TempDir(), "out"), throughFile(t, ""), throughFile(t, "")
	child := exec.CommandContext(ctx, "sandbox-exec", "-p", throughNoFd,
		os.Args[0], "-test.run=^TestThroughChild$", "-through-stub="+stub, "-through-out="+out)
	child.Env = append(os.Environ(), throughEnvLog+"="+log, throughEnvMode+"=echo")
	child.Stderr, child.ExtraFiles = stderr, []*os.File{fd3}
	if err := child.Run(); err != nil {
		t.Fatalf("child test process: %v", err)
	}
	result, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(result) != "3|" || throughRead(t, stderr) != "to stderr\n" || throughRead(t, fd3) != "" {
		t.Errorf("Through gave %q, stderr %q, the caller's fd 3 %q; want gh's 3, gh's line alone, nothing",
			result, throughRead(t, stderr), throughRead(t, fd3))
	}
}

// throughStartChild starts this test binary as a child that runs Through on a stub in mode, every
// signal Through catches at its default but ignore, which starts ignored, set by perl whatever this
// process was started with. It waits for the stub to log ready, and gives the child, the stub's log
// and the file the child writes its result to.
func throughStartChild(t *testing.T, mode, ignore string) (*exec.Cmd, string, string) {
	t.Helper()
	stub, log := throughStub(t)
	out := filepath.Join(t.TempDir(), "out")
	ctx, cancel := context.WithTimeout(context.Background(), throughChildBound)
	t.Cleanup(cancel)
	dispositions := "TERM=DEFAULT,INT=DEFAULT,HUP=DEFAULT"
	if ignore != "" {
		dispositions = strings.Replace(dispositions, ignore+"=DEFAULT", ignore+"=IGNORE", 1)
	}
	child := exec.CommandContext(ctx, "perl", "-e", `for (split /,/, shift) { my ($s, $d) = split /=/; $SIG{$s} = $d } exec @ARGV or die "exec: $!"`,
		dispositions, os.Args[0], "-test.run=^TestThroughChild$", "-through-stub="+stub, "-through-out="+out)
	child.Env = append(os.Environ(), throughEnvLog+"="+log, throughEnvMode+"="+mode)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill() }) // ended already is fine
	for end := time.Now().Add(startBound); !slices.Contains(throughLog(t, log), throughReady); time.Sleep(pollEvery) {
		if time.Now().After(end) {
			t.Fatalf("the stub had not logged ready after %v: %q", startBound, throughLog(t, log))
		}
	}
	return child, log, out
}

// TestThroughChild is the child test process throughStartChild and TestThroughNoFdSandbox start: it runs
// Through on the stub with this process's files and writes the result as code|signal.
func TestThroughChild(t *testing.T) {
	if *throughChildStub == "" {
		t.Skip("the child of TestThroughSignals, TestThroughKilledCallerEndsGh and TestThroughNoFdSandbox")
	}
	if os.Getenv(throughEnvNone) != "" {
		signal.Ignore(syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	}
	got, err := Shim{}.Through(*throughChildStub, nil, iface.GhFiles{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
	result := fmt.Sprintf("%d|%s", got.Code, got.Signal)
	if err != nil {
		result = "error: " + err.Error()
	}
	if err := os.WriteFile(*throughChildOut, []byte(result), 0o644); err != nil {
		t.Fatal(err)
	}
}
