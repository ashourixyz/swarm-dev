package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/startretry"
)

func init() {
	// bash's start_unclear (bin/lib/build.sh) runs it, for start_retryable; review-agent's StartFailed calls startretry.Unclear in process.
	register("_start-unclear", entry{run: startUnclearCmd})
}

// startUnclearCmd is the _start-unclear entry, which start_unclear runs as `binary_run _start-unclear
// <err>`: it exits 0 when startretry.Unclear takes <err> as a brief that may have gone out, 1 when not,
// printing nothing, and exitUsage with one line for any other number of arguments.
func startUnclearCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_start-unclear takes <err>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if startretry.Unclear(c.args[0]) {
		return 0
	}
	return 1
}
