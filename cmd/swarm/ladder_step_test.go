package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ladder"
)

// ladderStepTestSwarm is a plugin root's swarm.sh whose _step-up writes to calls beside it its arguments,
// the SWARM_STALL_READS it got, the pid in its story's step lock and its bash's argv[0] as ps shows it,
// prints a line, then exits with the
// code in code (0 with none); with hang there it writes its pid to pid and sleeps instead. Any other
// command exits 9.
const ladderStepTestSwarm = `#!/usr/bin/env bash
d="$(dirname "$0")"
[ "$1" = _step-up ] || exit 9
lock="$(cat "${SWARM_PROJECT}/.swarm/locks/step-up-$2/pid" 2>/dev/null)"
argv0="$(ps -o command= -p "$$")"
shift
{ printf 'args'; printf ' [%s]' "$@"; printf '\nreads [%s]\nlock [%s]\nargv0 [%s]\n' "${SWARM_STALL_READS-unset}" "${lock}" "${argv0%% *}"; } > "$d/calls"
echo "stepped up"
if [ -f "$d/hang" ]; then echo "$$" > "$d/pid"; exec sleep 300; fi
exit "$(cat "$d/code" 2>/dev/null || echo 0)"
`

// ladderStepTestFx is a project whose story s1 has a builder on sonnet under sonnet,opus, so a step-up is
// due, over the stub plugin root.
type ladderStepTestFx struct {
	proj, bin string
	out, err  bytes.Buffer
	c         *call
}

func ladderStepTestSetup(t *testing.T) *ladderStepTestFx {
	t.Helper()
	f := &ladderStepTestFx{proj: t.TempDir()}
	home := bridgeStub(t, ladderStepTestSwarm)
	f.bin = filepath.Join(home, "bin")
	s := filepath.Join(f.proj, ".swarm")
	ladderStepTestWrite(t, filepath.Join(s, "agents.tsv"), "2026-12-17\tcode\ts1\tclaude\tsonnet\thigh\tsid-s1\n")
	ladderStepTestWrite(t, filepath.Join(s, "events.tsv"), "2026-12-17T10:00:00Z\tstory\ts1\tw:lead\tok\n")
	f.c = &call{stdin: strings.NewReader(""), stdout: &f.out, stderr: &f.err, store: store.Files{}, frame: frame{
		home: home, project: f.proj, board: f.proj + "/docs", agentNameMax: "32",
		eventsLog: filepath.Join(s, "events.tsv"), agentsLog: filepath.Join(s, "agents.tsv"),
		settings: []setting{{key: ladderStepLadderKey, value: "sonnet,opus"}},
		env:      map[string]string{frameEnvStepUpBusy: "5"},
	}}
	return f
}

// ladderStepTestWrite writes body to path, making its folder.
func ladderStepTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// calls is what the stub's _step-up wrote, "" when it never ran.
func (f *ladderStepTestFx) calls() string {
	data, _ := os.ReadFile(filepath.Join(f.bin, "calls"))
	return string(data)
}

// If the step-up is not a swarm.sh _step-up of its own whose bash runs by its path on PATH, as
// "${BASH}" ran it, gets an empty findings argument or loses the caller's SWARM_STALL_READS, stdout or
// exit, runs without the lock or leaves it behind, this goes red.
func TestLadderStepRunsTheStepUpAsASwarmShOfItsOwn(t *testing.T) {
	t.Setenv("SWARM_STALL_READS", "bg=1 test=0 sign=0")
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, want string }{
		{"s1 findings-3 /f.md", "args [s1] [findings-3] [/f.md]\n"},
		{"s1 stalled", "args [s1] [stalled]\n"},
	} {
		f := ladderStepTestSetup(t)
		ladderStepTestWrite(t, filepath.Join(f.bin, "code"), "4\n")
		f.c.args = strings.Fields(tc.args)
		if code := ladderStepCmd(f.c); code != 4 || f.out.String() != "stepped up\n" {
			t.Errorf("_ladder-step %s exited %d, printed %q; want the step-up's 4 and its line; stderr %q", tc.args, code, f.out.String(), f.err.String())
		}
		want := tc.want + "reads [bg=1 test=0 sign=0]\nlock [" + strconv.Itoa(os.Getpid()) + "]\nargv0 [" + bash + "]\n"
		if got := f.calls(); got != want {
			t.Errorf("_ladder-step %s: the step-up wrote %q; want %q", tc.args, got, want)
		}
		if _, err := os.Stat(ladder.LockDir(f.proj, "s1")); err == nil {
			t.Errorf("_ladder-step %s left its lock behind", tc.args)
		}
	}
}

// If the arguments or the frame go unchecked, a bad call steps a build up; this goes red.
func TestLadderStepRefusesABadCall(t *testing.T) {
	for _, tc := range []struct {
		args []string
		env  map[string]string
		code int
	}{
		{[]string{"s1"}, nil, exitUsage},
		{[]string{"s1", "no-pr", "/f.md", "x"}, nil, exitUsage},
		{[]string{"", "no-pr"}, nil, exitUsage},
		{[]string{"s1", ""}, nil, exitUsage},
		{[]string{"s1", "no-pr"}, map[string]string{frameEnvStepUpBusy: ""}, 1},
	} {
		f := ladderStepTestSetup(t)
		if tc.env != nil {
			f.c.frame.env = tc.env
		}
		f.c.args = tc.args
		if code := ladderStepCmd(f.c); code != tc.code || strings.Count(f.err.String(), "\n") != 1 || f.calls() != "" {
			t.Errorf("_ladder-step %q exited %d, said %q, ran %q; want %d, one line, no step-up", tc.args, code, f.err.String(), f.calls(), tc.code)
		}
	}
}

// If the step-up does not run under the caller's context, a red scan's step-up outlives wait-pr's
// deadline; here the context's end must kill it and free the lock.
func TestLadderStepEndsWithTheCallersContext(t *testing.T) {
	f := ladderStepTestSetup(t)
	ladderStepTestWrite(t, filepath.Join(f.bin, "hang"), "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.c.ctx = ctx
	step, err := newLadderStep(f.c)
	if err != nil {
		t.Fatal(err)
	}
	ran := make(chan int, 1)
	go func() { ran <- step("s1", "ci-red-2", "") }()
	pid := watchTestPid(t, filepath.Join(f.bin, "pid"))
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	cancel()
	select {
	case code := <-ran:
		if code != bridgeCutExit {
			t.Errorf("the step-up exited %d, want %d (cut)", code, bridgeCutExit)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the step-up still runs 20 s after the caller's context ended")
	}
	if !watchTestGone(pid) {
		t.Errorf("the step-up's bash %d still runs after the caller's context ended", pid)
	}
	if _, err := os.Stat(ladder.LockDir(f.proj, "s1")); err == nil {
		t.Error("the lock is still there once the cut step-up returned")
	}
}

// If the frame's STEP_UP_BUSY did not reach the rule, or the lock another step-up holds were taken, a
// caller would read a step-up already running as none due, or run a second: this goes red.
func TestLadderStepLockHeld(t *testing.T) {
	f := ladderStepTestSetup(t)
	ladderStepTestWrite(t, filepath.Join(ladder.LockDir(f.proj, "s1"), "pid"), strconv.Itoa(os.Getpid())+"\n")
	f.c.args = []string{"s1", "stalled"}
	if code := ladderStepCmd(f.c); code != 5 || f.out.Len() != 0 || f.calls() != "" {
		t.Errorf("_ladder-step under a held lock exited %d, printed %q, ran %q; want 5, nothing and no step-up", code, f.out.String(), f.calls())
	}
}
