// Command swarm is the Go port of bin/swarm.sh. It runs one entry of its table by dispatch name,
// inside the frame bin/swarm.sh hands it (frame.go) or, handed none, one it builds (mainBuild), and
// hands a form still in bash back to swarm.sh (bridge.go). Each entry registers into the table from its
// own file (register, in frame.go), such as the helper entry _require-trusted (trusted.go), which bash
// runs in place of a Python helper.
// _declines (declines.go) is another, which bash runs in place of inline Python.
// wrapper-fixture and _wrapper-fixture, in frame.go, are for the wrapper's tests.
package main

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	framebuild "github.com/redscaresu/swarm-dev/internal/frame"
	"github.com/redscaresu/swarm-dev/internal/framefields"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/runtimes"
)

// exitUsage is the exit code of a run that does nothing, such as a name with no entry.
const exitUsage = 2

func main() {
	args := os.Args[1:]
	c := &call{
		stdin:  os.Stdin,
		stdout: os.Stdout,
		stderr: os.Stderr,
		frame:  readFrame(os.Environ()),
		store:  store.Files{},
	}
	if code := mainFrame(entries, args, c); code != 0 {
		os.Exit(code)
	}
	// Read before mainGhEnv sets it: one already set says another swarm.sh runs this one, such as the
	// upgrade a release's merge runs for each project with agents.
	nested := os.Getenv(agentenv.SwarmGhVia) != ""
	mainGhEnv(args, c.frame)
	if !nested && !leadRenameDropped(c.store) {
		leadRename(c, args, git.Repo{}, os.Exit)
	}
	os.Exit(run(entries, args, c))
}

// mainFrame makes c's frame ready for the entry of table that args[0] names, and returns 0, or dies
// with bash's line and returns mainFrameExit's code. An entry that needs no frame, such as version and
// each one a hook runs, and a name with no entry, keep what the environment gave. With no project handed
// over, the frame is built here (mainBuild); a frame handed over is held to framebuild.Refuse's two
// checks, so it cannot name the checkout the tests run from.
func mainFrame(table map[string]entry, args []string, c *call) int {
	if len(args) == 0 || !table[args[0]].needsFrame {
		return 0
	}
	var err error
	if c.frame.project == "" {
		err = mainBuild(args[0], c)
	} else {
		err = framebuild.Refuse(mainBuildIn(c), c.frame.project)
	}
	if err != nil {
		return c.die(mainFrameExit(args[0]), err.Error())
	}
	return 0
}

// mainBuild gives c the frame bin/swarm.sh sets up for the entry name, built from the cwd, the
// environment and the plugin root in envHome, with load_config's warnings on stderr. The error is die's
// message.
func mainBuild(name string, c *call) error {
	// Nothing a parent left of its own frame reaches this one, its die file included.
	c.frame = c.frame.frameFill(nil)
	if c.frame.home == "" {
		return errors.New(envHome + " is not set, so the plugin's folder is not known: run " + name + " through bin/swarm.sh")
	}
	f, warnings, err := framebuild.Build(mainBuildIn(c))
	for _, w := range warnings {
		_, _ = fmt.Fprintln(c.stderr, w) // as in die, a stderr that takes no line stops nothing
	}
	if err != nil {
		return err
	}
	values, err := framefields.Fields(framefields.FieldsIn{Entry: name, Project: f.Project, Board: f.Board,
		ProjectIsGit: f.ProjectIsGit, Config: f.Config, Env: c.frame.env})
	if err != nil {
		return err
	}
	c.frame = c.frame.frameFill(values)
	return nil
}

// mainBuildIn is what the frame's rules read of this run.
func mainBuildIn(c *call) framebuild.BuildIn {
	cwd, err := c.store.RealPath(".")
	if err != nil {
		// The cwd is gone. The environment or a frame handed over may still name the project by its full
		// path; a path relative to this one resolves to nothing.
		cwd = "."
	}
	return framebuild.BuildIn{Cwd: cwd, Env: c.frame.env, Home: c.frame.home, Repo: git.Repo{}, Store: c.store}
}

// mainOneIsAnswer are the entries whose exit 1 is an answer: a red check for wait-pr, and dropped base
// lines for dropped-lines.
var mainOneIsAnswer = []string{"wait-pr", "dropped-lines"}

// mainFrameExit is the exit code when the entry name has no frame to run in: die's 1, and 2 for
// mainOneIsAnswer's, as their EXIT trap in bin/swarm.sh gives.
func mainFrameExit(name string) int {
	if slices.Contains(mainOneIsAnswer, name) {
		return 2
	}
	return 1
}

// run runs the entry of table that args[0] names, with the rest of args as its arguments, and returns
// its exit code. A name with no entry, and no name, print the usage and exit exitUsage.
// c's frame is ready: main makes it first (mainFrame). A timed entry's run that exits 0 logs its
// run-times row (mainTimed).
func run(table map[string]entry, args []string, c *call) int {
	name := ""
	if len(args) > 0 {
		name, c.args = args[0], args[1:]
	}
	e, ok := table[name]
	if !ok {
		return usagePrint(c)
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
