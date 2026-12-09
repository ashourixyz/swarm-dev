package main

import (
	"io"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
)

// paneGoneArgs is how many arguments _pane-gone takes: <pane>.
const paneGoneArgs = 1

// paneGoneOpen is _pane-gone's exit code when the pane may still be open.
const paneGoneOpen = 1

// paneGoneBound is how long herdr's pane close may take before it is killed and the pane read as open.
const paneGoneBound = 10 * time.Second

// paneGoneCloser is the one herdr call _pane-gone makes, so a test can answer it.
type paneGoneCloser interface {
	PaneClose(pane string, bound time.Duration) (stdout, stderr string, err error)
}

func init() {
	// bash's close_pane (bin/lib/lifecycle.sh) runs it in place of its own herdr pane close.
	register("_pane-gone", entry{run: func(c *call) int { return paneGoneCmd(c, herdr.Runner{}) }})
}

// paneGoneCmd is the _pane-gone entry, which close_pane runs as `binary_run _pane-gone <pane>`. It
// closes <pane> through herdr within paneGoneBound and prints closepanes.PaneGone's answer on one line:
// closed, gone (herdr has no such pane) or open. It exits 0 for closed or gone, and paneGoneOpen for
// open, or when stdout fails. herdr's own reply is not printed. With any other number of arguments it
// exits exitUsage with one line and closes nothing. It writes no file.
func paneGoneCmd(c *call, closer paneGoneCloser) int {
	if len(c.args) != paneGoneArgs {
		return c.die(exitUsage, "_pane-gone takes <pane>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	pane := c.args[0]
	out, errOut, err := closer.PaneClose(pane, paneGoneBound)
	shut := closepanes.PaneGone(pane, closepanes.Reply{Out: out, Err: errOut, Failed: err != nil})
	if _, err := io.WriteString(c.stdout, string(shut)+"\n"); err != nil || shut == closepanes.Open {
		return paneGoneOpen
	}
	return 0
}
