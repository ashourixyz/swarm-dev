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

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghenv"
)

// exitUsage is the exit code of a run that does nothing: a name with no entry, or an entry that needs
// the frame run without it.
const exitUsage = 2

func main() {
	// Before readFrame, so the frame's copy of the environment holds what the run's children get.
	if err := mainGhEnv(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "swarm: "+err.Error())
		os.Exit(1)
	}
	c := &call{
		stdin:  os.Stdin,
		stdout: os.Stdout,
		stderr: os.Stderr,
		frame:  readFrame(os.Environ()),
		store:  store.Files{},
	}
	os.Exit(run(entries, os.Args[1:], c))
}

// mainGhEnv sets the gh shim's and the workflow-file cache's variables (internal/ghenv) in this process,
// from the frame's home and project and the command args[0] names, so every gh, agent and nested swarm.sh
// the entry starts gets them. With no project in the frame it sets none.
func mainGhEnv(args []string) error {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	for name, value := range ghenv.Vars(os.Getenv(envHome), os.Getenv(envProject), command, os.LookupEnv) {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}

// run runs the entry of table that args[0] names, with the rest of args as its arguments, and returns
// its exit code. A name with no entry, and an entry that needs the frame when c has none, fail with one
// line and exitUsage.
func run(table map[string]entry, args []string, c *call) int {
	name := ""
	if len(args) > 0 {
		name, c.args = args[0], args[1:]
	}
	e, ok := table[name]
	if !ok {
		return c.die(exitUsage, "the binary has no command '"+name+"'")
	}
	if e.needsFrame && c.frame.project == "" {
		return c.die(exitUsage, name+" needs the frame bin/swarm.sh sets up: run it through bin/swarm.sh")
	}
	return e.run(c)
}
