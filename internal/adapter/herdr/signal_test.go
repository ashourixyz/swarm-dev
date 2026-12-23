package herdr

import (
	"bufio"
	"os/exec"
	"slices"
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

// signalLine reads one line from r and fails the test unless it is want.
func signalLine(t *testing.T, r *bufio.Reader, want string) {
	t.Helper()
	line, err := r.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != want {
		t.Fatalf("read %q, %v, want the line %q", line, err, want)
	}
}

// signalLeader starts a parent that leads its own group, with a child it started in that group, and
// a sibling outside it, started beside the parent, and gives the parent and both pids.
func signalLeader(t *testing.T) (parent *exec.Cmd, pid, child, sibling int) {
	t.Helper()
	parent = exec.Command("sh", "-c", "sleep "+sleepSecs+" & echo $!; wait")
	parent.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	pid = signalStart(t, parent)
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	child, err = strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
	return parent, pid, child, signalStart(t, exec.Command("sleep", sleepSecs))
}

// The parent's KILL reaches the parent alone, where a group kill would reach its child too.
func TestSignalReachesOnlyThePidGiven(t *testing.T) {
	parent, pid, child, sibling := signalLeader(t)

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
	}{{0, iface.ProcTerm}, {-1, iface.ProcKill}, {-5, iface.ProcStop}, {0, iface.ProcUsr1}, {5, iface.ProcSignal(0)}, {5, iface.ProcUsr1 + 1}} {
		if s, err := signalArgs(c.pid, c.sig); err == nil {
			t.Errorf("signalArgs(%d, %d) gave %v, want an error", c.pid, c.sig, s)
		}
	}
	for sig, want := range map[iface.ProcSignal]syscall.Signal{
		iface.ProcTerm: syscall.SIGTERM, iface.ProcStop: syscall.SIGSTOP, iface.ProcKill: syscall.SIGKILL,
		iface.ProcUsr1: syscall.SIGUSR1,
	} {
		if s, err := signalArgs(5, sig); err != nil || s != want {
			t.Errorf("signalArgs(5, %d) gave %v, %v, want %v", sig, s, err, want)
		}
	}
}

// A child that traps USR1 prints a line and exits 0 on it, where USR1's default would end it by the
// signal: Signal's USR1 reached it.
func TestSignalUsr1ReachesATrap(t *testing.T) {
	child := exec.Command("sh", "-c", `trap 'echo usr1; exit 0' USR1; echo ready; while :; do sleep 1; done`)
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	pid := signalStart(t, child)
	r := bufio.NewReader(out)
	signalLine(t, r, "ready")
	if err := (Runner{}).Signal(pid, iface.ProcUsr1); err != nil {
		t.Fatalf("Signal(%d, USR1): %v", pid, err)
	}
	signalLine(t, r, "usr1")
	if err := child.Wait(); err != nil {
		t.Errorf("the child ended with %v, want its trap's exit 0", err)
	}
}

// The parent's group TERM ends the parent and the child it started in its group, and leaves the
// sibling outside the group.
func TestSignalGroupReachesTheWholeGroup(t *testing.T) {
	parent, pid, child, sibling := signalLeader(t)

	if err := (Runner{}).SignalGroup(pid, iface.ProcTerm); err != nil {
		t.Fatalf("SignalGroup(%d, TERM): %v", pid, err)
	}
	if err := parent.Wait(); err == nil || !strings.Contains(err.Error(), "terminated") {
		t.Errorf("the parent ended with %v, want terminated", err)
	}
	signalUntilDead(t, child, "the parent's child, in its group")
	if !(Runner{}).Alive(sibling) {
		t.Errorf("the sibling (%d) is gone: the TERM reached past the group", sibling)
	}
}

// signalSent is one kill(2) the recorder in TestSignalRefusedSendsNothing took.
type signalSent struct {
	pid int
	sig syscall.Signal
}

// Each refused pid, pgid and signal, with kill(2) swapped for a recorder, sends nothing: a pid of 0 or
// a pgid of 1 that got through would reach this process's group or every process this user has, and
// so would one past 32 bits, which kill(2) reads as 0 or -1. The calls that pass send the pid as given
// and the pgid negated.
func TestSignalRefusedSendsNothing(t *testing.T) {
	var sent []signalSent
	kill := signalKill
	signalKill = func(pid int, sig syscall.Signal) error {
		sent = append(sent, signalSent{pid, sig})
		return nil
	}
	t.Cleanup(func() { signalKill = kill })

	for _, c := range []struct {
		pid int
		sig iface.ProcSignal
	}{
		{0, iface.ProcTerm}, {0, iface.ProcUsr1}, {-1, iface.ProcKill}, {5, iface.ProcSignal(0)},
		{signalPidMax + 1, iface.ProcTerm}, {1<<32 - 1, iface.ProcKill}, {1 << 32, iface.ProcKill},
	} {
		if err := (Runner{}).Signal(c.pid, c.sig); err == nil {
			t.Errorf("Signal(%d, %d) gave no error", c.pid, c.sig)
		}
	}
	for _, c := range []struct {
		pgid int
		sig  iface.ProcSignal
	}{
		{1, iface.ProcTerm}, {1, iface.ProcKill}, {0, iface.ProcTerm}, {-5, iface.ProcKill},
		{5, iface.ProcStop}, {5, iface.ProcUsr1}, {5, iface.ProcSignal(0)},
		{signalPidMax + 1, iface.ProcTerm}, {1<<32 + 1, iface.ProcKill}, {1 << 32, iface.ProcKill},
	} {
		if err := (Runner{}).SignalGroup(c.pgid, c.sig); err == nil {
			t.Errorf("SignalGroup(%d, %d) gave no error", c.pgid, c.sig)
		}
	}
	if len(sent) != 0 {
		t.Fatalf("the refused calls sent %v, want nothing", sent)
	}

	for _, err := range []error{
		(Runner{}).Signal(5, iface.ProcUsr1),
		(Runner{}).SignalGroup(2, iface.ProcTerm),
		(Runner{}).SignalGroup(5, iface.ProcKill),
		(Runner{}).SignalGroup(signalPidMax, iface.ProcTerm),
	} {
		if err != nil {
			t.Errorf("a call that passes gave %v", err)
		}
	}
	want := []signalSent{{5, syscall.SIGUSR1}, {-2, syscall.SIGTERM}, {-5, syscall.SIGKILL}, {-signalPidMax, syscall.SIGTERM}}
	if !slices.Equal(sent, want) {
		t.Errorf("sent %v, want %v", sent, want)
	}
}
