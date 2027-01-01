// Command swarm is the Go port of bin/swarm.sh. It runs one entry of its table by dispatch name,
// inside a frame (frame.go) it builds (mainBuild) unless one was handed over, and runs another swarm.sh
// command as a process of its own through bridge.go. Each entry registers into the table from its
// own file (register, in frame.go), such as the helper entry _require-trusted (trusted.go), which bash
// runs in place of a Python helper.
// wrapper-fixture and _wrapper-fixture, in frame.go, are for the wrapper's tests.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/cmdevent"
	"github.com/redscaresu/swarm-dev/internal/events"
	framebuild "github.com/redscaresu/swarm-dev/internal/frame"
	"github.com/redscaresu/swarm-dev/internal/framefields"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/runtimes"
)

// exitUsage is the exit code of a run that does nothing, such as a name with no entry.
const exitUsage = 2

func main() {
	args := os.Args[1:]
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
	if code := mainFrame(entries, args, c); code != 0 {
		os.Exit(code)
	}
	// Read before mainGhEnv sets it: one already set says another swarm.sh runs this one, such as the
	// upgrade a release's merge runs for each project with agents. Its outer run says the last line (mainNotice).
	nested := os.Getenv(agentenv.SwarmGhVia) != ""
	mainGhEnv(args, c.frame)
	// Before the label and the log, as a project found from a subdirectory is that subdirectory, and a
	// refused init must write nothing there.
	if len(args) > 0 && args[0] == initEntry && c.frame.project != "" {
		if code := initCheck(c); code != 0 {
			os.Exit(code)
		}
	}
	c.label = func() {
		if !nested && !leadRenameDropped(c.store) {
			leadRename(c, args, git.Repo{}, os.Exit)
		}
	}
	code := run(entries, args, c)
	if !nested {
		mainNotice(c, code, gh.Host{})
	}
	os.Exit(code)
}

// mainSwitchedFile keeps the resets mainNotice last said, under the project.
const mainSwitchedFile = ".swarm/gh-switched"

// mainNotice ends the command swarm.sh dispatched, which exited with code, with ghrate.Notice's line on
// stderr, if it has one to say. A run in no project says none, and neither does one a signal stopped, which
// must end at once, or one a spent GraphQL budget stopped, whose own last line (waitGithubRun) must stay
// last. The line has no "swarm: " before it, as a
// parent takes a child's last such line for why it failed (bridgeTail.last).
func mainNotice(c *call, code int, host iface.CodeHost) {
	project := c.frame.project
	if !c.dispatched || project == "" || code > signalsExitBase || (code != 0 && c.spent != nil && c.spent.until != 0) {
		return
	}
	n := ghrate.Notice{Budgets: ghrate.File{Store: c.store, Path: filepath.Join(project, rateBackoffFile)}, Mark: waitGithubMark(c),
		Mode: ghrate.Mode(c.frame.setting(rateBackoffMode)), Said: filepath.Join(project, mainSwitchedFile)}
	if line := n.Line(context.Background(), host); line != "" {
		_, _ = fmt.Fprintln(c.stderr, line) // as in die, a stderr that takes no line stops nothing
	}
}

// mainFrame makes c's frame ready for the entry of table that args[0] names, and returns 0, or dies
// with one line and returns mainFrameExit's code. A command swarm.sh dispatched always gets a frame, and so
// is refused outside a project, a name with no entry included. Any other entry that needs no frame, such as
// each one a hook runs, keeps what the environment gave. With no project handed
// over, the frame is built here (mainBuild); a frame handed over is held to framebuild.Refuse's two
// checks, so it cannot name the checkout the tests run from.
func mainFrame(table map[string]entry, args []string, c *call) int {
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	if !c.dispatched && !table[name].needsFrame {
		return 0
	}
	var err error
	if c.frame.project == "" {
		err = mainBuild(name, c)
	} else {
		err = framebuild.Refuse(mainBuildIn(c), c.frame.project)
	}
	if err != nil {
		return c.die(mainFrameExit(name), err.Error())
	}
	return 0
}

// mainBuild gives c the frame bin/swarm.sh sets up for the entry name, built from the cwd, the
// environment and the plugin root in envHome, with the config's warnings on stderr. The error is die's
// message.
func mainBuild(name string, c *call) error {
	// Nothing a parent left of its own frame reaches this one.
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
// mainOneIsAnswer's.
func mainFrameExit(name string) int {
	if slices.Contains(mainOneIsAnswer, name) {
		return 2
	}
	return 1
}

// run runs the entry of table that args[0] names, with the rest of args as its arguments, and returns
// its exit code. A name with no entry, and no name, print the usage and exit exitUsage.
// c's frame is ready: main makes it first (mainFrame). A timed entry's run that exits 0 logs its
// run-times row (mainTimed). The command swarm.sh dispatched logs its events.tsv line (mainLogged),
// unless cmdevent.Logged says it gets none. The lead's workspace is labelled first (c.labelled), inside
// mainLogged for a command it runs, so a signal that stops the label is logged too.
func run(table map[string]entry, args []string, c *call) int {
	name := ""
	if len(args) > 0 {
		name, c.args = args[0], args[1:]
	}
	e, ok := table[name]
	if ok && !e.timed && c.dispatched && cmdevent.Logged(name, c.args, isReadOnly(c.store, c.frame.home, name), os.Environ()) {
		return mainLogged(name, e, c)
	}
	c.labelled()
	if !ok {
		return usagePrint(c)
	}
	if e.timed {
		return mainTimed(name, e, c)
	}
	return e.run(c)
}

// labelled runs the label main gave c, if any.
func (c *call) labelled() {
	if c.label != nil {
		c.label()
	}
}

// mainLogged runs e, the entry named name, after the label, under frameStop and appends its events.tsv
// line (internal/cmdevent): the outcome and fields the call kept once it ends, or interrupted as soon as a
// signal stops it. One that stops the label never starts e (frameStopRest). A close by herdr's cut of a name
// runs with the full name, and says so on stderr. One whose recorded names cannot be read dies here, and
// logs nothing.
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
	code := frameStop(func() int { c.labelled(); frameStopRest(); return e.run(c) }, func() { stopped = true; add(ev.Interrupted()) })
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
