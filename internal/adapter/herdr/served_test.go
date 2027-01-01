package herdr

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Only a herdr that says no server runs, or that is not there, is ErrNoServer. If any other failure were, a
// herdr that hangs would read as no agent at work, and if none were, a machine with no server as one that
// cannot be read: this goes red.
func TestServedAgents(t *testing.T) {
	const none = `echo '{"id":"cli:agent:list","error":{"code":"server_not_running","message":"no herdr server is running"}}' >&2; exit 1`
	for _, c := range []struct {
		name, script string
		bound        time.Duration
		want         string
		noServer     bool
		fails        bool
	}{
		{name: "a list", script: `[ "$*" = "agent list" ] && echo '{"result":{"agents":[]}}'`, want: "{\"result\":{\"agents\":[]}}\n"},
		{name: "no server", script: none, noServer: true, fails: true},
		{name: "another failure", script: `echo '{"error":{"code":"protocol_mismatch"}}' >&2; exit 1`, fails: true},
		{name: "a hang", script: "exec sleep " + sleepSecs, bound: 300 * time.Millisecond, fails: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "herdr", c.script)
			if c.bound == 0 {
				c.bound = runBound
			}
			got, err := Runner{}.ServedAgents(c.bound)
			if string(got) != c.want || (err != nil) != c.fails || errors.Is(err, ErrNoServer) != c.noServer {
				t.Errorf("ServedAgents() = %q, %v; want %q, an error: %t, ErrNoServer: %t", got, err, c.want, c.fails, c.noServer)
			}
			if c.bound != runBound && !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("a cut gave %v, want one that wraps DeadlineExceeded", err)
			}
		})
	}
	t.Run("no herdr", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := (Runner{}).ServedAgents(runBound); !errors.Is(err, ErrNoServer) {
			t.Errorf("ServedAgents() with no herdr on PATH = %v, want ErrNoServer", err)
		}
	})
}
