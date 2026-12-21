package main

// The _conductor and _conduct-epic entries: bash's conductor_name and conduct_epic (bin/lib/build.sh),
// through internal/conductor's Name and Epic.

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/conductor"
)

func init() {
	register("_conductor", entry{needsFrame: true, run: conductorCmd})
	register("_conduct-epic", entry{needsFrame: true, run: conductorEpicCmd})
}

// conductorCmd is `_conductor <epic>|backlog`: conductor.Name of it and a newline, exit 0. A missing,
// empty or extra argument exits exitUsage with one line, as does a stdout that fails.
func conductorCmd(c *call) int {
	return conductorPrint(c, "_conductor takes <epic>|backlog", func(arg string) string {
		return conductor.Name(c.frame.project, arg)
	})
}

// conductorEpicCmd is `_conduct-epic <name>`: conductorEpic of it and a newline, exit 0. Its argument
// and stdout are checked as conductorCmd's.
func conductorEpicCmd(c *call) int {
	return conductorPrint(c, "_conduct-epic takes <name>", func(arg string) string { return conductorEpic(c, arg) })
}

// conductorEpic is conduct_epic <name> in this process: the epic a conductor's agent name, maybe cut,
// is for, read from this project's briefs and board.
func conductorEpic(c *call, name string) string {
	return conductor.Epic(c.store, c.frame.project, c.frame.board, name)
}

// conductorPrint runs a one-argument entry's rule on its argument and prints what it gives on a line.
func conductorPrint(c *call, usage string, rule func(string) string) int {
	if len(c.args) != 1 || c.args[0] == "" {
		return c.die(exitUsage, usage+", one and not empty, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if _, err := io.WriteString(c.stdout, rule(c.args[0])+"\n"); err != nil {
		return c.die(exitUsage, usage+": cannot write: "+err.Error())
	}
	return 0
}
