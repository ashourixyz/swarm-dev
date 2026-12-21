package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/startretry"
)

func init() {
	// bash's tab_pane (bin/lib/build.sh) runs it, with the frame's STATE_DIR; reviewagent's StartFailed
	// calls startretry.TabPane in process. herdr runs from PATH, its one pane list bounded by startretry.TabPaneWait.
	register("_tab-pane", entry{run: tabPaneCmd})
}

// tabPaneCmd is _tab-pane <tab> <pane-name>: startretry.TabPane's pane on one line, or nothing, and
// exit 0; 1 when stdout fails. Wrong arguments, or a frame with no STATE_DIR, die with exitUsage.
// Started from a background job (SIGINT ignored), it ignores SIGQUIT too (signalsJobQuit), so the herdr
// it starts holds both ignored, as bash's did.
func tabPaneCmd(c *call) int {
	signalsJobQuit()
	if len(c.args) != 2 {
		return c.die(exitUsage, "_tab-pane takes <tab> <pane-name>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "_tab-pane: "+err.Error())
	}
	pane := startretry.TabPane(c.store, herdr.Runner{}, state, c.args[0], c.args[1])
	if pane == "" {
		return 0
	}
	return agentnamesPrint(c, []string{pane})
}
