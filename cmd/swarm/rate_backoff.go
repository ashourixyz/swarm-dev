package main

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

// rateBackoffFile is the budget file under the frame's project, bin/lib/merge.sh's GH_RATE.
const rateBackoffFile = ".swarm/gh-rate"

// rateBackoffDigitsMax is the most digits a said reset may have, as a reading's numbers.
const rateBackoffDigitsMax = 12

func init() {
	// bash's rate_backoff (bin/lib/merge.sh) runs it, for watch, wait-pr and wait --lead.
	register("_rate-backoff", entry{needsFrame: true, run: rateBackoff})
}

// rateBackoff is the _rate-backoff entry, which bash's rate_backoff runs as `binary_run _rate-backoff
// <loop> [graphql|rest|both] [<said reset>]`: ghrate's Loop.Backoff over the frame's project's
// .swarm/gh-rate, for the loop <loop> names, judged by the second word (none for wait --lead's REST).
// <said reset> is the reset the loop last said a wait for (RATE_SAID), empty or 0 for none. It prints
// `<times> <wait> <said reset>` on one line, for rate_backoff to set RATE_TIMES, RATE_WAIT and
// RATE_SAID from, and says a wait on stderr once a reset, as Backoff does. It writes nothing. A second
// word it does not know, a said reset that is not a whole number, or other than 1 to 3 arguments exits
// exitUsage with one line.
func rateBackoff(c *call) int {
	if len(c.args) < 1 || len(c.args) > 3 {
		return c.die(exitUsage, "_rate-backoff takes <loop> [graphql|rest|both] [<said reset>], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	args := append(append([]string{}, c.args...), "", "")[:3]
	via := ghrate.Via(args[1])
	switch via {
	case ghrate.ViaLead, ghrate.ViaGraphQL, ghrate.ViaREST, ghrate.ViaBoth:
	default:
		return c.die(exitUsage, "_rate-backoff's second word is graphql, rest, both or empty, not '"+args[1]+"'")
	}
	said, ok := rateBackoffSaid(args[2])
	if !ok {
		return c.die(exitUsage, "_rate-backoff's said reset is a whole number or empty, not '"+args[2]+"'")
	}
	loop := ghrate.Loop{
		Name:   args[0],
		File:   ghrate.File{Store: c.store, Path: filepath.Join(c.frame.project, rateBackoffFile)},
		Stderr: c.stderr,
		Said:   said,
	}
	times, wait := loop.Backoff(via)
	_, _ = fmt.Fprintf(c.stdout, "%d %d %d\n", times, wait, loop.Said)
	return 0
}

// rateBackoffSaid reads a said reset: empty is 0, none said; else a base-10 whole number of at most
// rateBackoffDigitsMax digits.
func rateBackoffSaid(s string) (int64, bool) {
	if s == "" {
		return 0, true
	}
	if len(s) > rateBackoffDigitsMax {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}
