package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

func init() {
	// The differential run's flow runner fixtures run it (tests/diff_fixtures_flow_runner.sh). swarm.sh
	// flow runs sections.RunFlow in its own process (cmd/swarm/flow.go).
	register("_flow-sections", entry{needsFrame: true, run: flowSections})
}

// flowSections is the _flow-sections entry: `_flow-sections <since> <until> <epic> <agents> <events>
// <findings> <features> <roles> <projects> <archive> <lead> <own> [name...]` runs flow's Go sections
// through sections.RunFlow, as bin/lib/flow_report.py, the Python runner it replaced, ran them. The
// names are the ones given after the twelve context arguments, as given, or with none given, one for
// each marker under the plugin root's bin/sections/flow/, in name order; a name report is skipped.
// Each section gets the context arguments, the environment the entry was given, which holds the rest
// of the context and the file that hands gh's spent limit from one section to the next, this call's
// streams, gh from PATH, this call's store and git from PATH. It exits 1 when a section failed, else 0. Too few arguments, a
// frame with no plugin root, or markers it cannot list fail with one line.
func flowSections(c *call) int {
	keys := len(sections.FlowKeys)
	if len(c.args) < keys {
		return c.die(exitUsage, "_flow-sections takes <"+strings.Join(sections.FlowKeys, "> <")+"> [name...], and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	if c.frame.home == "" {
		return c.die(exitUsage, "_flow-sections: the frame names no plugin root (SWARMDEV_HOME), so there are no markers to read")
	}
	names, err := sections.FlowNames(c.store, c.frame.home, c.args[keys:])
	if err != nil {
		return c.die(1, "_flow-sections: cannot list flow's markers: "+err.Error())
	}
	return sections.RunFlow(names, sections.Input{Args: c.args[:keys], Getenv: os.Getenv,
		Stdout: c.stdout, Stderr: c.stderr, Host: gh.Host{}, Store: c.store, Repo: git.Repo{}})
}
