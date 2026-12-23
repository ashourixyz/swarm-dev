package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/startenv"
)

const (
	// cleanEnvUsage starts the line a run with the wrong arguments dies with.
	cleanEnvUsage = "_clean-env takes <pid> <pane> <name> <names> [keep|try]"
	// cleanEnvShellVar overrides the agent's shell, startenv.DefaultShell, for tests: bash's AGENT_SHELL
	// reads it too, for resume_file.
	cleanEnvShellVar = "SWARM_AGENT_SHELL"
)

// cleanEnvPid is swarm.sh's pid, as bash's $$ prints it.
var cleanEnvPid = regexp.MustCompile(`^[1-9][0-9]*$`)

func init() {
	// bash's clean_env (bin/lib/agents.sh) runs it for start_agent and upgrade_one; restart (restart.go)
	// runs it in process.
	register("_clean-env", entry{needsFrame: true, run: func(c *call) int {
		return cleanEnvCmd(c, startenv.Deps{Store: c.store, Shells: herdr.Runner{}, Panes: herdr.Runner{}, Nap: cleanEnvNap}, os.Environ())
	}})
}

// cleanEnvCmd is the _clean-env entry, which bash's clean_env runs as `binary_run _clean-env <pid>
// <pane> <name> <names> [keep|try]`: startenv.CleanEnv for the frame's project, under signalsJobQuit,
// with environ as swarm.sh's environment and cleanEnvShell's shell as the agent's. It exits 0 once the
// pane's shell took the environment. In try mode, a shell that did not take it prints the reason on
// stdout and exits 0, so its caller decides; otherwise any failure dies with exit 1. An argument it
// cannot take (a pid that is not a number, a name that is not one path element, a mode other than
// keep, try or empty, or another number of arguments) dies with exitUsage before anything is made.
func cleanEnvCmd(c *call, d startenv.Deps, environ []string) int {
	if n := len(c.args); n != 4 && n != 5 {
		return c.die(exitUsage, cleanEnvUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	s := startenv.Start{Pid: c.args[0], Pane: c.args[1], Name: c.args[2], Names: c.args[3], Project: c.frame.project, Env: environ}
	if len(c.args) == 5 {
		s.Mode = c.args[4] // outcome-scan: ok the entry's arguments; this line reads no file's columns
	}
	switch {
	case !cleanEnvPid.MatchString(s.Pid):
		return c.die(exitUsage, cleanEnvUsage+": the pid "+strconv.Quote(s.Pid)+" is not a number")
	case s.Name == "" || s.Name == "." || s.Name == ".." || strings.ContainsRune(s.Name, '/'):
		return c.die(exitUsage, cleanEnvUsage+": the name "+strconv.Quote(s.Name)+" is not one path element")
	case !slices.Contains([]string{startenv.Close, startenv.Keep, startenv.Try}, s.Mode):
		return c.die(exitUsage, cleanEnvUsage+": the mode "+strconv.Quote(s.Mode)+" is neither keep nor try")
	}
	s.Shell = cleanEnvShell(environ)
	signalsJobQuit()
	reason, err := startenv.CleanEnv(d, s)
	if err != nil {
		return c.die(1, err.Error())
	}
	if reason != "" {
		if _, err := fmt.Fprintln(c.stdout, reason); err != nil {
			return 1
		}
	}
	return 0
}

// cleanEnvShell is cleanEnvShellVar in environ, or startenv.DefaultShell when it is unset or empty,
// as bash's AGENT_SHELL reads it.
func cleanEnvShell(environ []string) string {
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, cleanEnvShellVar+"="); ok {
			if v == "" {
				break
			}
			return v
		}
	}
	return startenv.DefaultShell
}

// cleanEnvNap is bash's nap: clock.Nap's scaled sleep. Its error, for a scale clock cannot read, is
// dropped: bin/swarm.sh refuses such a scale before it runs any command.
func cleanEnvNap(seconds float64) { _ = clock.Nap(seconds) }
