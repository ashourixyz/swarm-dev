// Command swarm is the Go port of bin/swarm.sh. It runs one entry of its table by dispatch name,
// inside the frame bin/swarm.sh hands it (frame.go), and hands a form still in bash back to swarm.sh
// (bridge.go). Each entry registers into the table from its own file (register, in frame.go), such
// as the helper entry _require-trusted (trusted.go), which bash runs in place of a Python helper.
// _declines (declines.go) is another, which bash runs in place of inline Python.
// wrapper-fixture and _wrapper-fixture, in frame.go, are for the wrapper's tests.
package main

import (
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/runtimes"
)

// exitUsage is the exit code of a run that does nothing: a name with no entry, or an entry that needs
// the frame run without it.
const exitUsage = 2

func main() {
	args := os.Args[1:]
	// Read before mainGhEnv sets it: one already set says another swarm.sh runs this one, such as the
	// upgrade a release's merge runs for each project with agents.
	nested := os.Getenv(agentenv.SwarmGhVia) != ""
	// Before readFrame, so the frame's copy of the environment holds what the run's children get.
	mainGhEnv(args)
	c := &call{
		stdin:  os.Stdin,
		stdout: os.Stdout,
		stderr: os.Stderr,
		frame:  readFrame(os.Environ()),
		store:  store.Files{},
	}
	if !nested && !leadRenameDropped(c.store) {
		leadRename(c, args, git.Repo{}, os.Exit)
	}
	os.Exit(run(entries, args, c))
}

// run runs the entry of table that args[0] names, with the rest of args as its arguments, and returns
// its exit code. A name with no entry, and no name, print the usage and exit exitUsage.
// An entry that needs the frame when c has none fails with one
// line and exitUsage. A timed entry's run that exits 0 logs its run-times row (mainTimed).
func run(table map[string]entry, args []string, c *call) int {
	name := ""
	if len(args) > 0 {
		name, c.args = args[0], args[1:]
	}
	e, ok := table[name]
	if !ok {
		return usagePrint(c)
	}
	if e.needsFrame && c.frame.project == "" {
		return c.die(exitUsage, name+" needs the frame bin/swarm.sh sets up: run it through bin/swarm.sh")
	}
	if e.timed {
		return mainTimed(name, e, c)
	}
	return e.run(c)
}

// mainTimed runs e, the entry named name, and logs its row in the project's .swarm/run-times.tsv
// (internal/runtimes). It marks this process's environment first, so a status or next that anything
// under this run starts logs no row of its own; an agent's start drops the mark (internal/agentenv).
// A store that cannot read the load runs e with no row, as no timing ever fails a run.
func mainTimed(name string, e entry, c *call) int {
	nested := os.Getenv(agentenv.SwarmRunTimed) != ""
	_ = os.Setenv(agentenv.SwarmRunTimed, "1") // fails only for a name no system takes
	st, ok := c.store.(iface.LoadStore)
	if !ok {
		return e.run(c)
	}
	return runtimes.Run(name, c.frame.project, runtimes.Deps{Nested: nested, Store: st, Now: clock.Real},
		func() int { return e.run(c) })
}
