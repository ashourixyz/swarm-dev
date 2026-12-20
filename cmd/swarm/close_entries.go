package main

// This file registers close and the forms of it bash still calls, each beside its marker under
// bin/ported/. The two that close an agent as `swarm.sh close` does get newClosePanes and
// newCloseBuilds (close_panes.go, close_build.go).

import "github.com/redscaresu/swarm-dev/internal/closeagent"

func init() {
	register(closeCommand, entry{needsFrame: true, run: func(c *call) int { return runClose(c, closeEntriesPanes(c), newCloseBuilds(c)) }})
	register(closeAgentName, entry{needsFrame: true, run: func(c *call) int { return runCloseAgent(c, closeEntriesPanes(c), newCloseBuilds(c)) }})
	register(closeCauseName, entry{needsFrame: true, run: runCloseCause})
	register(closeBuildName, entry{needsFrame: true, run: runClearBuild})
	register("_shut-agent", entry{needsFrame: true, run: runShutAgent})
	register("_close-pane", entry{needsFrame: true, run: runClosePane})
	register("_pane-closed", entry{needsFrame: true, run: runPaneClosed})
	register("_agent-fields", entry{needsFrame: true, run: runAgentFields})
	register("_archive", entry{needsFrame: true, run: runArchive})
	register("_has-records", entry{needsFrame: true, run: runHasRecords})
	register("_label-record", entry{needsFrame: true, run: runLabelRecord})
}

// closeEntriesPanes is newClosePanes over c, as runClose and runCloseAgent take it.
func closeEntriesPanes(c *call) closeOpener {
	return func(all bool) (closeagent.Panes, error) { return newClosePanes(c, all) }
}
