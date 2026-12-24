package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// upgradeStartFixture is the child for startUpgradeWorker, as upgrade's run that starts its worker: it
// starts the worker of epic from the plugin root home, in log's folder, its output in log, and prints
// "pid <n>", then "int ignored <bool>", whether INT is ignored once the start has returned. A line on
// stdin then makes it print "alive" and exit 0.
func upgradeStartFixture(in *bufio.Scanner, say func(string), home, log, epic string) int {
	c := bridgeCall(home, io.Discard)
	c.store = store.Files{}
	pid, err := c.startUpgradeWorker(epic, log, filepath.Dir(log))
	if err != nil {
		say("error " + err.Error())
		return 1
	}
	say(fmt.Sprintf("pid %d", pid))
	say(fmt.Sprintf("int ignored %t", signal.Ignored(syscall.SIGINT)))
	if !in.Scan() {
		return 1
	}
	say("alive")
	return 0
}

// upgradeStartStub is the worker's swarm.sh: it writes each argument, SWARM_UPGRADE_WORKER and stdin,
// waits for a go file beside it, then sends itself HUP, QUIT and INT, writing a line after each it
// lives through. So only a worker that holds HUP and QUIT ignored and INT at its default, as the
// python3 start left them, writes the first two lines and not the third.
const upgradeStartStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
printf 'arg [%s]\n' "$@"
printf 'worker [%s] stdin [%s]\n' "${SWARM_UPGRADE_WORKER-unset}" "$(cat)"
printf 'cwd [%s]\n' "$(pwd -P)"
until [[ -e "$d/go" ]]; do sleep 0.05; done
kill -HUP $$; echo "lived HUP"
kill -QUIT $$; echo "lived QUIT"
kill -INT $$; echo "lived INT"
`

// upgradeStartWait bounds the wait for the worker to end once it may: a start goes through sh, then
// bash, on a machine other builds load.
const upgradeStartWait = 10 * time.Second

// upgradeStartPid reads the fixture's "pid <n>" line and gives n.
func upgradeStartPid(t *testing.T, c *child) int {
	t.Helper()
	select {
	case line, ok := <-c.lines:
		pid, err := strconv.Atoi(strings.TrimPrefix(line, "pid "))
		if !ok || !strings.HasPrefix(line, "pid ") || err != nil || pid <= 0 {
			t.Fatalf("the child printed %q, want its worker's pid: %s", line, c.state())
		}
		return pid
	case <-time.After(childWait):
		t.Fatalf("the child printed no pid in %s", childWait)
		return 0
	}
}

// If the worker's start leaves it in this session or in this process's folder, not the one it names,
// drops an argument or SWARM_UPGRADE_WORKER, gives it a stdin other than /dev/null, or empties its
// log, this goes red. So it does if the worker, started
// from a run with INT ignored, as a background job starts it, holds INT ignored (workerStartSignals
// catching no INT, or bridgeNohup's form in place of upgradeStartNohup), or HUP or QUIT at its
// default; and if the start leaves INT caught in the run, not ignored as it was.
func TestStartUpgradeWorker(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ epic, args string }{
		{"e1", "arg [upgrade]\narg [e1]\n"},
		{"", "arg [upgrade]\n"},
	} {
		t.Run("epic "+tc.epic, func(t *testing.T) {
			t.Parallel()
			home := bridgeStub(t, upgradeStartStub)
			log := filepath.Join(t.TempDir(), "upgrade-1.2.3.log")
			if err := os.WriteFile(log, []byte("old\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			c := startChildVia(t, append(slices.Clone(signalsLeadVia), "INT"), "upgrade-start", home, log, tc.epic)
			pid := upgradeStartPid(t, c)
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			if sid, err := bridgeSid(pid); err != nil || sid != pid {
				t.Errorf("the worker's session is %d, %v; want its own, %d", sid, err, pid)
			}
			c.expect("int ignored true")
			c.survive(syscall.SIGINT)
			if err := os.WriteFile(filepath.Join(home, "bin", "go"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			for until := time.Now().Add(upgradeStartWait); bridgeAlive(pid) && time.Now().Before(until); {
				time.Sleep(50 * time.Millisecond)
			}
			dir, err := filepath.EvalSymlinks(filepath.Dir(log))
			if err != nil {
				t.Fatal(err)
			}
			want := "old\n" + tc.args + "worker [1] stdin []\ncwd [" + dir + "]\nlived HUP\nlived QUIT\n"
			if got, err := os.ReadFile(log); err != nil || string(got) != want {
				t.Errorf("the log holds %q, %v; want %q", got, err, want)
			}
			c.next()
			c.expect("alive")
		})
	}
}
