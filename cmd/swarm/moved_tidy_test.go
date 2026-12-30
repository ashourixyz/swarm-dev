package main

// tidy --stop-old-lead over real processes and the real ps, which tests/ held as a bash test. Which
// processes are its targets is internal/tidy's.

import (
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

// movedTidyRoot is the superseded session's process, bash run as claude: it starts a wait --lead, the test
// binary run as swarm.sh, writes its pid to wait.pid, and exits as the wait does.
const movedTidyRoot = `exec -a swarm.sh "$MOVED_TIDY_BIN" wait --lead 600000 > "$LEADWAIT_ROOT/out" 2>&1 &
echo $! > "$LEADWAIT_ROOT/wait.pid"
wait $!
`

// movedTidyRow is the lead file's claim row of session, run by pid, with the start the real ps gives.
func movedTidyRow(t *testing.T, session string, pid int) string {
	t.Helper()
	start, err := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid)).Output()
	tellMust(t, err)
	return "claim\t" + session + "\t" + strconv.Itoa(pid) + "\t" + strings.TrimSpace(string(start)) + "\t2026-12-26T12:00:00Z\n"
}

// The TERM --stop-old-lead sends ends a real wait --lead of the superseded session, which says so, exits 143
// and lets its pid file go, and the session's own process and the new lead's get none. If wait --lead did not
// catch TERM, it would die with no line, and the lead would not know its wait had stopped: this goes red.
func TestMovedTidyTermEndsWaitLead(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.write(t, "root.sh", movedTidyRoot)
	root := exec.Command("bash", filepath.Join(f.root, "root.sh"))
	root.Args[0] = "claude"
	root.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARM") || strings.HasPrefix(kv, "HERDR_")
	}), append(slices.Clone(f.env), runMainEnv+"=1", "MOVED_TIDY_BIN="+os.Args[0])...)
	root.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so the cleanup reaches the wait too
	lead := exec.Command("sleep", "600")
	tellMust(t, root.Start())
	t.Cleanup(func() { _ = syscall.Kill(-root.Process.Pid, syscall.SIGKILL) })
	tellMust(t, lead.Start())
	t.Cleanup(func() { _ = lead.Process.Kill(); _ = lead.Wait() })
	wait := 0
	for end := time.Now().Add(10 * time.Second); wait == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		wait, _ = strconv.Atoi(strings.TrimSpace(leadWaitTestLog(f.root, "wait.pid")))
	}
	f.waitPid(t, wait)
	nextTestWrite(t, f.path(".swarm/lead/leads.tsv"), movedTidyRow(t, "old", root.Process.Pid)+movedTidyRow(t, "new", lead.Process.Pid))

	got := tidyCmdRun(f.env, &tidyCmdStore{}, &tidyCmdCloses{}, tidyStopFlag)
	// A program the wait runs just then is a target of its own, listed before it.
	session, target := "  session old, pid "+strconv.Itoa(root.Process.Pid)+":\n", "    target  "+strconv.Itoa(wait)+"  wait --lead  sent TERM"
	if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, session) || !strings.Contains(got.stdout, target) {
		t.Errorf("tidy %s: code %d, stdout %q, stderr %q; want 0, %q and %q in it, nothing", tidyStopFlag, got.code, got.stdout, got.stderr, session, target)
	}
	if code := leadWaitTestExit(t, root); code != 143 { // -1 had the TERM reached the root itself
		t.Errorf("the superseded session's process exited %d; want 143, its wait --lead's code", code)
	}
	if out, want := leadWaitTestLog(f.root, "out"), "wait-failed: exit 143, exit: swarm.sh wait --lead\n"; out != want {
		t.Errorf("the wait --lead said %q; want %q", out, want)
	}
	if pid := f.read(".swarm/lead/pid"); pid != "" {
		t.Errorf("the pid file holds %q; want it gone", pid)
	}
	if err := lead.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("the new lead's process: %v; want it still running", err)
	}
}
