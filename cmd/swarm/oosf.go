package main

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/findingsopen"
)

// oosfUsage names _out-of-scope-findings' arguments in its usage line.
const oosfUsage = "_out-of-scope-findings takes <findings> [<day>]"

// How many arguments _out-of-scope-findings takes: <findings>, then <day> or none.
const (
	oosfMinArgs = 1
	oosfMaxArgs = 2
)

// oosfFailed is _out-of-scope-findings' exit code for a day that is not YYYY-MM-DD, as bash's die,
// and for a list it cannot write.
const oosfFailed = 1

func init() {
	// Nothing runs it yet: the retro port moves bash's two callers of out_of_scope_findings (next's
	// idle lines and retro_report) to it. It writes nothing, so it is not a read-only command either.
	register("_out-of-scope-findings", entry{needsFrame: true, run: oosfEntry})
}

// oosfEntry is the _out-of-scope-findings entry, `_out-of-scope-findings <findings> [<day>]`. It
// prints findingsopen.Open over <findings> (findings.tsv's path) and the frame's board from <day>
// on, one line each: the findings declined as out-of-scope or deferred that no later row or story
// has picked up. With no day, or an empty one, it counts from findingsopen.IdleFindingDays ago on
// the real clock. It runs git from PATH and writes no file. A day that is not YYYY-MM-DD exits
// oosfFailed with bash's line, and any other number of arguments exits exitUsage.
func oosfEntry(c *call) int {
	if len(c.args) < oosfMinArgs || len(c.args) > oosfMaxArgs {
		return c.die(exitUsage, oosfUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	since := ""
	if len(c.args) == oosfMaxArgs {
		since = c.args[1]
	}
	lines, err := findingsopen.Open(c.store, git.Repo{}, c.args[0], c.frame.board, since)
	if err != nil {
		return c.die(oosfFailed, err.Error())
	}
	var out strings.Builder
	for _, l := range lines {
		out.WriteString(l + "\n")
	}
	if _, err := c.stdout.Write([]byte(out.String())); err != nil {
		return c.die(oosfFailed, "cannot write the out-of-scope findings: "+err.Error())
	}
	return 0
}
