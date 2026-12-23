package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/herdrwait"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// herdrEventsArgs is how many arguments _herdr-events takes: <socket> <pane> <timeout-ms>.
const herdrEventsArgs = 3

// The exit codes of _herdr-events past a word: herdrEventsFailed, with the milliseconds left on
// stdout, when the stream failed, and herdrEventsTimedOut at the timeout.
const (
	herdrEventsFailed   = 2
	herdrEventsTimedOut = 3
)

func init() {
	// bash's herdr_events ran it; the wait (wait.go) now reads herdrwait.Wait in process, and the fixtures
	// run the entry.
	register("_herdr-events", entry{needsFrame: true, run: func(c *call) int {
		return herdrEventsCmd(c, herdr.Runner{})
	}})
}

// herdrEventsCmd is the _herdr-events entry, `_herdr-events <socket> <pane> <timeout-ms>`: it waits
// on herdr's event stream at <socket> for <pane>'s agent (herdrwait.Wait), the requests counting
// against the timeout. It prints idle, blocked, done or gone and exits 0; at the timeout it prints
// nothing and exits herdrEventsTimedOut. On any other failure (no socket, a refused request, the
// stream ended, a reply it cannot read) it prints the milliseconds left of <timeout-ms> and exits
// herdrEventsFailed, so the caller polls herdr agent wait for that long. It writes no file. A wrong
// number of arguments, or a timeout that is no whole number, fails with one line and exitUsage.
func herdrEventsCmd(c *call, runner iface.AgentRunner) int {
	if len(c.args) != herdrEventsArgs {
		return c.die(exitUsage, "_herdr-events takes <socket> <pane> <timeout-ms>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	ms, err := strconv.Atoi(c.args[2])
	if err != nil {
		return c.die(exitUsage, "_herdr-events: the timeout '"+c.args[2]+"' is not a whole number of milliseconds")
	}
	deadline := clock.Real().Add(time.Duration(ms) * time.Millisecond)
	word, err := herdrwait.Wait(runner, c.args[0], c.args[1], deadline)
	switch {
	case err != nil:
		// No stream to trust, so the caller polls for what is left. A stdout that fails to take the
		// number leaves the caller its own step length, which it polls for instead.
		_, _ = fmt.Fprintln(c.stdout, herdrwait.MillisLeft(deadline))
		return herdrEventsFailed
	case word == "":
		return herdrEventsTimedOut
	}
	// A stdout that fails to take the word leaves the caller no state, so it polls.
	_, _ = fmt.Fprintln(c.stdout, word)
	return 0
}
