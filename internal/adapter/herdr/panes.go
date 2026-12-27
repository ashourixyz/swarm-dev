package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Panes = Runner{}

// panesWait is the bound on each herdr call that has no --timeout of its own: internal/nextpane's
// herdrWait, the 5 s bash's LEAD_AGENTS_HERDR_WAIT gave each such call through within. A var, so a test can shorten it.
var panesWait = 5 * time.Second

// TabCreate runs herdr tab create --workspace workspace --cwd cwd --label label --no-focus from PATH
// and gives the new tab's root pane, read from result.root_pane.pane_id in its stdout as next_pane's
// json reads it, or "" when herdr failed or that is not there. herdr is killed once panesWait passes.
func (r Runner) TabCreate(workspace, cwd, label string) (string, iface.HerdrCall) {
	call := panesRun(r, panesWait, "tab", "create", "--workspace", workspace, "--cwd", cwd, "--label", label, "--no-focus")
	var out struct {
		Result struct {
			RootPane struct {
				PaneID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if call.Err != nil || json.Unmarshal([]byte(call.Stdout), &out) != nil {
		return "", call
	}
	return out.Result.RootPane.PaneID, call
}

// PaneSplit runs herdr pane split pane --direction direction --cwd cwd --no-focus from PATH and gives
// the new pane, read from result.pane.pane_id in its stdout as next_pane's json reads it, or "" when
// herdr failed or that is not there. herdr is killed once panesWait passes.
func (r Runner) PaneSplit(pane, direction, cwd string) (string, iface.HerdrCall) {
	call := panesRun(r, panesWait, "pane", "split", pane, "--direction", direction, "--cwd", cwd, "--no-focus")
	var out struct {
		Result struct {
			Pane struct {
				PaneID string `json:"pane_id"`
			} `json:"pane"`
		} `json:"result"`
	}
	if call.Err != nil || json.Unmarshal([]byte(call.Stdout), &out) != nil {
		return "", call
	}
	return out.Result.Pane.PaneID, call
}

// PaneRename runs herdr pane rename pane name from PATH, killing herdr once panesWait passes.
func (r Runner) PaneRename(pane, name string) iface.HerdrCall {
	return panesRun(r, panesWait, "pane", "rename", pane, name)
}

// TabRename runs herdr tab rename tab label from PATH, killing herdr once r.PanesWait passes, or
// panesWait when that is not set.
func (r Runner) TabRename(tab, label string) iface.HerdrCall {
	bound := panesWait
	if r.PanesWait > 0 {
		bound = r.PanesWait
	}
	return panesRun(r, bound, "tab", "rename", tab, label)
}

// TabClose runs herdr tab close tab from PATH, killing herdr once panesWait passes.
func (r Runner) TabClose(tab string) iface.HerdrCall {
	return panesRun(r, panesWait, "tab", "close", tab)
}

// panesRun runs herdr with args from PATH, stdin closed, under r's parent and bound, and gives its
// stdout, stderr and exit apart. With r.Group, herdr runs in a process group of its own and the cut
// kills that whole group; Pgid and Grace act as herdrStop says. It returns once bound passes even when a child of herdr holds its output
// open; nothing is given then, and Err wraps context.DeadlineExceeded. A parent that ended first gives
// its own error.
func panesRun(r Runner, bound time.Duration, args ...string) iface.HerdrCall {
	parent := r.parent()
	ctx, cancel := context.WithTimeout(parent, bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", args...)
	herdrStop(r, cmd)
	out, errOut, err := run(ctx, cmd)
	call := iface.HerdrCall{Stdout: string(out), Stderr: string(errOut), Exit: -1, Err: err}
	var exit *exec.ExitError
	switch {
	case err == nil:
		call.Exit = 0
	case parent.Err() != nil:
		call.Err = parent.Err()
	case ctx.Err() != nil:
		call.Err = fmt.Errorf("herdr %s cut at its %s bound: %w", strings.Join(args, " "), bound, context.DeadlineExceeded)
	case errors.As(err, &exit):
		call.Exit = exit.ExitCode()
	}
	return call
}
