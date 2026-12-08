package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/goalentry"
)

// goalEntryArgs is how many arguments _goal-entry takes: <agents log> <name> <projects> <since>
// <goal file>.
const goalEntryArgs = 5

func init() {
	// bash's goal_entry (bin/lib/build.sh) runs it in place of bin/lib/goal_entry.py.
	register("_goal-entry", entry{needsFrame: true, run: goalEntry})
}

// goalEntry is the _goal-entry entry, which bash's goal_entry runs as `binary_run _goal-entry
// <agents log> <name> <projects> <since> <goal file>`, the goal file "" for none. It prints
// goalentry.Entry's kind on one line (set, continuing, met, pasted, `refused: <reason>`, or an empty
// line for none) and exits 0. It reads agents.tsv, the goal file and the session log through the
// store and writes nothing. A goal file or log it cannot read, a since that is no number, or a log
// line it cannot read as goal_entry.py could ends it on stderr with exit 1 and nothing on stdout, where
// the Python raised. With any other number of arguments it exits exitUsage with one line.
func goalEntry(c *call) int {
	if len(c.args) != goalEntryArgs {
		return c.die(exitUsage, "_goal-entry takes <agents log> <name> <projects> <since> <goal file>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	kind, err := goalentry.Entry(c.store, goalentry.Goal{
		AgentsLog: c.args[0], Name: c.args[1], Projects: c.args[2], Since: c.args[3],
		GoalFile: c.args[4], // outcome-scan: ok _goal-entry's command line, no file's columns
	})
	if err != nil {
		return c.die(1, "_goal-entry: "+err.Error())
	}
	// A stdout that fails to take the line leaves bash an empty answer, which send_goal reads as no
	// entry yet, as it read a failed python3.
	_, _ = c.stdout.Write([]byte(kind + "\n"))
	return 0
}
