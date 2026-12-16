package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// stubSwarm is a bin/swarm.sh that records what it was given, one line each: every argument in
// brackets (so an empty one shows), stdin, the cwd, SWARM_PROJECT and SWARM_GH_VIA. Then it writes one
// line to stdout and one to stderr, and exits 7.
const stubSwarm = `#!/usr/bin/env bash
{
  for a in "$@"; do printf 'arg [%s]\n' "$a"; done
  printf 'stdin [%s]\n' "$(cat)"
  printf 'cwd [%s]\n' "$(pwd -P)"
  printf 'project [%s]\n' "${SWARM_PROJECT-unset}"
  printf 'via [%s]\n' "${SWARM_GH_VIA-unset}"
} > "$(dirname "$0")/record"
echo "the stub's stdout"
echo "the stub's stderr" >&2
exit 7
`

// stubHome makes a plugin root whose bin/swarm.sh is stubSwarm, and returns it.
func stubHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", "swarm.sh"), []byte(stubSwarm), 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

// withHome is the handoff with SWARMDEV_HOME set to home.
func withHome(home string) []string {
	env := handoff("", "")
	for i, kv := range env {
		if strings.HasPrefix(kv, envHome+"=") {
			env[i] = envHome + "=" + home
		}
	}
	return env
}

// If the bridge drops, reorders or joins an argument (the empty last one too), loses stdin, mixes the
// two streams, changes the exit code, sets no SWARM_PROJECT or leaves a stale one, drops SWARM_GH_VIA
// or runs from another cwd, this goes red.
func TestBridgeHandsTheFormToSwarmSh(t *testing.T) {
	home := stubHome(t)
	cwd := t.TempDir()
	t.Chdir(cwd)
	t.Setenv("SWARM_GH_VIA", "swarm.sh wrapper-fixture")
	t.Setenv("SWARM_PROJECT", "/a/stale/project")
	r := runFixture(t, withHome(home), "in one\nin two\n", "wrapper-fixture", "name", "a", "b c", "")
	if r.code != 7 || r.stdout != "the stub's stdout\n" || r.stderr != "the stub's stderr\n" {
		t.Errorf("the bash form: code %d, stdout %q, stderr %q; want 7, %q, %q",
			r.code, r.stdout, r.stderr, "the stub's stdout\n", "the stub's stderr\n")
	}
	realCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"arg [_name]", "arg [a]", "arg [b c]", "arg []",
		"stdin [in one\nin two]",
		"cwd [" + realCwd + "]",
		"project [/proj]",
		"via [swarm.sh wrapper-fixture]",
	}, "\n") + "\n"
	got, err := os.ReadFile(filepath.Join(home, "bin", "record"))
	if err != nil || string(got) != want {
		t.Errorf("the stub was given:\n%s(%v)\nwant:\n%s", got, err, want)
	}
}

// If the bridge runs with no plugin root, it would run a bin/swarm.sh relative to the cwd; this goes
// red when it does anything but refuse.
func TestBridgeRefusesWithNoHome(t *testing.T) {
	cwd := stubHome(t)
	t.Chdir(cwd)
	r := runFixture(t, withHome(""), "", "wrapper-fixture", "board-rel")
	want := "swarm: _board-rel: the frame names no plugin root (SWARMDEV_HOME), so there is no swarm.sh to run\n"
	if r.code != exitUsage || r.stdout != "" || r.stderr != want {
		t.Errorf("no home: code %d, stdout %q, stderr %q; want %d, nothing, %q", r.code, r.stdout, r.stderr, exitUsage, want)
	}
	if _, err := os.Stat(filepath.Join(cwd, "bin", "record")); err == nil {
		t.Errorf("no home: the cwd's bin/swarm.sh ran")
	}
}

// bridgeSleepy is a bin/swarm.sh that starts a child that sleeps a minute, writes the child's pid to
// child and then its own to pid, beside it under bin/, and sleeps a minute itself. Run as _deaf, it
// and its child ignore TERM, so the group TERM bridgeWithin sends first ends neither: only its KILL does.
const bridgeSleepy = `#!/usr/bin/env bash
[[ "$1" != _deaf ]] || trap '' TERM
d="$(dirname "$0")"
sleep 60 &
echo "$!" > "$d/child"
echo "$$" > "$d/pid"
sleep 60
`

// bridgeCall is a call whose frame names home as the plugin root, with stdout out and stderr dropped.
func bridgeCall(home string, out io.Writer) *call {
	return &call{stdin: strings.NewReader(""), stdout: out, stderr: io.Discard, frame: frame{home: home, project: "/proj"}}
}

// bridgeAlive reports whether process pid still runs: a signal 0 that does not find it gone.
func bridgeAlive(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

// bridgeSleepyRun runs bridgeSleepy's form through bridgeFor with left, and gives its exit code, how
// long bridgeFor took, and the pids the stub wrote: its own, then its child's. A pid still running when
// the test ends is killed then, so a failed run leaves no sleep behind.
func bridgeSleepyRun(t *testing.T, form string, left time.Duration) (int, time.Duration, map[string]int) {
	t.Helper()
	home := stubHome(t)
	if err := os.WriteFile(filepath.Join(home, "bin", "swarm.sh"), []byte(bridgeSleepy), 0o755); err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	start := time.Now()
	code := bridgeCall(home, out).bridgeFor(left, out, form)
	took := time.Since(start)
	pids := map[string]int{}
	for _, f := range []string{"pid", "child"} {
		data, err := os.ReadFile(filepath.Join(home, "bin", f))
		if err != nil {
			t.Fatalf("the stub wrote no %s before its bound of %v: %v", f, left, err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			t.Fatalf("the stub's %s: %v", f, err)
		}
		pids[f] = pid
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	}
	return code, took, pids
}

// If bridgeFor kills bash alone at its bound, sends the group no KILL after its TERM, or kills
// nothing, the child bash started lives on, and this goes red; so it does when the run is not cut (an
// exit other than bridgeCutExit).
func TestBridgeForKillsTheGroupAtTheBound(t *testing.T) {
	code, _, pids := bridgeSleepyRun(t, "_deaf", bridgeFloor)
	if code != bridgeCutExit {
		t.Errorf("the sleeping form exited %d; want %d, cut at its bound", code, bridgeCutExit)
	}
	// A child the kill orphaned is reaped by init, which may take a moment.
	until := time.Now().Add(3 * time.Second)
	for _, f := range []string{"pid", "child"} {
		for bridgeAlive(pids[f]) && time.Now().Before(until) {
			time.Sleep(10 * time.Millisecond)
		}
		if bridgeAlive(pids[f]) {
			t.Errorf("the stub's %s (pid %d) still runs after the bound", f, pids[f])
		}
	}
}

// If bridgeFor cuts a run with under a second left before that second has passed, or gives no cut,
// this goes red.
func TestBridgeForGivesASecondAtLeast(t *testing.T) {
	code, took, _ := bridgeSleepyRun(t, "_sleepy", 400*time.Millisecond)
	if code != bridgeCutExit || took < bridgeFloor {
		t.Errorf("0.4 s left: exit %d after %v; want %d after %v at least", code, took, bridgeCutExit, bridgeFloor)
	}
}

// If bridgeFor starts bash with no time left, or under a context of the call's that has already ended,
// the stub writes its record, and this goes red.
func TestBridgeForStartsNothingPastTheBound(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tc := range map[string]struct {
		left time.Duration
		ctx  context.Context
	}{
		"no time left":            {left: 0},
		"a bound already past":    {left: -time.Second},
		"the call's context over": {left: time.Hour, ctx: ended},
	} {
		home := stubHome(t)
		out := &bytes.Buffer{}
		c := bridgeCall(home, out)
		c.ctx = tc.ctx
		if code := c.bridgeFor(tc.left, out, "_board-rel"); code != bridgeCutExit || out.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q; want %d and nothing", name, code, out, bridgeCutExit)
		}
		if _, err := os.Stat(filepath.Join(home, "bin", "record")); err == nil {
			t.Errorf("%s: the stub ran", name)
		}
	}
}
