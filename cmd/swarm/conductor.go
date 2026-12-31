package main

// The _conductor entry: bash's conductor_name (bin/lib/build.sh), through internal/conductor's Name.

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/conductor"
)

func init() {
	register("_conductor", entry{needsFrame: true, run: conductorCmd})
}

// conductorCmd is `_conductor <epic>|backlog`: conductor.Name of it and a newline, exit 0. A missing,
// empty or extra argument exits exitUsage with one line, as does a stdout that fails.
func conductorCmd(c *call) int {
	const usage = "_conductor takes <epic>|backlog"
	if len(c.args) != 1 || c.args[0] == "" {
		return c.die(exitUsage, usage+", one and not empty, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if _, err := io.WriteString(c.stdout, conductor.Name(c.frame.project, c.args[0])+"\n"); err != nil {
		return c.die(exitUsage, usage+": cannot write: "+err.Error())
	}
	return 0
}

// conductorEpic is conduct_epic <name> in this process: the epic a conductor's agent name, maybe cut,
// is for, read from this project's briefs and board.
func conductorEpic(c *call, name string) string {
	return conductor.Epic(c.store, c.frame.project, c.frame.board, name)
}
