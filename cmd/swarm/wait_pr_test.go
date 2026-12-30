package main

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/waitpr"
)

// waitPrTestHead is the PR's head in every case.
const waitPrTestHead = "1111111111111111111111111111111111111111"

// waitPrTestURL is the PR every case waits on.
const waitPrTestURL = "https://github.com/o/r/pull/7"

// waitPrTestGh is the gh stub: it logs each call, but GraphQL's, to gh.log; GraphQL fails, or with a
// file hang beside the stubs writes its pid to gh.pid and sleeps past any test; pr view answers the
// head, mergeable, with no changed file count; a check-runs read answers one check in progress, green
// with a file green, and with a file hold.<waiter> writes its pid to held and sleeps past any test.
const waitPrTestGh = `#!/bin/sh
case "$*" in
  "api graphql"*) if [ -e "$WATCH_TEST_ROOT/hang" ]; then echo "$$" > "$WATCH_TEST_ROOT/gh.pid"; exec /bin/sleep 300; fi
                  echo "stub gh: GraphQL is off" >&2; exit 1 ;;
esac
echo "$*" >> "$WATCH_TEST_ROOT/gh.log"
case "$*" in
  "pr view"*) echo "` + waitPrTestHead + ` MERGEABLE main OPEN - feature" ;;
  *check-runs*)
    if [ -e "$WATCH_TEST_ROOT/hold.$WAITER" ]; then echo "$$" > "$WATCH_TEST_ROOT/held"; exec /bin/sleep 300; fi
    if [ -e "$WATCH_TEST_ROOT/green" ]; then s=completed c='"success"'; else s=in_progress c=null; fi
    printf '{"total_count":1,"check_runs":[{"name":"test","status":"%s","conclusion":%s}]}\n' "$s" "$c" ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`

// waitPrTestSetup is a project with no story, the gh stub and watch_test.go's sleep stub first on PATH.
func waitPrTestSetup(t *testing.T) watchTestFx {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := watchTestFx{root: root, proj: root + "/proj"}
	for _, d := range []string{"bin", "claude", "tmp", "proj/.claude/swarm", "proj/docs/stories", "proj/.swarm"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(root, "bin", "gh"), waitPrTestGh)
	writeExecutable(t, filepath.Join(root, "bin", "sleep"), watchTestSleep)
	if err := os.WriteFile(filepath.Join(root, "proj/.claude/swarm/config"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return fx
}

// waitPrTestReapBound is how long a test's cleanup waits for a killed wait-pr and its group to be gone.
const waitPrTestReapBound = 10 * time.Second

// waitPrTestProc is a started wait-pr: its one cmd.Wait runs in a goroutine and ends done with its error.
type waitPrTestProc struct {
	*exec.Cmd
	done    chan struct{}
	waitErr error
}

// waitPrTestStart starts swarm.sh wait-pr [args] on the PR in a process group of its own, with extra
// in its environment. When the test ends it kills that group, then waits until the command is reaped and
// the group is empty, so nothing of it writes under the project while t.TempDir's removal runs.
func waitPrTestStart(t *testing.T, fx watchTestFx, extra []string, args ...string) (*waitPrTestProc, *bytes.Buffer) {
	t.Helper()
	cmd := exec.Command("bash", append(append([]string{watchTestSwarm(t), "wait-pr"}, args...), waitPrTestURL)...)
	var out bytes.Buffer
	cmd.Dir, cmd.Stdout, cmd.Stderr = fx.proj, &out, &out
	cmd.Env = watchTestEnv(fx, append([]string{"TMPDIR=" + fx.root + "/tmp"}, extra...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &waitPrTestProc{Cmd: cmd, done: make(chan struct{})}
	go func() { p.waitErr = cmd.Wait(); close(p.done) }()
	pid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		deadline := time.After(waitPrTestReapBound)
		select {
		case <-p.done:
		case <-deadline:
			t.Errorf("wait-pr (pid %d) was not reaped %v after its group was killed", pid, waitPrTestReapBound)
			return
		}
		for syscall.Kill(-pid, 0) == nil {
			select {
			case <-deadline:
				t.Errorf("wait-pr's process group %d still has a process %v after the kill", pid, waitPrTestReapBound)
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	})
	return p, &out
}

// waitPrTestWait waits up to bound for p, and gives its exit code and how long it ran from start.
func waitPrTestWait(t *testing.T, p *waitPrTestProc, out *bytes.Buffer, start time.Time, bound time.Duration) (int, time.Duration) {
	t.Helper()
	select {
	case <-p.done:
		err := p.waitErr
		took := time.Since(start)
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), took
		}
		if err != nil {
			t.Fatalf("wait-pr: %v; output:\n%s", err, out.String())
		}
		return 0, took
	case <-time.After(bound):
		t.Fatalf("swarm.sh wait-pr still runs after %v; output:\n%s", bound, out.String())
	}
	return 0, 0
}

// waitPrTestCalls is the gh calls the stub logged, but GraphQL's.
func waitPrTestCalls(t *testing.T, fx watchTestFx) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fx.root, "gh.log"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

// If the entry did not catch TERM, swarm.sh would end as Go's default ends it, with no 143; if it did not
// end the hung GraphQL read or the pause on it (its hosts under the catch's context, its Sleep under
// it), that process would outlive the wait; if a pass went on after it, gh.log would grow; and if the
// catch did not remove the temp folder, TMPDIR would keep it. Each TERM goes to swarm.sh's pid alone,
// which dispatch's exec made the binary's.
func TestWaitPrTermLeavesNothingRunning(t *testing.T) {
	for _, c := range []struct{ name, pidFile, hang string }{
		{"during a hung GraphQL read", "gh.pid", "hang"},
		{"during the pause between passes", "sleep.pid", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := waitPrTestSetup(t)
			if c.hang != "" {
				if err := os.WriteFile(filepath.Join(fx.root, c.hang), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd, out := waitPrTestStart(t, fx, []string{"SWARM_MERGE_POLL=60", "SWARM_WAIT_PR_RETRY=60"}, "--head", waitPrTestHead)
			child := watchTestPid(t, filepath.Join(fx.root, c.pidFile))
			t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
			before := waitPrTestCalls(t, fx)
			if err := syscall.Kill(cmd.Process.Pid, syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			code, _ := waitPrTestWait(t, cmd, out, time.Now(), 20*time.Second)
			if want := signalsExitBase + int(syscall.SIGTERM); code != want {
				t.Errorf("exit = %d, want %d; output:\n%s", code, want, out.String())
			}
			if !watchTestGone(child) {
				t.Errorf("%s's process %d still runs after the wait ended", c.pidFile, child)
			}
			if err := syscall.Kill(-cmd.Process.Pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("wait-pr's process group still has a process after it ended (kill -0: %v)", err)
			}
			if after := waitPrTestCalls(t, fx); after != before {
				t.Errorf("gh calls after the TERM:\n%s", strings.TrimPrefix(after, before))
			}
			if left, _ := filepath.Glob(filepath.Join(fx.root, "tmp", waitPrTmpPattern+"*")); len(left) != 0 {
				t.Errorf("temp files left after the TERM: %v", left)
			}
		})
	}
}

// A wait whose check-runs read waits on another wait's poll cache lock ends at its own --timeout,
// though the lock's wait runs up to SWARM_POLL_CACHE_SECONDS (19 s, under a 20 s poll): its check read
// is bounded by the time left. Wait a holds the lock, its read hung in the stub; wait b, with
// --timeout 3, exits 2 at its deadline, naming the read that did not return. If the bound did not
// reach the lock's wait (merge.Deps.Context), b would end 19 s on, past the 10 s this allows.
func TestWaitPrHeldLockEndsAtDeadline(t *testing.T) {
	fx := waitPrTestSetup(t)
	if err := os.WriteFile(filepath.Join(fx.root, "hold.a"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	slow := []string{"SWARM_MERGE_POLL=20", "SWARM_WAIT_PR_RETRY=20"}
	// The held gh runs in a process group of its own (the gh adapter's), under the gh shim, which
	// logs to .swarm/gh-calls.tsv once the stub it runs ends. Killing only the stub lets the shim write
	// while t.TempDir's removal runs, and killing it before wait a is dead lets a go on as well. Cleanups
	// run last first, so this one, registered before wait a's, kills the whole group once a is reaped.
	held := 0
	t.Cleanup(func() {
		if held == 0 {
			return
		}
		pgid, err := syscall.Getpgid(held)
		if err != nil {
			return
		}
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		for until := time.Now().Add(waitPrTestReapBound); syscall.Kill(-pgid, 0) == nil; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(until) {
				t.Errorf("the held gh's process group %d still has a process %v after the kill", pgid, waitPrTestReapBound)
				return
			}
		}
	})
	_, aout := waitPrTestStart(t, fx, append([]string{"WAITER=a"}, slow...), "--head", waitPrTestHead)
	held = watchTestPid(t, filepath.Join(fx.root, "held"))
	locks, _ := filepath.Glob(filepath.Join(fx.proj, ".swarm/poll-cache/*.lock"))
	if len(locks) == 0 {
		t.Fatalf("wait a holds no poll cache lock; its output:\n%s", aout.String())
	}
	start := time.Now()
	b, bout := waitPrTestStart(t, fx, append([]string{"WAITER=b"}, slow...), "--timeout", "3", "--head", waitPrTestHead)
	code, took := waitPrTestWait(t, b, bout, start, 30*time.Second)
	if code != waitPrEnd || !strings.Contains(bout.String(), "swarm: wait-pr: timed out after") {
		t.Errorf("wait b: exit %d, want %d timed out; output:\n%s", code, waitPrEnd, bout.String())
	}
	if took < 2*time.Second || took > 10*time.Second {
		t.Errorf("wait b ended %v after it started; want its 3 s deadline", took)
	}
}

// waitPrTestEnvOff unsets each of names for the test, restoring it after.
func waitPrTestEnvOff(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		t.Setenv(n, "")
		if err := os.Unsetenv(n); err != nil {
			t.Fatal(err)
		}
	}
}

// The check read's poll cache runs in process, through ghEnvPollGetenv's overlay, with no poll cache
// variable in the process's environment: a second wait's read takes the first's entries and asks gh
// nothing, writing their age to its own age note. WAIT_PR_FRESH makes the share 0, and a read with the
// share 0 asks gh again. If the overlay were not passed, the second read would ask gh; if its age file
// were not named, no note would be written.
func TestWaitPrCacheThroughOverlay(t *testing.T) {
	fx := waitPrTestSetup(t)
	if err := os.WriteFile(filepath.Join(fx.root, "green"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fx.root+"/bin:"+os.Getenv("PATH"))
	t.Setenv("WATCH_TEST_ROOT", fx.root)
	waitPrTestEnvOff(t, ghEnvPollCache, ghEnvPollSeconds, ghEnvPollAge, waitPrFresh, "SWARM_GH_ETAG", "SWARM_GH_RATE")
	a := waitpr.Args{URL: waitPrTestURL, Repo: "o/r", N: "7", Want: waitPrTestHead, Limit: 60, Poll: 20, Retry: 20, Grace: 300, Cap: 120}
	share := waitpr.LoopShare(waitPrLoopArgs(a, os.Getenv))
	if share != 19 {
		t.Fatalf("share = %d, want 19", share)
	}
	read := func(share int) (waitpr.LoopChecks, string) {
		var out, errs bytes.Buffer
		c := &call{stdout: &out, stderr: &errs, store: store.Files{}, frame: frame{project: fx.proj}, ctx: context.Background()}
		tmp := t.TempDir()
		got := waitPrNew(c, a, tmp, os.Getenv).checksRead(context.Background(), 30, waitpr.LoopChecksArgs{Head: waitPrTestHead, Share: share})
		note, _ := os.ReadFile(filepath.Join(tmp, waitPrAge))
		return got, string(note)
	}
	reads := func() int { return strings.Count(waitPrTestCalls(t, fx), "check-runs") }

	began := time.Now()
	first, _ := read(share)
	if first.RC != 0 || reads() != 1 {
		t.Fatalf("first read: %+v, %d check-runs reads; want green from one read", first, reads())
	}
	second, note := read(share)
	passed := int(math.Ceil(time.Since(began).Seconds()))
	if second.RC != 0 || reads() != 1 {
		t.Errorf("second read: %+v, %d check-runs reads; want green from the first's entry", second, reads())
	}
	// The age is in whole seconds, so a slow machine can make it more than 0.
	if age, err := strconv.Atoi(strings.TrimSuffix(note, "\n")); err != nil || !strings.HasSuffix(note, "\n") || age < 0 || age > passed {
		t.Errorf("second read's age note = %q, want a whole number of seconds from 0 to %d", note, passed)
	}
	if os.Getenv(ghEnvPollCache) != "" || os.Getenv(ghEnvPollSeconds) != "" {
		t.Errorf("the overlay set the process's environment")
	}

	t.Setenv(waitPrFresh, "1")
	off := waitpr.LoopShare(waitPrLoopArgs(a, os.Getenv))
	if off != 0 {
		t.Fatalf("share under WAIT_PR_FRESH = %d, want 0", off)
	}
	fresh, note := read(off)
	if fresh.RC != 0 || reads() != 2 {
		t.Errorf("read under WAIT_PR_FRESH: %+v, %d check-runs reads; want green from a read of its own", fresh, reads())
	}
	if note != "" {
		t.Errorf("read under WAIT_PR_FRESH wrote an age note %q", note)
	}
}
