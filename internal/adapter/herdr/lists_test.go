package herdr

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// listsCases is each herdr list the runner reads: its name, the call and the arguments herdr must get.
var listsCases = []struct {
	name string
	call func(time.Duration) ([]byte, error)
	args string
}{
	{"Panes", Runner{}.Panes, "pane list"},
	{"Workspaces", Runner{}.Workspaces, "workspace list"},
	{"Tabs", Runner{}.Tabs, "tab list"},
}

// If a list ran herdr with the wrong arguments (another list's, or a workspace named on tab list), or
// gave stderr in place of stdout, the stub's echo would differ: a caller would parse the wrong list.
func TestListsGiveHerdrOutput(t *testing.T) {
	for _, c := range listsCases {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "herdr", `echo "args: $*"; echo '{"result":{}}'; echo noise >&2`)
			got, err := c.call(runBound)
			if want := "args: " + c.args + "\n{\"result\":{}}\n"; err != nil || string(got) != want {
				t.Errorf("%s() = %q, %v; want %q, nil", c.name, got, err, want)
			}
		})
	}
}

// If a list took a failed herdr as a good read, a caller would read a list herdr never finished; if
// it called the failure a cut, a caller would wait and retry a herdr that is down.
func TestListsFailOnFailedHerdr(t *testing.T) {
	for _, c := range listsCases {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "herdr", `echo '{"result":{}}'; exit 1`)
			_, err := c.call(runBound)
			if err == nil || errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("%s() on a herdr that exits 1 = %v; want an error that is no cut", c.name, err)
			}
		})
	}
}

// If a list ran herdr without its bound, a hung herdr would hang the caller; if it gave the cut as a
// plain failure, a caller could not tell a slow herdr from one that is down.
func TestListsCutAtBound(t *testing.T) {
	for _, c := range listsCases {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "herdr", "exec sleep "+sleepSecs)
			timed(t, c.name, func() {
				if got, err := c.call(cutBound); !errors.Is(err, context.DeadlineExceeded) || got != nil {
					t.Errorf("%s() on a herdr past its bound = %q, %v; want no output and a cut", c.name, got, err)
				}
			})
		})
	}
}

// listsChildAlive reports whether the process whose pid the file at path holds still runs, waiting up
// to startBound for the file and, when gone is true, for the process to end.
func listsChildAlive(t *testing.T, path string, gone bool) (int, bool) {
	t.Helper()
	deadline := time.Now().Add(startBound)
	pid := 0
	for pid == 0 && time.Now().Before(deadline) {
		b, _ := os.ReadFile(path)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		time.Sleep(pollEvery)
	}
	if pid == 0 {
		t.Fatalf("the stub's child never wrote its pid to %s", path)
	}
	for {
		alive := syscall.Kill(pid, 0) == nil
		if !alive || !gone || !time.Now().Before(deadline) {
			return pid, alive
		}
		time.Sleep(pollEvery)
	}
}

// listsReadPane is ReadPane in the lists' form, for the group kill it shares with them.
func listsReadPane(r Runner, bound time.Duration) ([]byte, error) {
	text, _, err := r.ReadPane("w1-2", bound)
	return []byte(text), err
}

// If a list or ReadPane under Group killed only herdr at its cut, a child herdr started (a wrapper's, a stub's
// sleep) would run on past the bound, as bash's within never let one: under Group the child must be
// gone, and with no Group it must still run, so the test tells the two apart.
func TestListsGroupKillsChildAtCut(t *testing.T) {
	for _, group := range []bool{true, false} {
		for _, c := range []struct {
			name string
			call func(Runner, time.Duration) ([]byte, error)
		}{{"Panes", Runner.Panes}, {"Workspaces", Runner.Workspaces}, {"Tabs", Runner.Tabs}, {"ReadPane", listsReadPane}} {
			t.Run(c.name+"/group="+strconv.FormatBool(group), func(t *testing.T) {
				pidFile := filepath.Join(t.TempDir(), "child.pid")
				stub(t, "herdr", "sleep "+sleepSecs+" & echo $! > '"+pidFile+"'; wait")
				if _, err := c.call(Runner{Group: group}, holdBound); !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("%s() past its bound = %v; want a cut", c.name, err)
				}
				pid, alive := listsChildAlive(t, pidFile, group)
				if !group {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
				if alive == group {
					t.Errorf("%s() with Group %v: herdr's child alive = %v after the cut", c.name, group, alive)
				}
			})
		}
	}
}

// listsReapSlack is how far past its cut and procsReapBound a run may return on a slow machine, well
// short of the stub's sleepSecs.
const listsReapSlack = 3 * time.Second

// listsCutRun runs herdr pane list through run under a context that ends after cutBound, as listsRun
// makes it, with prep applied to the command first. It gives the command, how long past the context's
// deadline run returned, and run's error. It skips the test when the machine was too slow to start
// herdr before its cut, as exec then starts nothing and there is no herdr to reap.
func listsCutRun(t *testing.T, prep func(*exec.Cmd)) (*exec.Cmd, time.Duration, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cutBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", "pane", "list")
	prep(cmd)
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill() // a no-op once Wait has reaped it, so it never hits a reused pid
		}
	})
	_, _, err := run(ctx, cmd)
	deadline, _ := ctx.Deadline()
	past := time.Since(deadline)
	if cmd.Process == nil {
		t.Skipf("herdr did not start before its %s cut (%v): nothing to reap", cutBound, err)
	}
	return cmd, past, err
}

// If run returned at its cut before herdr was reaped, exec's own goroutine could still be about to
// send the group kill, and a caller that exits at once (swarms does) would lose it: herdr and its
// child would run on, as fx_swarms_cut once caught. So right after run returns, with no wait or poll,
// herdr must be reaped.
func TestListsGroupCutReapsHerdr(t *testing.T) {
	stub(t, "herdr", "sleep "+sleepSecs+" & wait")
	cmd, _, err := listsCutRun(t, herdrGroupKill)
	if reaped := cmd.ProcessState != nil; !errors.Is(err, context.DeadlineExceeded) || !reaped {
		t.Errorf("run() at its cut = %v, herdr reaped = %v; want a cut and herdr reaped", err, reaped)
	}
}

// If run waited for herdr with no bound once its cut had passed, a herdr the kill cannot end (a
// cmd.Cancel that kills nothing) would hang every cut read past next's 30 s limit. So run must
// return within procsReapBound of the cut, and not before it, which shows the kill was ignored.
// Both are measured from the context's deadline, so a slow start of the test eats none of them.
func TestListsCutReapIsBounded(t *testing.T) {
	stub(t, "herdr", "exec sleep "+sleepSecs)
	_, past, err := listsCutRun(t, func(cmd *exec.Cmd) { cmd.Cancel = func() error { return nil } })
	if limit := procsReapBound + listsReapSlack; !errors.Is(err, context.DeadlineExceeded) || past > limit {
		t.Errorf("run() on a herdr that ignores the kill = %v, %s past its cut; want a cut within %s", err, past, limit)
	}
	if past < procsReapBound {
		t.Errorf("run() returned %s past its cut, before procsReapBound: the kill was not ignored", past)
	}
}
