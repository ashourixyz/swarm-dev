package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tidyStopSetup is tidyCmdSetup's world with session old superseded by new, and a ps stub that logs its
// call and lists a sleep this test started, the pid it gives, as old's wait --lead. The one real signal a
// run can send so reaches this test's own child.
func tidyStopSetup(t *testing.T) (tidyCmdWorld, *exec.Cmd) {
	t.Helper()
	w := tidyCmdSetup(t)
	child := exec.Command("sleep", "600")
	// A test before this one may have left TERM ignored in this process (ignoreStops), which the child would
	// inherit. A caught signal is at its default in a child, so TERM is caught while it starts.
	ignored := signal.Ignored(syscall.SIGTERM)
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGTERM)
	err := child.Start()
	signal.Stop(caught)
	if ignored {
		signal.Ignore(syscall.SIGTERM)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	const start = "Sat Dec 26 10:00:00 2026"
	if err := os.MkdirAll(filepath.Join(w.proj, ".swarm", "lead"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Pids past every system's limit, so nothing real has them.
	tidyCmdWrite(t, filepath.Join(w.proj, ".swarm", "lead", "leads.tsv"),
		"claim\told\t99999100\t"+start+"\t2026-12-26T12:00:00Z\nclaim\tnew\t99999900\t"+start+"\t2026-12-26T12:01:00Z\n", 0o600)
	tidyCmdWrite(t, filepath.Join(w.bin, "ps"), "#!/bin/sh\necho \"ps $*\" >> "+w.log+"\n"+
		"echo '99999100 1 "+start+" claude'\necho '99999900 1 "+start+" claude'\n"+
		"echo '"+strconv.Itoa(child.Process.Pid)+" 99999100 "+start+" swarm.sh wait --lead'\n", 0o700)
	return w, child
}

// tidyStopLeft fails the test unless the removable worktree is still there and no pane was closed.
func tidyStopLeft(t *testing.T, name string, w tidyCmdWorld, f *tidyCmdCloses) {
	t.Helper()
	if _, err := os.Stat(w.tree); err != nil {
		t.Errorf("%s: worktree %v; want it left in place", name, err)
	}
	if len(f.closed) != 0 {
		t.Errorf("%s: closed %q; want no pane closed", name, f.closed)
	}
}

// Each refused call exits 1 with its line before any ps, herdr or gh call, and its target still runs. They
// run inside herdr, so a call that fell through to tidy --yes would close w:2 and remove the worktree.
func TestTidyStopRefuses(t *testing.T) {
	w, child := tidyStopSetup(t)
	for _, c := range []struct {
		name string
		env  []string
		args []string
		die  string
	}{
		{"an agent's session", []string{leadCmdEnvAgent + "=build-x"}, []string{tidyStopFlag}, tidyStopDieAgent},
		{"a gh caller's session", []string{leadCmdEnvGhCaller + "=build-x"}, []string{tidyStopFlag}, tidyStopDieAgent},
		{"a word after the flag", nil, []string{tidyStopFlag, "x"}, tidyStopDieArgs},
		{"the flag after --yes", nil, []string{"--yes", tidyStopFlag}, tidyStopDieArgs},
		{"the flag after --board", nil, []string{"--board", tidyStopFlag}, tidyStopDieArgs},
	} {
		f := &tidyCmdCloses{}
		got := tidyCmdRun(tidyCmdFrame(w, append(c.env, "HERDR_ENV=1", "HERDR_PANE_ID=w:1")...), &tidyCmdStore{}, f, c.args...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+c.die+"\n" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 1, nothing, %q", c.name, got.code, got.stdout, got.stderr, c.die)
		}
		if calls := tidyCmdCalls(t, w); calls != "" {
			t.Errorf("%s: it ran %q; want no ps, herdr or gh call", c.name, calls)
		}
		tidyStopLeft(t, c.name, w, f)
	}
	if err := child.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("the target: %v; want it still running", err)
	}
}

// With HERDR_ENV unset the form runs: it reads ps, sends the target TERM through the herdr adapter, and
// makes no herdr or gh call. If the flag fell into the default path, it would die with require_herdr's
// line; if the wiring sent another signal, the child would end by that one.
func TestTidyStopWithoutHerdr(t *testing.T) {
	w, child := tidyStopSetup(t)
	f := &tidyCmdCloses{}
	got := tidyCmdRun(tidyCmdFrame(w), &tidyCmdStore{}, f, tidyStopFlag)
	line := "    target  " + strconv.Itoa(child.Process.Pid) + "  wait --lead  sent TERM, still running\n" // the stub lists it to the end
	if got.code != 0 || got.stderr != "" || !strings.HasSuffix(got.stdout, "  session old, pid 99999100:\n"+line) {
		t.Fatalf("tidy %s: code %d, stdout %q, stderr %q; want 0, %q last, nothing", tidyStopFlag, got.code, got.stdout, got.stderr, line)
	}
	if calls := tidyCmdCalls(t, w); strings.Count(calls, "ps -A -ww") != 3 || strings.Count(calls, "\n") != 3 {
		t.Errorf("it ran %q; want three ps reads alone", calls)
	}
	tidyStopLeft(t, "tidy "+tidyStopFlag, w, f)
	ended := make(chan error, 1)
	go func() { ended <- child.Wait() }()
	select {
	case err := <-ended:
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGTERM {
			t.Errorf("the target ended with %v; want it ended by TERM. The command printed %q", err, got.stdout)
		}
	case <-time.After(30 * time.Second):
		t.Errorf("the target, pid %d, still runs 30 s after the command, which printed %q", child.Process.Pid, got.stdout)
	}
}

// A lead file that cannot be read exits 1 with nothing on stdout and no ps read. If the form dropped the
// error, it would exit 0 having stopped nothing.
func TestTidyStopBadLeadFile(t *testing.T) {
	w, _ := tidyStopSetup(t)
	tidyCmdWrite(t, filepath.Join(w.proj, ".swarm", "lead", "leads.tsv"), "claim\told\n", 0o600)
	got := tidyCmdRun(tidyCmdFrame(w), &tidyCmdStore{}, &tidyCmdCloses{}, tidyStopFlag)
	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: tidy: the lead file could not be read") {
		t.Errorf("a bad lead file: code %d, stdout %q, stderr %q; want 1, nothing, its line", got.code, got.stdout, got.stderr)
	}
	if calls := tidyCmdCalls(t, w); calls != "" {
		t.Errorf("a bad lead file: it ran %q; want no call", calls)
	}
}
