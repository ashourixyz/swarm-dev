package herdr

import (
	"bufio"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// signalStart starts cmd and has the test kill and reap it at its end, whatever the test left.
func signalStart(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd.Process.Pid
}

// signalUntilDead polls Alive until it is false, and fails the test if startBound passes first.
func signalUntilDead(t *testing.T, pid int, what string) {
	t.Helper()
	for end := time.Now().Add(startBound); (Runner{}).Alive(pid); time.Sleep(pollEvery) {
		if time.Now().After(end) {
			t.Fatalf("Alive is still true for %s after %s", what, startBound)
		}
	}
}

// signalLives reports whether pid is still a process, by kill -0, which a zombie passes too.
func signalLives(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func TestAliveRunningExitedAndGone(t *testing.T) {
	running := signalStart(t, exec.Command("sleep", sleepSecs))
	if !(Runner{}).Alive(running) {
		t.Errorf("Alive(%d) is false for a running child", running)
	}

	exited := exec.Command("true")
	pid := signalStart(t, exited)
	signalUntilDead(t, pid, "a child that has exited and is not waited")
	if !signalLives(pid) {
		t.Fatalf("kill -0 fails on %d before its Wait, so the case is no zombie and proves nothing", pid)
	}
	if err := exited.Wait(); err != nil {
		t.Fatal(err)
	}
	if (Runner{}).Alive(pid) {
		t.Errorf("Alive(%d) is true for a pid gone once waited", pid)
	}
	for _, p := range []int{0, -1} {
		if (Runner{}).Alive(p) {
			t.Errorf("Alive(%d) is true, for a pid that is not positive", p)
		}
	}
}

// A parent that leads its own group, with a child in that group, and a sibling started beside it:
// the parent's KILL reaches the parent alone, where a group kill would reach its child too.
func TestSignalReachesOnlyThePidGiven(t *testing.T) {
	parent := exec.Command("sh", "-c", "sleep "+sleepSecs+" & echo $!; wait")
	parent.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	pid := signalStart(t, parent)
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
	sibling := signalStart(t, exec.Command("sleep", sleepSecs))

	if err := (Runner{}).Signal(pid, iface.ProcKill); err != nil {
		t.Fatalf("Signal(%d, KILL): %v", pid, err)
	}
	if err := parent.Wait(); err == nil || !strings.Contains(err.Error(), "killed") {
		t.Errorf("the parent ended with %v, want killed", err)
	}
	for what, p := range map[string]int{"the parent's child, in its group": child, "the sibling": sibling} {
		if !(Runner{}).Alive(p) {
			t.Errorf("%s (%d) is gone: the KILL reached more than the pid given", what, p)
		}
	}
	if err := (Runner{}).Signal(pid, iface.ProcTerm); err == nil {
		t.Errorf("Signal(%d, TERM) to a pid gone once waited gave no error", pid)
	}
}

// signalArgs' refusals, checked without a kill: one of 0 or -1 that got through would signal this
// process's group or every process this user has.
func TestSignalArgsRefuses(t *testing.T) {
	for _, c := range []struct {
		pid int
		sig iface.ProcSignal
	}{{0, iface.ProcTerm}, {-1, iface.ProcKill}, {-5, iface.ProcStop}, {5, iface.ProcSignal(0)}, {5, iface.ProcKill + 1}} {
		if s, err := signalArgs(c.pid, c.sig); err == nil {
			t.Errorf("signalArgs(%d, %d) gave %v, want an error", c.pid, c.sig, s)
		}
	}
	for sig, want := range map[iface.ProcSignal]syscall.Signal{
		iface.ProcTerm: syscall.SIGTERM, iface.ProcStop: syscall.SIGSTOP, iface.ProcKill: syscall.SIGKILL,
	} {
		if s, err := signalArgs(5, sig); err != nil || s != want {
			t.Errorf("signalArgs(5, %d) gave %v, %v, want %v", sig, s, err, want)
		}
	}
}
