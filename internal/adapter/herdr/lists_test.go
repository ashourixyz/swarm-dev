package herdr

import (
	"context"
	"errors"
	"os"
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

// If a list under Group killed only herdr at its cut, a child herdr started (a wrapper's, a stub's
// sleep) would run on past the bound, as bash's within never let one: under Group the child must be
// gone, and with no Group it must still run, so the test tells the two apart.
func TestListsGroupKillsChildAtCut(t *testing.T) {
	for _, group := range []bool{true, false} {
		for _, c := range []struct {
			name string
			call func(Runner, time.Duration) ([]byte, error)
		}{{"Panes", Runner.Panes}, {"Workspaces", Runner.Workspaces}, {"Tabs", Runner.Tabs}} {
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
