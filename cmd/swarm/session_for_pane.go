package main

import (
	"io"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/panes"
)

// sessionForPaneArgs is how many arguments _session-for-pane takes: <pane>.
const sessionForPaneArgs = 1

// sessionForPaneBound is how long herdr's agent list may take before herdr is killed and the pane read
// as having no session. bash's read had no bound.
const sessionForPaneBound = 10 * time.Second

// sessionForPaneLister is the one herdr call _session-for-pane makes, so a test can answer it.
type sessionForPaneLister interface {
	Agents(bound time.Duration) ([]byte, error)
}

func init() {
	// bash's session_for_pane (bin/lib/agents.sh) runs it in place of its herdr agent list and json
	// read. It is an entry of its own, not a _reader form, and not read-only: only binary_run runs it.
	register("_session-for-pane", entry{run: func(c *call) int { return sessionForPaneCmd(c, herdr.Runner{}) }})
}

// sessionForPaneCmd is the _session-for-pane entry, which session_for_pane runs as
// `binary_run _session-for-pane <pane>`. It reads herdr's agent list within sessionForPaneBound and
// prints panes.SessionForPane's id for <pane> on one line. It prints nothing and exits 0 when herdr
// fails or the bound cuts it off, when the list cannot be read, or when no agent there has a session,
// as bash's `|| true` did. It exits 1 when stdout fails. With any other number of arguments it exits
// exitUsage with one line and runs no herdr. It writes no file.
func sessionForPaneCmd(c *call, lister sessionForPaneLister) int {
	if len(c.args) != sessionForPaneArgs {
		return c.die(exitUsage, "_session-for-pane takes <pane>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	list, err := lister.Agents(sessionForPaneBound)
	if err != nil {
		return 0
	}
	id, found, err := panes.SessionForPane(list, c.args[0])
	if err != nil || !found {
		return 0
	}
	if _, err := io.WriteString(c.stdout, id+"\n"); err != nil {
		return 1
	}
	return 0
}
