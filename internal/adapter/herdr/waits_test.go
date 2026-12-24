package herdr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// waitsCalls is each Waits method, its bound given, with the argv bash's wait passes herdr for it, and
// upgrade's two (upgrade_idle's wait and upgrade_one's ctrl+c pair).
var waitsCalls = []struct {
	name string
	call func(bound time.Duration) iface.HerdrCall
	argv []string
}{
	{"AgentWait", func(b time.Duration) iface.HerdrCall { return Runner{}.AgentWait("w1-2", 90000, b) }, []string{"agent", "wait", "w1-2", "--timeout", "90000"}},
	{"SendKeys", func(b time.Duration) iface.HerdrCall { return Runner{}.SendKeys("w1-2", "1 Enter", b) }, []string{"pane", "send-keys", "w1-2", "1 Enter"}},
	{"ProcessInfo", func(b time.Duration) iface.HerdrCall { return Runner{}.ProcessInfo("w1-2", b) }, []string{"pane", "process-info", "--pane", "w1-2"}},
	{"AgentWaitIdle", func(b time.Duration) iface.HerdrCall { return Runner{}.AgentWaitIdle("w1-2", 90000, b) },
		[]string{"agent", "wait", "w1-2", "--until", "idle", "--until", "done", "--timeout", "90000"}},
	{"SendKeysEach", func(b time.Duration) iface.HerdrCall {
		return Runner{}.SendKeysEach("w1-2", []string{"ctrl+c", "ctrl+c"}, b)
	},
		[]string{"pane", "send-keys", "w1-2", "ctrl+c", "ctrl+c"}},
}

// If a method changed herdr's arguments, the stub's echo would differ, and herdr would wait on, type
// into or read the wrong pane. The stub prints each argument on a line of its own, so keys split into
// two arguments shows.
func TestWaitsArgv(t *testing.T) {
	for _, c := range waitsCalls {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "herdr", `printf '%s\n' "$@"`)
			got := c.call(runBound)
			want := strings.Join(c.argv, "\n") + "\n"
			if got.Err != nil || got.Exit != 0 || got.Stdout != want {
				t.Errorf("%s() = %+v; want stdout %q, exit 0", c.name, got, want)
			}
		})
	}
}

// If AgentWait mixed stderr into stdout or dropped it, wait could not tell herdr's timeout from a
// failed wait (timed_out reads stderr for "timeout"); if it lost the exit, a failure would read as an
// answer.
func TestWaitsAgentWaitKeepsStreamsAndExit(t *testing.T) {
	stub(t, "herdr", `echo '{"result":{}}'; echo '{"error":"timeout"}' >&2; exit 3`)
	got := Runner{}.AgentWait("w1-2", 1000, runBound)
	if got.Stdout != "{\"result\":{}}\n" || got.Stderr != "{\"error\":\"timeout\"}\n" || got.Exit != 3 || got.Err == nil {
		t.Errorf("AgentWait() = %+v; want the result on stdout, the timeout on stderr, exit 3 and an error", got)
	}
}

// If a method ran herdr without its bound, a herdr that never answers would hang wait's pass, and the
// conductor or review agent waiting on it.
func TestWaitsCutAtBound(t *testing.T) {
	for _, c := range waitsCalls {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "herdr", "echo early; echo early >&2; exec sleep "+sleepSecs)
			timed(t, c.name, func() {
				got := c.call(cutBound)
				if got.Stdout != "" || got.Stderr != "" || got.Exit != -1 || !errors.Is(got.Err, context.DeadlineExceeded) {
					t.Errorf("%s() past its bound = %+v; want nothing, exit -1 and an error that says it was cut", c.name, got)
				}
			})
		})
	}
}

// If a method ran herdr on a bound that is not positive, the caller's arithmetic gone wrong would
// read as herdr's own failure or cut; it is refused, and herdr never starts.
func TestWaitsRefusesZeroBound(t *testing.T) {
	for _, c := range waitsCalls {
		t.Run(c.name, func(t *testing.T) {
			mark := filepath.Join(t.TempDir(), "started")
			stub(t, "herdr", "touch "+mark)
			got := c.call(0)
			if !errors.Is(got.Err, errWaitsBound) || got.Exit != -1 {
				t.Errorf("%s(0) = %+v; want the bound refused", c.name, got)
			}
			if _, err := os.Stat(mark); err == nil {
				t.Errorf("%s(0) started herdr", c.name)
			}
		})
	}
}
