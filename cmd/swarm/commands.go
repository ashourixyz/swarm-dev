package main

import (
	"io"
	"slices"
	"strconv"
	"strings"
)

// commandsWriteFailed is _commands' exit code when stdout cannot take the list.
const commandsWriteFailed = 1

func init() {
	// tests/swarm_commands.sh runs the binary itself for it, so there is no frame.
	register("_commands", entry{needsFrame: false, run: commandsRun})
}

// commandsRun is the _commands entry: it prints the name of each entry of the table but the fixtures,
// sorted by byte, one a line, and exits 0. A command that is still an arm of bin/swarm.sh's dispatch
// alone has no entry, so it is not in the list. A stdout that cannot take the list exits
// commandsWriteFailed, and any argument exits exitUsage, each with one line.
func commandsRun(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_commands takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	if _, err := io.WriteString(c.stdout, strings.Join(commandsNames(entries), "\n")+"\n"); err != nil {
		return c.die(commandsWriteFailed, "cannot write the commands: "+err.Error())
	}
	return 0
}

// commandsNames is the name of each entry of table that is no fixture, sorted.
func commandsNames(table map[string]entry) []string {
	var names []string
	for name, e := range table {
		if !e.fixture {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
