package herdr

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ErrNoServer is ServedAgents' error when there is no herdr to ask: no server runs, or the machine has no
// herdr.
var ErrNoServer = errors.New("no herdr server runs")

// servedCode is the error code herdr 0.9 prints, on stderr with exit 1, when no server runs.
const servedCode = `"server_not_running"`

// ServedAgents is Agents for a caller outside any pane, where no server may run: that is ErrNoServer, and
// any other failure is not. herdr agent list starts no server.
func (r Runner) ServedAgents(bound time.Duration) ([]byte, error) {
	call := panesRun(r, bound, "agent", "list")
	switch {
	case call.Err == nil:
		return []byte(call.Stdout), nil
	case errors.Is(call.Err, exec.ErrNotFound), call.Exit > 0 && strings.Contains(call.Stderr, servedCode):
		return nil, ErrNoServer
	}
	return nil, fmt.Errorf("herdr agent list: %w", call.Err)
}
