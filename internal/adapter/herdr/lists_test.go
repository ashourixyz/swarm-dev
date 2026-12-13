package herdr

import (
	"context"
	"errors"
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
