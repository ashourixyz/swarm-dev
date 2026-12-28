package main

// These tests run the status entry (statusRun) on status_test.go's fixture project, with a stand-in
// for signals.go's report catch whose cancel stands for the signal, and the bridge's run of swarm.sh
// under a call's context. signals_test.go holds the catch itself to its signals.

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

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// statusCmdWait bounds each wait on a stub or a run: far less than the stubs' 30 s sleep, so a read the
// cancel missed is still running when the test gives up on it.
const statusCmdWait = 10 * time.Second

// statusCmdSleeper is a stub that writes its pid to $1, then sleeps 30 s as that pid.
const statusCmdSleeper = `#!/bin/sh
echo $$ > "$1.tmp" && mv "$1.tmp" "$1"
exec sleep 30
`

// statusCmdWithin is a stub swarm.sh whose read runs as bin/lib/merge.sh's within runs one: perl forks
// it into a process group of its own and, on TERM, kills that group and exits. perl writes the read's
// pid to $2 once its TERM trap is set, and the read sleeps 30 s.
const statusCmdWithin = `perl -e 'my $f = shift; my $p = fork; defined $p or exit 127;
if (!$p) { setpgrp; exec "sleep", "30" }
setpgrp $p, $p; $SIG{TERM} = sub { kill "KILL", -$p, $p; exit 143 };
open(my $h, ">", "$f.tmp") or exit 1; print $h "$p\n"; close $h; rename "$f.tmp", $f; waitpid $p, 0' -- "$2"
`

// statusCmdCatch stands in for signalsReportCatch: cancel is the signal. Its stop runs the cleanup and
// the exit, as the catch does once the entry has returned, only when the context was cancelled.
type statusCmdCatch struct {
	cancel context.CancelCauseFunc
	exit   int
}

func (f *statusCmdCatch) catch(parent context.Context, cleanup func(), exit func(int)) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	f.cancel = cancel
	return ctx, func() {
		if ctx.Err() != nil {
			cleanup()
			exit(signalsExitBase + int(syscall.SIGTERM))
		}
	}
}

// statusCmdPid waits for a stub's pid in file and gives it.
func statusCmdPid(t *testing.T, file string) int {
	t.Helper()
	for end := time.Now().Add(statusCmdWait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(file); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				// A stub the test lost is killed at its end.
				t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
				return pid
			}
		}
	}
	t.Fatalf("no pid in %s after %v", file, statusCmdWait)
	return 0
}

// statusCmdGone waits for pid to end, and says whether it did.
func statusCmdGone(pid int) bool {
	for end := time.Now().Add(statusCmdWait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return true
		}
	}
	return false
}

// If the entry runs the report with a frame whose starts per review is unset or no whole number, reads
// other than its first argument, or stops taking NO_AGENT_ASKS's commands, this goes red.
func TestStatusCmdArgs(t *testing.T) {
	for _, env := range []map[string]string{nil, {frameEnvStartsPerReview: "three"}, {frameEnvStartsPerReview: "-1"}} {
		var errs bytes.Buffer
		c := &call{stdout: io.Discard, stderr: &errs, store: store.Files{}, frame: frame{env: env}}
		if code := statusRun(c, (&statusCmdCatch{}).catch, func(int) {}); code != exitUsage || !strings.HasPrefix(errs.String(), "swarm: status: "+frameEnvStartsPerReview) {
			t.Errorf("status over %q exited %d, stderr %q; want %d and a status: line naming %s", env, code, errs.String(), exitUsage, frameEnvStartsPerReview)
		}
	}
	for all, args := range map[string][]string{"": nil, "--all": {"--all"}, "x": {"x", "tell", "9"}} {
		in, err := statusArgsIn(&call{args: args, frame: frame{env: statusCmdStarts()}})
		if err != nil || in.all != all || strings.Join(in.asks, " ") != statusCmdAsks || in.perReview != 3 {
			t.Errorf("status %q: %+v, %v; want %q, NO_AGENT_ASKS's commands and 3", args, in, err, all)
		}
	}
}

// statusCmdAsks is bin/lib/lifecycle.sh's NO_AGENT_ASKS, written out here so a change to leadWaitAsks goes red.
const statusCmdAsks = "tell story review-agent step-up _step-up restart agent _note-wake"

// statusCmdStarts is a frame's environment with STARTS_PER_REVIEW as bash holds it.
func statusCmdStarts() map[string]string { return map[string]string{frameEnvStartsPerReview: "3"} }

// If the signal's cancel does not reach the herdr agent list status reads itself, the read runs on;
// if the report goes on printing what its cancelled reads give, or leaves a file in TMPDIR, or the
// entry stops calling the catch's stop once the report is done, this goes red.
func TestStatusCmdSignalEndsRead(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	nextArmsWrite(t, fx.root+"/bin/herdr", strings.ReplaceAll(statusCmdSleeper, `"$1`, `"$NEXT_ARMS_ROOT/list.pid`))
	var out, errs bytes.Buffer
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs,
		store: store.Files{}, frame: frame{home: checkout, project: fx.proj, board: fx.proj + "/docs", boardInRepo: true,
			agentKinds: "code docs chore", noAgentStarts: noAgentTestStarts, backlog: "conduct-backlog", backlogSet: true,
			agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv",
			claudeProjects: fx.root + "/claude/projects", env: statusCmdStarts()}}
	f := &statusCmdCatch{exit: -1}
	done := make(chan int, 1)
	go func() { done <- statusRun(c, f.catch, func(code int) { f.exit = code }) }()
	pid := statusCmdPid(t, fx.root+"/list.pid")
	f.cancel(errors.New("SIGTERM"))
	if !statusCmdGone(pid) {
		t.Errorf("herdr's agent list (pid %d) outlived the cancel by %v", pid, statusCmdWait)
	}
	select {
	case code := <-done:
		if code != 0 || f.exit != signalsExitBase+int(syscall.SIGTERM) {
			t.Errorf("status returned %d and the catch exited %d; want 0, then the catch's exit 143", code, f.exit)
		}
	case <-time.After(statusCmdWait):
		t.Fatalf("status did not return %v after the cancel", statusCmdWait)
	}
	if out.Len() != 0 || errs.Len() != 0 {
		t.Errorf("status printed %q and %q after the cancel; want nothing", out.String(), errs.String())
	}
	if left, _ := filepath.Glob(fx.tmp + "/*"); len(left) != 0 {
		t.Errorf("TMPDIR holds %q after the cancel; want the report's files gone", left)
	}
}

// If the bridge runs swarm.sh with no regard for the call's context, a bash read the signal cancels
// runs on, and status waits for it; if its cancel kills bash's group with no TERM first, the read a
// within in it started in a group of its own runs on: either way this goes red.
func TestStatusCmdBridgeCancel(t *testing.T) {
	home := t.TempDir()
	nextArmsWrite(t, home+"/bin/swarm.sh", statusCmdWithin)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &call{ctx: ctx, stdout: io.Discard, stderr: io.Discard, frame: frame{home: home, project: home}}
	done := make(chan int, 1)
	go func() { done <- c.swarm(io.Discard, "_"+nextReadsForm, home+"/read.pid") }()
	pid := statusCmdPid(t, home+"/read.pid")
	cancel()
	select {
	case code := <-done:
		if code != bridgeCutExit {
			t.Errorf("the cancelled bash read exited %d; want %d, a cut", code, bridgeCutExit)
		}
	case <-time.After(statusCmdWait):
		t.Fatalf("the bash read did not return %v after the cancel", statusCmdWait)
	}
	if !statusCmdGone(pid) {
		t.Errorf("the read within started in its own group (pid %d) outlived the cancel", pid)
	}
}

// If status goes on past a next step it could not work out, it prints a Next section with no step in it,
// which reads as nothing to do, runs the idle check, and exits 0, where bash's status stopped there under
// set -e with exit 1: this goes red.
func TestStatusCmdStepFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	fx := statusTestSetup(t, false, "120")
	// The fixture's one story, which next's step reads first.
	locked := fx.proj + "/docs/stories/s1.md"
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	var out, errs bytes.Buffer
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs,
		store: store.Files{}, frame: frame{home: checkout, project: fx.proj, board: fx.proj + "/docs", boardInRepo: true,
			agentKinds: "code docs chore", noAgentStarts: noAgentTestStarts, backlog: "conduct-backlog", backlogSet: true,
			agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv",
			claudeProjects: fx.root + "/claude/projects", env: statusCmdStarts()}}
	code := statusRun(c, (&statusCmdCatch{}).catch, func(int) {})
	if code != 1 || strings.Contains(out.String(), "\nNext\n") || !strings.Contains(errs.String(), "the step could not be worked out") {
		t.Errorf("status with an unreadable story exited %d, printed\n%s\nstderr\n%s\nwant exit 1, no Next section, and the step's warning", code, out.String(), errs.String())
	}
	if strings.Contains(errs.String(), "idle check failed") {
		t.Errorf("status ran the idle check after the step failed: %s", errs.String())
	}
}
