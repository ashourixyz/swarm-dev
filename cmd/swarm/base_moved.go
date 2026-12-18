package main

// base_moved.go is the _base-moved and _pull-first entries: bash's base_moved (bin/lib/merge.sh) runs
// _base-moved and sets BASE_BEHIND or refuses with its line, and pull_first runs _pull-first, so
// internal/merge's BaseMoved and PullFirst are the one copy of their rules and words.

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// baseMovedArgs is how many arguments _base-moved takes before its optional <merged>.
const baseMovedArgs = 7

// baseMovedBehind is _base-moved's exit when the base has code to merge in, the count on stdout.
const baseMovedBehind = 3

// baseMovedHost is the gh the entry reads through, the compare's and the board repo's: in a process
// group of its own, which the end of the wait kills whole, as within killed gh and all it ran.
var baseMovedHost iface.CodeHost = gh.Host{Group: true}

func init() {
	register("_base-moved", entry{needsFrame: true, run: func(c *call) int { return baseMovedEntry(c, originRepo, baseMovedHost) }})
	register("_pull-first", entry{run: baseMovedPullFirst})
}

// baseMovedEntry is the _base-moved entry, `<owner/repo> <head> <base> <pr> <board paths> <compare wait>
// <read wait> [<merged>]`: base_moved for the frame's project, as merge.BaseMoved has it. <pr> is read
// by no rule, as base_moved never read it. <compare wait> is within's seconds (BASE_MOVED_WAIT), the
// bound of the compare and again of the board repo's read, and <read wait> the seconds between compare
// reads (MERGE_READ_WAIT); a non-empty
// <merged> says <head> is GitHub's merge of the base. It exits 0 with nothing to merge in, 3 with the
// count on stdout, and 1 with the refusal on stdout. A wrong number of arguments exits 1 with the line on
// stderr. A TERM, HUP or INT kills gh's group and exits 128 plus its number (refsStopped), as within did.
func baseMovedEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	n := len(c.args)
	if n != baseMovedArgs && n != baseMovedArgs+1 {
		return c.die(1, "_base-moved takes <owner/repo> <head> <base> <pr> <board paths> <compare wait> <read wait> [<merged>], and was given "+
			strconv.Itoa(n)+" argument(s)")
	}
	a := c.args
	wait, ok := reportwindow.Bound(a[5], clock.Real())
	if !ok {
		wait = 0 // the deadline has passed: within starts no gh
	}
	call := merge.BaseMovedCall{Repo: a[0], Head: a[1], Base: a[2], Wait: wait, Limit: a[5], ReadWait: a[6],
		Board:   a[4], // outcome-scan: ok _base-moved's own <board paths> argument, read from no file
		Project: c.frame.project, Merged: n > baseMovedArgs && a[7] != ""}
	return refsStopped(func(stop context.Context) int {
		gate := ciGateDeps(c)
		gate.Host = host
		count, refusal := merge.BaseMoved(call, merge.BaseMovedReads{Gate: gate,
			Origin: merge.OriginReads{Repo: repo(stop), Host: host}, Stop: stop})
		switch {
		case stop.Err() != nil:
			return 1 // refsStopped gives the signal's code
		case refusal != "":
			_, _ = fmt.Fprintln(c.stdout, refusal)
			return 1
		case count != "":
			_, _ = fmt.Fprintln(c.stdout, count)
			return baseMovedBehind
		}
		return 0
	})
}

// baseMovedPullFirst is the _pull-first entry: pull_first's sentence and a LF. It takes no argument.
func baseMovedPullFirst(c *call) int {
	if len(c.args) != 0 {
		return c.die(1, "_pull-first takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	if _, err := fmt.Fprintln(c.stdout, merge.PullFirst); err != nil {
		return 1
	}
	return 0
}
