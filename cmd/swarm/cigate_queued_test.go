package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// queuedHead is the head the process test's PR is enqueued at.
const queuedHead = "abc1234def5678"

// queuedStub is the gh the process test runs: a read answers that the PR waits its turn in the queue,
// and each step of the stop sends the binary, its parent, a TERM, a HUP and an INT before it answers.
// It logs "read" or the step's mutation to $QUEUED_GH_LOG, one line a call.
const queuedStub = `#!/bin/sh
case "$*" in
*disablePullRequestAutoMerge*) step=disablePullRequestAutoMerge ;;
*dequeuePullRequest*) step=dequeuePullRequest ;;
*)
  echo read >> "$QUEUED_GH_LOG"
  echo '{"data": {"repository": {"pullRequest": {"id": "PR_1", "state": "OPEN", "headRefOid": "` + queuedHead + `", "isInMergeQueue": true}}}}'
  exit 0 ;;
esac
kill -TERM $PPID; kill -HUP $PPID; kill -INT $PPID
echo "$step" >> "$QUEUED_GH_LOG"
echo '{}'
`

// readPoll is how often the test reads the stub's log while it waits for the first read.
const readPoll = 20 * time.Millisecond

// If `swarm _ci-gate queued`, sent a TERM while it waits, ended at Go's default, exited anything but
// 7, or left auto-merge on, a merge stopped by hand would leave the PR to merge unwatched; if the
// TERM, HUP or INT the stub sends as each step starts ended the stop, the PR would be left half
// stopped. Each goes red.
func TestCIGateQueuedStopsOnTERM(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "gh.log")
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(queuedStub), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "_ci-gate", "queued", "o/r", "12", queuedHead, "main", "0", "600", "0.05")
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARMDEV_") || strings.HasPrefix(kv, "PATH=")
	})
	cmd.Env = append(base, runMainEnv+"=1", "PATH="+dir+":/usr/bin:/bin", "QUEUED_GH_LOG="+logPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait() // its exit is read from ProcessState
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
	})
	for until := time.Now().Add(childWait); ; {
		if b, _ := os.ReadFile(logPath); strings.Contains(string(b), "read\n") {
			break
		}
		select {
		case <-exited:
			t.Fatalf("the binary ended before its first read: %s, stdout %q, stderr %q", cmd.ProcessState, stdout.String(), stderr.String())
		case <-time.After(readPoll):
		}
		if time.Now().After(until) {
			t.Fatalf("the binary made no read in %s", childWait)
		}
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(childWait):
		t.Fatalf("the binary did not end in %s after the TERM", childWait)
	}
	want := "stopped by SIGTERM\nauto-merge is off and it is out of the merge queue\n"
	if code := cmd.ProcessState.ExitCode(); code != 7 || stdout.String() != want || stderr.String() != "" {
		t.Errorf("after a TERM: %s, stdout %q, stderr %q; want exit 7, %q, nothing", cmd.ProcessState, stdout.String(), stderr.String(), want)
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(b), "read\ndisablePullRequestAutoMerge\ndequeuePullRequest\n") {
		t.Errorf("the stub logged %q; want reads, then auto-merge off, then out of the queue", b)
	}
}
