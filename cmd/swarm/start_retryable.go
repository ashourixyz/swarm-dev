package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/startretry"
)

func init() {
	// bash's start_retryable (bin/lib/build.sh) runs it; review-agent's StartFailed calls startretry.Retryable in process.
	register("_start-retryable", entry{run: startRetryableCmd})
}

// startRetryableCmd is the _start-retryable entry, which start_retryable runs as `binary_run
// _start-retryable <err> [state]`: when startretry.Retryable takes <err> as a start that ran nothing, it
// prints the class on a line and exits 0, else it prints nothing and exits 1. An empty <state> is none
// given. Any other number of arguments exits exitUsage with one line.
func startRetryableCmd(c *call) int {
	if len(c.args) < 1 || len(c.args) > 2 {
		return c.die(exitUsage, "_start-retryable takes <err> [state], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	state := ""
	if len(c.args) == 2 {
		state = c.args[1]
	}
	class, ok := startretry.Retryable(c.args[0], state)
	if !ok {
		return 1
	}
	_, _ = fmt.Fprintln(c.stdout, class)
	return 0
}
