package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// reconcileArmsStub is a bin/swarm.sh that records its arguments in brackets, says a line on stdout and
// two on stderr, and exits 3.
const reconcileArmsStub = `#!/usr/bin/env bash
printf '[%s]' "$@" > "$(dirname "$0")/record"
echo "said"
echo "an earlier line" >&2
echo "the last line" >&2
exit 3
`

// If the restack runs another arm, drops, reorders or joins an argument, changes the arm's exit code or
// loses what it prints, this goes red. The pull has no arm: pull_board_test.go tests it.
func TestReconcileArmsRunTheirArm(t *testing.T) {
	const whole = "an earlier line\nthe last line\n"
	for _, tc := range []struct {
		name, argv string
		run        func(c *call) int
	}{
		{"restack", "[_restack-children][p][https://u/1][https://u/2]", func(c *call) int {
			return reconcileArmsRestack(c, "p", []string{"https://u/1", "https://u/2"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := bridgeStub(t, reconcileArmsStub)
			var out, errs bytes.Buffer
			c := bridgeCall(home, &out)
			c.stderr = &errs
			if code := tc.run(c); code != 3 || out.String() != "said\n" || errs.String() != whole {
				t.Errorf("code %d, stdout %q, stderr %q; want 3, %q, %q", code, out.String(), errs.String(), "said\n", whole)
			}
			argv, err := os.ReadFile(filepath.Join(home, "bin", "record"))
			if err != nil || string(argv) != tc.argv {
				t.Errorf("the stub was given %s (%v), want %s", argv, err, tc.argv)
			}
		})
	}
}

// reconcileArmsWaiter is the waiter's swarm.sh: it writes its arguments, stdin, folder, project and pid,
// a line on stderr, then waits for a go file beside it, writes its parent's pid, and sends itself HUP, INT
// and QUIT, with a line after each it lives through.
const reconcileArmsWaiter = `#!/usr/bin/env bash
d="$(dirname "$0")"
printf '[%s]' "$@"; echo
printf 'stdin [%s] cwd [%s] project [%s]\n' "$(cat)" "$(pwd -P)" "${SWARM_PROJECT-unset}"
echo "on stderr" >&2
echo "pid $$"
until [[ -e "$d/go" ]]; do sleep 0.05; done
echo "parent $(ps -o ppid= -p $$ | tr -d ' ')"
for s in HUP INT QUIT; do kill -$s $$; echo "lived $s"; done
`

// reconcileArmsWaiterWait bounds each wait for the detached stub's lines, on a machine other builds load.
const reconcileArmsWaiterWait = 20 * time.Second

// reconcileArmsWaiterLog is file's text once it holds mark, or as it is when the wait has passed.
func reconcileArmsWaiterLog(file, mark string) string {
	var got []byte
	for until := time.Now().Add(reconcileArmsWaiterWait); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		if got, _ = os.ReadFile(file); strings.Contains(string(got), mark) {
			break
		}
	}
	return string(got)
}

// reconcileArmsCloseCall is a call in project proj whose frame has the close fields, over the swarm.sh
// script, and its stdout and stderr.
func reconcileArmsCloseCall(t *testing.T, proj, script string) (c *call, out, errs *bytes.Buffer) {
	t.Helper()
	out, errs = &bytes.Buffer{}, &bytes.Buffer{}
	c = bridgeCall(bridgeStub(t, script), out)
	c.stdin, c.stderr, c.store = strings.NewReader("the caller's stdin"), errs, store.Files{}
	c.frame.project = proj
	c.frame.env = map[string]string{frameEnvClosingDir: filepath.Join(proj, ".swarm", "closing"), frameEnvCloseIdleSeconds: "1200"}
	return c, out, errs
}

// If the waiter starts in this command's folder or not in the project's, reads this command's stdin, is
// given another pid, name or pane, writes anywhere but <name>.log, or leaves that log's old text; if
// <name>.pid holds a pid that is not its own; if it is this process's child or in its session, or HUP, INT
// or QUIT ends it, so what ends this command ends it too; or if its start runs python3, this goes red.
func TestReconcileArmsCloseIdleStartDetaches(t *testing.T) {
	proj, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	closing := filepath.Join(proj, ".swarm", "closing")
	if err := os.MkdirAll(closing, 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(closing, "review-a.log")
	if err := os.WriteFile(log, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "python3"), "#!/bin/sh\n: > '"+bin+"/python3-ran'\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	c, out, errs := reconcileArmsCloseCall(t, proj, reconcileArmsWaiter)

	code := reconcileArmsCloseIdleStart(c, "review-a", "w:1", 4321)
	const said = "review-a closes once this command has exited and its turn has ended; if that has not happened 1200s after this command exits, " +
		"it is left open, with a close-when-idle line in .swarm/events.tsv\n"
	if code != 0 || out.String() != said || errs.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q and nothing", code, out, errs, said)
	}
	kept, err := os.ReadFile(filepath.Join(closing, "review-a.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSuffix(string(kept), "\n"))
	if err != nil || pid <= 1 {
		t.Fatalf("the pid file holds %q; want the waiter's pid", kept)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

	want := fmt.Sprintf("[_close-when-idle][review-a][w:1][4321]\nstdin [] cwd [%s] project [%s]\non stderr\npid %d\n", proj, proj, pid)
	if got := reconcileArmsWaiterLog(log, "pid "); got != want {
		t.Errorf("the waiter's log holds %q; want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(bin, "python3-ran")); err == nil {
		t.Error("the start ran python3")
	}
	mine, err := bridgeSid(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if sid, err := bridgeSid(pid); err != nil || sid == mine {
		t.Errorf("the waiter's session is %d (%v); want one other than this process's, %d", sid, err, mine)
	}
	if err := os.WriteFile(filepath.Join(c.frame.home, "bin", "go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	rest := strings.TrimPrefix(reconcileArmsWaiterLog(log, "lived QUIT"), want)
	parent, lived, _ := strings.Cut(strings.TrimPrefix(rest, "parent "), "\n")
	if parent == strconv.Itoa(os.Getpid()) || lived != "lived HUP\nlived INT\nlived QUIT\n" {
		t.Errorf("the waiter then wrote %q; want a parent other than this process, %d, and to live through HUP, INT and QUIT", rest, os.Getpid())
	}
}

// A log that cannot be opened is said, and the start goes on, as bash's did: the line stands and the pid
// file holds the pid of a run that has ended.
func TestReconcileArmsCloseIdleStartLogUnopened(t *testing.T) {
	proj := t.TempDir()
	log := filepath.Join(proj, ".swarm", "closing", "conduct-e.log")
	if err := os.MkdirAll(log, 0o755); err != nil {
		t.Fatal(err)
	}
	c, out, errs := reconcileArmsCloseCall(t, proj, "#!/bin/sh\n: > \"$(dirname \"$0\")/ran\"\n")
	code := reconcileArmsCloseIdleStart(c, "conduct-e", "w:c", 4321)
	if code != 0 || !strings.HasPrefix(out.String(), "conduct-e closes once this command has exited, its turn has ended and the lead has collected it ") ||
		!strings.Contains(errs.String(), log) {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, conduct-e's line and why %s could not be opened", code, out, errs, log)
	}
	kept, err := os.ReadFile(filepath.Join(proj, ".swarm", "closing", "conduct-e.pid"))
	if pid, bad := strconv.Atoi(strings.TrimSpace(string(kept))); err != nil || bad != nil || pid <= 1 {
		t.Errorf("the pid file holds %q (%v); want a pid", kept, err)
	}
	if _, err := os.Stat(filepath.Join(c.frame.home, "bin", "ran")); err == nil {
		t.Error("swarm.sh ran with no log; want nothing run")
	}
}

// If a call whose context has ended starts a waiter, one whose frame lacks a close field starts one on an
// empty path or line, or one with no plugin root says a waiter closes the pane, this goes red.
func TestReconcileArmsCloseIdleStartNothing(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name string
		set  func(c *call)
		code int
		errs string
	}{
		{"ended", func(c *call) { c.ctx = ended }, bridgeCutExit, ""},
		{"no closing dir", func(c *call) { delete(c.frame.env, frameEnvClosingDir) }, exitUsage, frameEnvClosingDir + " is unset"},
		{"no idle seconds", func(c *call) { delete(c.frame.env, frameEnvCloseIdleSeconds) }, exitUsage, frameEnvCloseIdleSeconds + " is unset"},
		{"no home", func(c *call) { c.frame.home = "" }, 1, envHome},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			c, out, errs := reconcileArmsCloseCall(t, proj, "#!/bin/sh\n")
			tc.set(c)
			code := reconcileArmsCloseIdleStart(c, "review-a", "w:1", 4321)
			if code != tc.code || out.String() != "" || !strings.Contains(errs.String(), tc.errs) || (tc.errs == "") != (errs.String() == "") {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, nothing and %q", code, out, errs, tc.code, tc.errs)
			}
			if _, err := os.Stat(filepath.Join(proj, ".swarm", "closing", "review-a.pid")); err == nil {
				t.Error("a pid file is there; want no waiter started")
			}
		})
	}
}
