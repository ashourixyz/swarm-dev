package herdr

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// codexTestStart starts the stub codex with args, its log in a new 0700 directory, its copy in a
// buffer and grace as its grace, and gives the run, the log's path and the buffer.
func codexTestStart(t *testing.T, grace time.Duration, args ...string) (iface.CodexRun, string, *codexTestBuffer) {
	t.Helper()
	out := &codexTestBuffer{}
	run, log := codexTestStartTo(t, out, grace, args...)
	return run, log, out
}

// codexTestStartTo starts the stub codex with args, its copy to out, and gives the run and the log's path.
func codexTestStartTo(t *testing.T, out io.Writer, grace time.Duration, args ...string) (iface.CodexRun, string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	run, err := Runner{}.StartCodex(iface.CodexStart{Args: args, Log: log, Out: out, Grace: grace})
	if err != nil {
		t.Fatalf("StartCodex() error = %v", err)
	}
	return run, log
}

// codexTestBuffer is a buffer the copy may still write after Wait, in the cases Wait gives it up.
type codexTestBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *codexTestBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *codexTestBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// codexTestWaited runs run's Wait and fails the test unless it returns within killBound.
func codexTestWaited(t *testing.T, run iface.CodexRun) int {
	t.Helper()
	got := make(chan int, 1)
	go func() { got <- run.Wait() }()
	select {
	case code := <-got:
		return code
	case <-time.After(killBound):
		t.Fatalf("Wait() did not return %s after codex exited: the copy hung past its grace", killBound)
		return 0
	}
}

// codexTestExited polls run's Exited for up to startBound and reports whether it went true.
func codexTestExited(run iface.CodexRun) bool {
	for end := time.Now().Add(startBound); time.Now().Before(end); time.Sleep(pollEvery) {
		if run.Exited() {
			return true
		}
	}
	return false
}

// The stub writes its args, a line on stderr between two on stdout, and what it read on stdin: the log
// and the copy must both hold all of it in order, stdin must be at its end at once (/dev/null), and
// Wait must give the stub's exit code.
func TestStartCodexLogsAndCopiesMergedOutput(t *testing.T) {
	stub(t, "codex", `echo "args: $*"; echo "to stderr" >&2; if read -r line; then echo "stdin: $line"; else echo "stdin: eof"; fi; exit 3`)
	run, log, out := codexTestStart(t, holdBound, "exec", "review", "--base", "origin/main")
	if code := codexTestWaited(t, run); code != 3 {
		t.Errorf("Wait() = %d, want 3", code)
	}
	want := "args: exec review --base origin/main\nto stderr\nstdin: eof\n"
	logged, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(logged) != want {
		t.Errorf("log = %q, want %q", logged, want)
	}
	if out.String() != want {
		t.Errorf("copy = %q, want %q", out.String(), want)
	}
	if info, err := os.Stat(log); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("log mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
}

// A codex that a signal ends gives 128+N, as bash's wait does.
func TestStartCodexSignalExitCode(t *testing.T) {
	stub(t, "codex", `kill -TERM $$`)
	run, _, _ := codexTestStart(t, holdBound)
	if code := codexTestWaited(t, run); code != 128+int(syscall.SIGTERM) {
		t.Errorf("Wait() = %d, want %d", code, 128+int(syscall.SIGTERM))
	}
}

// Exited is false while the stub waits for its go file, and goes true once it has exited, with no
// call to Wait: codex is reaped at once, not left a zombie until a caller waits.
func TestStartCodexExitedBeforeWait(t *testing.T) {
	gofile := filepath.Join(t.TempDir(), "go")
	stub(t, "codex", `while [ ! -f "$1" ]; do sleep 0.05; done; echo done`)
	run, _, _ := codexTestStart(t, holdBound, gofile)
	time.Sleep(10 * pollEvery)
	if run.Exited() {
		t.Fatal("Exited() = true while codex runs")
	}
	if err := syscall.Kill(run.Pid(), 0); err != nil {
		t.Errorf("Pid() %d is not a live process: %v", run.Pid(), err)
	}
	if err := os.WriteFile(gofile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !codexTestExited(run) {
		t.Fatalf("Exited() stayed false %s after codex exited, with no Wait: codex was not reaped", startBound)
	}
	if code := codexTestWaited(t, run); code != 0 {
		t.Errorf("Wait() = %d, want 0", code)
	}
}

// The stub exits at once but leaves a sleep holding its stdout: Exited goes true while the copy still
// waits, and Wait returns at the grace with what was written before, not when the sleep ends.
func TestStartCodexHeldPipeEndsAtGrace(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	stub(t, "codex", `sleep `+sleepSecs+` & echo $! > "$1"; echo started`)
	run, log, out := codexTestStart(t, holdBound, pidfile)
	t.Cleanup(func() { codexTestKill(pidfile) })
	if !codexTestExited(run) {
		t.Fatalf("Exited() stayed false %s after codex exited", startBound)
	}
	start := time.Now()
	if code := codexTestWaited(t, run); code != 0 {
		t.Errorf("Wait() = %d, want 0", code)
	}
	if took := time.Since(start); took < holdBound/2 {
		t.Errorf("Wait() returned %s after Exited, before the %s grace: the held pipe did not hold the copy", took, holdBound)
	}
	logged, _ := os.ReadFile(log)
	if string(logged) != "started\n" || out.String() != "started\n" {
		t.Errorf("log, copy = %q, %q; want both %q", logged, out.String(), "started\n")
	}
}

// codexTestBlocked is an Out whose Write blocks until the test ends, as a stdout whose reader has
// stopped reading does.
type codexTestBlocked struct{ release chan struct{} }

func (b codexTestBlocked) Write(p []byte) (int, error) {
	<-b.release
	return len(p), nil
}

// The stub exits at once, but the copy is stuck writing to Out: Wait still returns at the grace, and
// the log holds what the copy read.
func TestStartCodexBlockedOutEndsAtGrace(t *testing.T) {
	stub(t, "codex", `echo started`)
	out := codexTestBlocked{release: make(chan struct{})}
	t.Cleanup(func() { close(out.release) })
	run, log := codexTestStartTo(t, out, holdBound)
	if code := codexTestWaited(t, run); code != 0 {
		t.Errorf("Wait() = %d, want 0", code)
	}
	if logged, _ := os.ReadFile(log); string(logged) != "started\n" {
		t.Errorf("log = %q, want %q", logged, "started\n")
	}
}

// codexTestKill KILLs the pid the stub wrote to pidfile, if it wrote one.
func codexTestKill(pidfile string) {
	b, err := os.ReadFile(pidfile)
	if err != nil {
		return
	}
	if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// A codex that is not on PATH, and a log that cannot be made, fail the start.
func TestStartCodexStartErrors(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := (Runner{}).StartCodex(iface.CodexStart{Log: filepath.Join(t.TempDir(), "log"), Out: &codexTestBuffer{}}); err == nil {
		t.Error("StartCodex() with no codex on PATH: error = nil")
	}
	stub(t, "codex", `exit 0`)
	if _, err := (Runner{}).StartCodex(iface.CodexStart{Log: filepath.Join(t.TempDir(), "no", "log"), Out: &codexTestBuffer{}}); err == nil {
		t.Error("StartCodex() with a log in no directory: error = nil")
	}
}
