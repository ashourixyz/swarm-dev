package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// upgradeGuardWorker is the fixture that stands in for upgrade's worker: it starts the guard with
// upgradeGuardStart, prints the guard's pid and waits for its stdin to end, which a KILL cuts short.
const upgradeGuardWorker = "upgrade-guard-worker"

// upgradeGuardBinVar names the binary the stub swarm.sh (upgradeGuardStub) execs.
const upgradeGuardBinVar = "UPGRADE_GUARD_TEST_BIN"

// upgradeGuardStub is a bin/swarm.sh that execs the test binary in its own process with its
// arguments, as dispatch's EXEC_PORTED does, so the guard's parent is the worker that started it.
const upgradeGuardStub = "#!/bin/sh\nexec \"$" + upgradeGuardBinVar + "\" \"$@\"\n"

// upgradeGuardSettle is how long a test waits for a guard it started to be past Go's start, with its
// TERM caught: far longer than a start takes.
const upgradeGuardSettle = time.Second

// upgradeGuardWithin is how soon after its worker is KILLed the guard is to have KILLed its group:
// one read of its parent, a second, and the KILL.
const upgradeGuardWithin = 2 * time.Second

func init() {
	register(upgradeGuardWorker, entry{fixture: true, run: func(c *call) int {
		pid, err := c.upgradeGuardStart()
		if err != nil {
			return c.die(1, err.Error())
		}
		_, _ = fmt.Fprintln(c.stdout, pid)
		_, _ = io.Copy(io.Discard, c.stdin)
		return 0
	}})
}

// upgradeGuardEnv is this process's environment without its SWARMDEV_ names, with this test binary run
// as the command and its naps unscaled, then extra.
func upgradeGuardEnv(extra ...string) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	return append(append(env, runMainEnv+"=1", "SWARM_SLEEP_SCALE=1"), extra...)
}

// upgradeGuardKid is a process the test started and waits for.
type upgradeGuardKid struct {
	cmd    *exec.Cmd
	exited chan struct{} // closed once it has been waited for
}

// upgradeGuardRun starts cmd and a wait for it; the test's cleanup KILLs it and waits.
func upgradeGuardRun(t *testing.T, cmd *exec.Cmd) *upgradeGuardKid {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	k := &upgradeGuardKid{cmd: cmd, exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(k.exited) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-k.exited })
	return k
}

// upgradeGuardSleeper starts a sleep that joins the group pgid leads, as a call of upgrade's rounds does.
func upgradeGuardSleeper(t *testing.T, pgid int) *upgradeGuardKid {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	cmd.SysProcAttr = signalsJoinGroupAttr(pgid)
	return upgradeGuardRun(t, cmd)
}

// ended reports whether the process has been waited for within wait.
func (k *upgradeGuardKid) ended(wait time.Duration) bool {
	select {
	case <-k.exited:
		return true
	case <-time.After(wait):
		return false
	}
}

// If the guard does not KILL its group once its parent is gone, or the start does not put it at the
// head of a group of its own that a call can join, the sleeping child lives on, and this goes red.
func TestUpgradeGuardKillsItsGroupOnceTheWorkerIsGone(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(home, "bin", "swarm.sh"), upgradeGuardStub)
	worker := exec.Command(os.Args[0], upgradeGuardWorker)
	worker.Env = upgradeGuardEnv(envHome+"="+home, upgradeGuardBinVar+"="+os.Args[0])
	if _, err := worker.StdinPipe(); err != nil { // held open, so the worker waits
		t.Fatal(err)
	}
	out, err := worker.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	w := upgradeGuardRun(t, worker)
	line, err := bufio.NewReader(out).ReadString('\n')
	guard, perr := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || perr != nil {
		t.Fatalf("the worker printed %q, %v; want the guard's pid", line, err)
	}
	t.Cleanup(func() { _ = signalsKillGroup(guard) })
	child := upgradeGuardSleeper(t, guard)
	// The guard reads its parent from the stub's exec on: once it runs, it is to KILL nothing while the
	// worker lives.
	upgradeGuardRuns(t, guard, os.Args[0]+" "+upgradeGuardName+" "+strconv.Itoa(worker.Process.Pid))
	if child.ended(upgradeGuardSettle) {
		t.Fatalf("the child in the guard's group ended %s while the worker ran", child.cmd.ProcessState)
	}
	if err := worker.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-w.exited
	if !child.ended(upgradeGuardWithin) {
		t.Fatalf("the child in the guard's group still runs %v after its worker was KILLed", upgradeGuardWithin)
	}
	if ws, ok := child.cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
		t.Errorf("the child ended %s; want it KILLed", child.cmd.ProcessState)
	}
}

// If a TERM does not end the guard with 0, or ends it with a KILL of its group, this goes red.
func TestUpgradeGuardEndsOnATerm(t *testing.T) {
	t.Parallel()
	cmd := exec.Command(os.Args[0], upgradeGuardName, strconv.Itoa(os.Getpid()))
	cmd.Env = upgradeGuardEnv()
	cmd.SysProcAttr = signalsGroupAttr()
	guard := upgradeGuardRun(t, cmd)
	child := upgradeGuardSleeper(t, cmd.Process.Pid)
	if guard.ended(upgradeGuardSettle) {
		t.Fatalf("the guard ended before its TERM: %s", cmd.ProcessState)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if !guard.ended(childWait) {
		t.Fatalf("the guard still runs %v after its TERM", childWait)
	}
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("the guard ended %s on its TERM; want exit 0", cmd.ProcessState)
	}
	if child.ended(settle) {
		t.Errorf("the child in the guard's group ended %s on the guard's TERM; want it running", child.cmd.ProcessState)
	}
}

// If the guard takes other than one argument, or one that is no pid, without exitUsage, this goes red.
func TestUpgradeGuardRefusesItsUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"1", "2"}, {"x"}, {"0"}} {
		code, stdout, stderr := runMain(t, nil, "", append([]string{upgradeGuardName}, args...)...)
		if code != exitUsage || stdout != "" || !strings.HasPrefix(stderr, "swarm: "+upgradeGuardName) {
			t.Errorf("%s %q: code %d, stdout %q, stderr %q; want %d and one line", upgradeGuardName, args, code, stdout, stderr, exitUsage)
		}
	}
}

// upgradeGuardProject makes the least swarm project bin/swarm.sh runs a command in, and returns it.
func upgradeGuardProject(t *testing.T) string {
	t.Helper()
	proj, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{".claude/swarm", "docs/epics", "docs/stories"} {
		if err := os.MkdirAll(filepath.Join(proj, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(proj, ".claude", "swarm", "config"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", proj, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	return proj
}

// upgradeGuardPs is ps's field of process pid, trimmed, or "" once it is gone.
func upgradeGuardPs(pid int, field string) string {
	out, _ := exec.Command("ps", "-o", field+"=", "-p", strconv.Itoa(pid)).Output()
	return strings.TrimSpace(string(out))
}

// upgradeGuardRuns waits up to childWait for process pid's ps line to be want, the guard run in the
// process its start gave, and fails the test once it is another line or the process is gone.
func upgradeGuardRuns(t *testing.T, pid int, want string) {
	t.Helper()
	var args string
	for until := time.Now().Add(childWait); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		if args = upgradeGuardPs(pid, "args"); args == want || args == "" {
			break
		}
	}
	if args != want {
		t.Fatalf("pid %d, which the start gave, runs %q; want %q, the guard in the started process", pid, args, want)
	}
}

// If bin/swarm.sh runs _upgrade-guard in a subshell, not in its own process (EXEC_PORTED), the guard's
// parent is that swarm.sh, not the worker: the pid the start gives never runs the guard, and this goes red.
func TestUpgradeGuardThroughSwarmShHasTheWorkerAsItsParent(t *testing.T) {
	t.Parallel()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	c := bridgeCall(checkout, io.Discard)
	c.frame.project = upgradeGuardProject(t)
	var unset []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "SWARMDEV_") {
			unset = append(unset, name)
		}
	}
	c = c.bridgeWith(bridgeVars{set: []string{"SWARMDEV_BIN=" + os.Args[0], runMainEnv + "=1", "HOME=" + home,
		"CLAUDE_CONFIG_DIR=" + filepath.Join(home, "claude")}, unset: unset})
	guard, err := c.upgradeGuardStart()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = signalsKillGroup(guard) })
	// binary_exec runs the binary with argv[0] swarm.sh (BINARY_EXEC_NAME), where bash's own line names bash.
	upgradeGuardRuns(t, guard, "swarm.sh "+upgradeGuardName+" "+strconv.Itoa(os.Getpid()))
	if ppid := upgradeGuardPs(guard, "ppid"); ppid != strconv.Itoa(os.Getpid()) {
		t.Errorf("the guard's parent is %q; want the worker, %d", ppid, os.Getpid())
	}
}
