package main

import (
	"bytes"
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

// updateTestPoll is how often the signal tests look for a file the stubs write, or for a group to be gone.
const updateTestPoll = 20 * time.Millisecond

// updateTestReap is how long a test lets a process KILLed with its group stay a zombie, before init
// reaps it once its parent is gone. A process the stop missed lives on for its whole sleep.
const updateTestReap = time.Second

// The stubs: a claude that sleeps when CLAUDE_SLEEP is set, writing its pid, which leads its group, to
// claude.pid; and a new copy whose swarm.sh version writes its own pid to group, then starts a nested
// sleep in that group and waits for it. With TERM_DEAF set both ignore TERM, so only the KILL after the
// grace stops them.
const (
	updateTestClaude = `#!/bin/sh
[ -n "${CLAUDE_SLEEP:-}" ] || exit 0
echo $$ > "$UPDATE_TEST_DIR/claude.pid"
sleep 60 &
wait
`
	updateTestCopy = `[ -z "${TERM_DEAF:-}" ] || trap '' TERM
echo $$ > "$UPDATE_TEST_DIR/group"
sleep 60 &
wait
`
)

// updateTestRun is the update entry, running as a child of the test with the claude stub first on PATH
// and an installed_plugins.json whose one user entry of swarm-dev@swarm-dev names the stub new copy.
type updateTestRun struct {
	t      *testing.T
	dir    string
	cmd    *exec.Cmd
	exited chan struct{}
	out    bytes.Buffer // stdout and stderr, read only once exited is closed
}

// updateTestStart starts the entry as a copy outside the plugin cache, with env added.
func updateTestStart(t *testing.T, env ...string) *updateTestRun {
	t.Helper()
	dir := t.TempDir()
	stubs, copyDir, config := filepath.Join(dir, "bin"), filepath.Join(dir, "new"), filepath.Join(dir, "config")
	for _, d := range []string{stubs, filepath.Join(copyDir, "bin"), filepath.Join(config, "plugins")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(stubs, "claude"), updateTestClaude)
	writeExecutable(t, filepath.Join(copyDir, "bin", "swarm.sh"), updateTestCopy)
	record := `{"version": 2, "plugins": {"swarm-dev@swarm-dev": [{"scope": "user", "installPath": ` + strconv.Quote(copyDir) + `}]}}`
	if err := os.WriteFile(filepath.Join(config, "plugins", "installed_plugins.json"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &updateTestRun{t: t, dir: dir, exited: make(chan struct{})}
	r.cmd = exec.Command(os.Args[0], "update", "swarm-dev@swarm-dev", "swarm-dev", "", "")
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	r.cmd.Env = append(append(base, runMainEnv+"=1", "PATH="+stubs+":"+os.Getenv("PATH"),
		"CLAUDE_CONFIG_DIR="+config, "UPDATE_TEST_DIR="+dir), env...)
	r.cmd.Stdout, r.cmd.Stderr = &r.out, &r.out
	// A group the stop missed holds the output pipe open: Wait returns this long after update exits, so
	// the test names the exit code and the live group, not a hang.
	r.cmd.WaitDelay = updateTestReap
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = r.cmd.Wait()
		close(r.exited)
	}()
	t.Cleanup(func() {
		_ = r.cmd.Process.Kill()
		<-r.exited
	})
	return r
}

// pid is the pid a stub wrote to name under the run's folder, once it has, failing the test if the
// entry ends or childWait passes first.
func (r *updateTestRun) pid(name string) int {
	r.t.Helper()
	for until := time.Now().Add(childWait); time.Now().Before(until); time.Sleep(updateTestPoll) {
		select {
		case <-r.exited:
			r.t.Fatalf("update ended before %s was written: %s", name, r.out.String())
		default:
		}
		b, err := os.ReadFile(filepath.Join(r.dir, name))
		if n, convErr := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && convErr == nil {
			return n
		}
	}
	r.t.Fatalf("no %s in %s", name, childWait)
	return 0
}

// stop sends sig once the group in name runs, and fails the test unless update exits 128 plus its
// number, no sooner than least after the signal, with no process of that group left.
func (r *updateTestRun) stop(name string, sig syscall.Signal, least time.Duration) {
	r.t.Helper()
	pgid := r.pid(name)
	r.t.Cleanup(func() { _ = signalsKillGroup(pgid) })
	sent := time.Now()
	if err := r.cmd.Process.Signal(sig); err != nil {
		r.t.Fatal(err)
	}
	select {
	case <-r.exited:
	case <-time.After(childWait):
		r.t.Fatalf("update did not end in %s after %s", childWait, sig)
	}
	if took := time.Since(sent); took < least {
		r.t.Errorf("update ended %s after %s, before the grace of %s", took, sig, least)
	}
	if got, want := r.cmd.ProcessState.ExitCode(), signalsExitBase+int(sig); got != want {
		r.t.Errorf("update exited %d on %s, want %d: %s", got, sig, want, r.out.String())
	}
	for until := time.Now().Add(updateTestReap); !signalsGroupGone(pgid); time.Sleep(updateTestPoll) {
		if time.Now().After(until) {
			r.t.Fatalf("%s's group %d still has a process after update exited on %s", name, pgid, sig)
		}
	}
}

// If update stops catching a signal (a context from context.Background), exits with another code, or
// leaves the new copy's nested child running when it returns, the case for that signal goes red.
func TestUpdateSignalStopsTheNewCopysGroup(t *testing.T) {
	// Written out here, not taken from signals.go's stops, so a change there goes red.
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			updateTestStart(t).stop("group", sig, 0)
		})
	}
}

// If the stop KILLs at once, or never KILLs a group that ignores TERM, or returns before that group is
// gone, this goes red.
func TestUpdateSignalKillsATermDeafGroupAfterTheGrace(t *testing.T) {
	t.Parallel()
	updateTestStart(t, "TERM_DEAF=1").stop("group", syscall.SIGTERM, updateGrace)
}

// If a signal while claude runs leaves claude's group running, or update goes on to the new copy, this
// goes red.
func TestUpdateSignalStopsClaudesGroup(t *testing.T) {
	t.Parallel()
	r := updateTestStart(t, "CLAUDE_SLEEP=1")
	r.stop("claude.pid", syscall.SIGTERM, 0)
	if _, err := os.Stat(filepath.Join(r.dir, "group")); err == nil {
		t.Errorf("the new copy ran after update was stopped in claude")
	}
}

// If update runs with other than its four arguments, which bin/swarm.sh never passes, it must refuse.
func TestUpdateRefusesOtherArguments(t *testing.T) {
	if got := runFixture(t, nil, "", "update", "swarm-dev@swarm-dev"); got.code != exitUsage || got.stdout != "" || got.stderr == "" {
		t.Errorf("one argument: code %d, stdout %q, stderr %q; want %d and a line on stderr", got.code, got.stdout, got.stderr, exitUsage)
	}
}
