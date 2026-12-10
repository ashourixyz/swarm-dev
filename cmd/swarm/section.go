package main

import (
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

func init() {
	// flow and retro run their sections inside the binary (_flow-sections, _retro-sections), so no
	// runner starts it now: tests/diff_fixtures_flow_body.sh's flow_body runs one flow section alone
	// through it. It needs no frame.
	register("_section", entry{run: runSection})
}

// runSection is the _section entry: `_section <runner> <name> [args...]` runs runner's section name
// (internal/sections) with its name, the rest of the arguments, the environment the runner gave it,
// this call's streams, gh from PATH as its code host, this call's store and git from PATH, and exits
// with the section's code. With no runner or name, or a name the runner has no section for, it exits
// exitUsage with one line.
func runSection(c *call) int {
	if len(c.args) < 2 {
		return c.die(exitUsage, "_section takes <runner> <name> [args...]")
	}
	runner, name := c.args[0], c.args[1]
	s, ok := sections.Lookup(runner, name)
	if !ok {
		return c.die(exitUsage, sections.NoSection(runner, name))
	}
	return s.Run(sections.Input{Name: name, Args: c.args[2:], Getenv: os.Getenv, Stdout: c.stdout, Stderr: c.stderr,
		Host: gh.Host{}, Store: c.store, Repo: git.Repo{}})
}
