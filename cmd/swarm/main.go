// Command swarm is the Go port of bin/swarm.sh. It runs one entry of its table by dispatch name,
// inside the frame bin/swarm.sh hands it (frame.go), and hands a form still in bash back to swarm.sh
// (bridge.go). Each entry registers into the table from its own file (register, in frame.go), such
// as the helper entry _require-trusted (trusted.go), which bash runs in place of a Python helper.
// _declines (declines.go) is another, which bash runs in place of inline Python.
// wrapper-fixture and _wrapper-fixture, in frame.go, are for the wrapper's tests.
package main

import (
	"fmt"
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/cmdevent"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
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
	dispatched := os.Getenv(envDispatched) == "1"
	_ = os.Unsetenv(envDispatched) // nothing this run starts is the command: it fails only for a name no system takes
	c := &call{
		stdin:      os.Stdin,
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		frame:      readFrame(os.Environ()),
		store:      store.Files{},
		dispatched: dispatched,
	}
	// Before the label and the log, as a project found from a subdirectory is that subdirectory, and a
	// refused init must write nothing there.
	if len(args) > 0 && args[0] == initEntry && c.frame.project != "" {
		if code := initCheck(c); code != 0 {
			os.Exit(code)
		}
	}
	if !nested && !leadRenameDropped(c.store) {
		leadRename(c, args, git.Repo{}, os.Exit)
	}
	os.Exit(run(entries, args, c))
}

// run runs the entry of table that args[0] names, with the rest of args as its arguments, and returns
// its exit code. A name with no entry, and no name, print the usage and exit exitUsage.
// An entry that needs the frame when c has none fails with one
// line and exitUsage. A timed entry's run that exits 0 logs its run-times row (mainTimed). The command
// swarm.sh dispatched logs its events.tsv line (mainLogged), unless cmdevent.Logged says it gets none.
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
	if c.dispatched && cmdevent.Logged(name, c.args, isReadOnly(c.store, c.frame.home, name), os.Environ()) {
		return mainLogged(name, e, c)
	}
	return e.run(c)
}

// mainLogged runs e, the entry named name, under frameStop and appends its events.tsv line (internal/
// cmdevent): the outcome and fields the call kept once it ends, or interrupted as soon as a signal stops
// it. A close by herdr's cut of a name runs with the full name, and says so on stderr. One whose
// recorded names cannot be read dies here, and logs nothing.
func mainLogged(name string, e entry, c *call) int {
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	add := func(l cmdevent.Line, kept ...string) { // as record_event: a line that cannot be written fails nothing
		_ = log.Append(clock.Real(), l.Command, l.Target, l.Outcome, append(l.Fields, kept...)...)
	}
	d := cmdevent.Deps{
		Items:  frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Events: c.frame.eventsLog, Now: clock.Real,
		Records: func() (closeagent.Records, error) { return closeCutRecords(c) },
	}
	ev, err := cmdevent.Start(d, name, c.args)
	if err != nil {
		return c.die(1, err.Error())
	}
	if name == closeCommand && len(c.args) > 0 && ev.Args[0] != c.args[0] {
		_, _ = fmt.Fprintf(c.stderr, closeCutMapped, c.args[0], ev.Args[0], ev.Args[0])
	}
	c.args, c.kept = ev.Args, &frameKept{}
	stopped := false
	code := frameStop(func() int { return e.run(c) }, func() { stopped = true; add(ev.Interrupted()) })
	if line, ok := ev.End(d, code, c.kept.die); ok && !stopped {
		add(line, c.kept.fields...)
	}
	return code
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
