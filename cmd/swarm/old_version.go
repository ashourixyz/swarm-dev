package main

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/oldversion"
)

// oldVersionArgs is how many arguments _old-version takes: <state> <events.tsv> <agents> <agents.tsv>
// <sessions>.
const oldVersionArgs = 5

// oldVersionIndent puts each line under status's Agents rows.
const oldVersionIndent = "  "

func init() {
	// status runs it in process (status_arms.go); the entry stays for a session of a version whose bash ran it.
	register("_old-version", entry{needsFrame: true, run: oldVersion})
}

// oldVersion is the _old-version entry,
// `_old-version <state> <events.tsv> <agents> <agents.tsv> <sessions>`. <agents> is
// herdr's agent list and <sessions> the text of `claude agents --json`, as status read them, "" for
// a failed read. It prints oldversion.Lines over the frame's plugin root and versions folder, each indented under the
// Agents rows, and exits 0; with none it prints nothing. It writes nothing. When Lines fails it prints
// `old version: not checked, <why>` in their place and exits 1, so status still says the check did
// not run. With any other number of arguments it exits exitUsage with one line.
func oldVersion(c *call) int {
	if len(c.args) != oldVersionArgs {
		return c.die(exitUsage, "_old-version takes <state> <events.tsv> <agents> <agents.tsv> <sessions>, "+
			"and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	var lines []string
	versions, err := c.frame.versionsDir()
	if err == nil {
		in := oldversion.Input{State: c.args[0], Events: c.args[1], Versions: versions, Home: c.frame.home, Agents: c.args[2],
			Log: c.args[3], Claude: c.args[4]} // outcome-scan: ok args[4] is claude agents --json, no events.tsv row
		lines, err = oldversion.Lines(c.store, in)
	}
	rc := 0
	if err != nil {
		lines, rc = []string{"old version: not checked, " + err.Error()}, 1
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(oldVersionIndent + l + "\n")
	}
	// A stdout that fails to take the lines leaves status the same exit, which it does not read.
	_, _ = c.stdout.Write([]byte(b.String()))
	return rc
}
