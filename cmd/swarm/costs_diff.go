package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/costsdiff"
)

// costsDiffFailed is _costs-diff's exit code for a diff it cannot read or a path it cannot print, so
// merge, whose set -e ends it there, never takes a failed read for a diff with no costs: line.
const costsDiffFailed = 1

func init() {
	// bash's costs_diff (bin/lib/board.sh) runs it, for merge's costs: hold on a --board or --lead PR.
	// It needs no frame: it reads nothing but its stdin.
	register("_costs-diff", entry{run: costsDiff})
}

// costsDiff is the _costs-diff entry, which bash runs as `binary_run _costs-diff` with a unified diff on
// stdin. It prints costsdiff.Path's path, the first file whose added or removed lines change a costs:
// line, and a newline, or nothing when no file does, and exits 0 either way. It writes no file. Given an
// argument it exits exitUsage, and when stdin or stdout fails costsDiffFailed, each with one line on
// stderr.
func costsDiff(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_costs-diff takes no argument, the diff on stdin, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	diff, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(costsDiffFailed, "_costs-diff cannot read the diff: "+err.Error())
	}
	p := costsdiff.Path(string(diff))
	if p == "" {
		return 0
	}
	if _, err := io.WriteString(c.stdout, p+"\n"); err != nil {
		return c.die(costsDiffFailed, "_costs-diff cannot print the path: "+err.Error())
	}
	return 0
}
