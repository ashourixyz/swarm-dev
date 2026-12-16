package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/nextpane"
)

// nextPaneUsage starts the line a run with the wrong arguments dies with.
const nextPaneUsage = "_next-pane takes <project> <state-dir> <lead-dir> <sep> <panes-per-tab> <pane-workspace> <tab> <cwd> [name]"

func init() {
	// bash's next_pane (bin/lib/agents.sh) runs it with no frame but the plugin root, handing over
	// PROJECT_DIR, STATE_DIR, LEAD_DIR, WORKSPACE_SEP, PANES_PER_TAB and PANE_WORKSPACE as arguments.
	register("_next-pane", entry{run: func(c *call) int { return nextPaneRun(c, herdr.Runner{}, git.Repo{}) }})
}

// nextPaneRun is _next-pane <project> <state-dir> <lead-dir> <sep> <panes-per-tab> <pane-workspace>
// <tab> <cwd> [name]: nextpane.NextPane's pane on stdout, and exit 0. The lead's start
// (nextpane.LeadStarts) and HERDR_WORKSPACE_ID come from the environment, as bash read them. With no
// pane it dies with 1 and the reason, as next_pane's die did. Started from a background job (SIGINT
// ignored), it ignores SIGQUIT too (signalsQuitLikeInt), so its herdr runs as bash's did. Wrong arguments die with exitUsage.
func nextPaneRun(c *call, h herdr.Runner, repo iface.Repo) int {
	signalsQuitLikeInt()
	if len(c.args) != 8 && len(c.args) != 9 {
		return c.die(exitUsage, fmt.Sprintf("%s, and was given %d arguments", nextPaneUsage, len(c.args)))
	}
	a := append(c.args, "")
	perTabArg := a[4] // outcome-scan: ok _next-pane's own <panes-per-tab> argument, read from no file
	perTab, err := strconv.Atoi(perTabArg)
	if err != nil || perTab < 1 {
		return c.die(exitUsage, "_next-pane: <panes-per-tab> must be a whole number above 0, not "+strconv.Quote(perTabArg))
	}
	r := nextpane.Request{Project: a[0], StateDir: a[1], LeadDir: a[2], Sep: a[3], PerTab: perTab,
		PaneWorkspace: a[5], HerdrWorkspace: os.Getenv("HERDR_WORKSPACE_ID"), Tab: a[6], Cwd: a[7], Name: a[8]}
	if r.PaneWorkspace == "" {
		r.Lead = nextpane.LeadStarts(repo, c.store, nextpane.LeadEnv{
			HerdrEnv: os.Getenv("HERDR_ENV"), Socket: os.Getenv("HERDR_SOCKET_PATH"), Home: c.frame.home, Cwd: os.Getenv("PWD"),
			Agent: os.Getenv("SWARM_AGENT"), GhCaller: os.Getenv("SWARM_GH_CALLER"), Project: os.Getenv("SWARM_PROJECT")})
	}
	d := nextpane.Deps{Store: c.store, Panes: h, Workspaces: h, Now: clock.Real, Sleep: clock.Sleep, Stderr: c.stderr}
	pane, err := nextpane.NextPane(d, r)
	if err != nil {
		return c.die(1, err.Error())
	}
	if _, err := fmt.Fprintln(c.stdout, pane); err != nil {
		return 1
	}
	return 0
}
