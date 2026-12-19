package main

// base_update.go is the _base-update entry: bash's merge_base_update (bin/lib/merge.sh) runs it in one
// binary_run line and sets BASE_NEW and BASE_RESOLVED from its last line, or refuses with that line, so
// internal/merge's BaseUpdate, with Union as its resolver, is the one copy of merge's request to GitHub
// to merge a PR's base in, its checks of the head GitHub made, and merge's own merge of a conflict only
// in list files.

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// baseUpdateArgs is how many arguments _base-update takes before its optional <merged>.
const baseUpdateArgs = 11

// baseUpdateUsage is the entry's arguments, as its usage line names them.
const baseUpdateUsage = "<owner/repo> <pr> <head> <base> <count> <slug> <branch> <ci seconds> <compare wait> <read wait> <fetch wait> [<merged>]"

// baseUpdateResolved follows the new head on the last line when merge made it itself (BASE_RESOLVED).
const baseUpdateResolved = "resolved"

// baseUpdateCommand is the events.tsv command each outcome is logged under, as record_event merge has it.
const baseUpdateCommand = "merge"

// baseUpdateHost is the gh the entry runs, the request's and every read's: in a process group of its
// own, which the end of each wait kills whole, as within killed gh and all it ran.
var baseUpdateHost iface.CodeHost = gh.Host{Group: true}

func init() {
	register("_base-update", entry{needsFrame: true, run: func(c *call) int { return baseUpdateEntry(c, prFetchRepo, baseUpdateHost) }})
}

// baseUpdateEntry is the _base-update entry, baseUpdateUsage with the brief's trailers on stdin, which
// bash's merge_base_update runs: merge.BaseUpdate for the frame's project, with merge.Union (through
// baseUnionDeps) as its resolver, and a record that appends `merge <slug> <outcome>` to events.tsv, as
// record_event does. <count> is the commits <head> lacks (BASE_BEHIND), <branch> the PR's branch
// (merge_pr's branch), <ci seconds> MERGE_CI_SECONDS as the base merged line names it, <compare wait>
// the whole seconds each gh call may take (BASE_MOVED_WAIT), <read wait> the seconds between reads of
// the head (MERGE_READ_WAIT), and <fetch wait> within's seconds for Union's fetch, ls-remote and push
// (DROPPED_FETCH_WAIT), never an @<epoch> deadline; a non-empty <merged> says <head> is GitHub's merge
// of the base. It prints BaseUpdate's lines as they come, then `<new head>` on its last line, with
// ` resolved` after it when merge made that head itself, and exits 0; or prints the refusal on its last
// line and exits 1. Arguments it cannot read exit 1 with one line on stderr, having run nothing. A TERM,
// HUP or INT kills git's or gh's group, deletes Union's refs and exits 128 plus its number (refsStopped).
func baseUpdateEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	n := len(c.args)
	if n != baseUpdateArgs && n != baseUpdateArgs+1 {
		return c.die(1, "_base-update takes "+baseUpdateUsage+", and was given "+refsGiven(c.args))
	}
	a := c.args
	behind, errBehind := strconv.Atoi(a[4]) // outcome-scan: ok the entry's own <count> argument, no file
	moved, errMoved := strconv.Atoi(a[8])
	read, errRead := strconv.ParseFloat(a[9], 64)
	if errBehind != nil || errMoved != nil || errRead != nil || !(read >= 0) || math.IsInf(read, 1) || !prFetchNumber(a[1]) ||
		strings.HasPrefix(a[10], baseUnionDeadline) {
		return c.die(1, "_base-update: <pr> and <count> must be digits, <compare wait> a whole number of seconds, <read wait> seconds and <fetch wait> seconds, and was given "+refsGiven(c.args))
	}
	trailers, err := io.ReadAll(c.stdin)
	if err != nil {
		_, _ = fmt.Fprintln(c.stdout, "cannot read the brief's trailers: "+err.Error())
		return 1
	}
	wait, _ := reportwindow.Bound(a[8], clock.Real())   // seconds always run, raised to one
	fetch, _ := reportwindow.Bound(a[10], clock.Real()) // seconds always run, raised to one
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	args := merge.BaseUpdateArgs{Repo: a[0], N: a[1], URL: "https://github.com/" + a[0] + "/pull/" + a[1],
		Head: a[2], Base: a[3], Branch: a[6], Behind: behind, Merged: n > baseUpdateArgs && a[11] != "",
		CISeconds: a[7], Wait: wait, ReadWait: time.Duration(read * float64(time.Second)),
		Record: func(outcome string) { _ = log.Append(clock.Real(), baseUpdateCommand, a[5], outcome) }}
	return refsStopped(func(stop context.Context) int {
		args.Resolve = func() (string, []string, string, bool) {
			got, err := merge.Union(baseUnionDeps(c, repo, host, stop), merge.UnionArgs{Repo: a[0], N: a[1], Head: a[2], Base: a[3],
				Branch: a[6], ID: strconv.Itoa(os.Getpid()), FetchWait: fetch, FetchSpec: a[10], Moved: moved, Trailers: string(trailers)})
			if err != nil {
				return "", nil, err.Error(), false
			}
			return got.Commit, got.Files, "", true
		}
		d := ciGateDeps(c)
		d.Host, d.Context = host, stop
		head, resolved, err := merge.BaseUpdate(d, args)
		switch {
		case stop.Err() != nil:
			return 1 // refsStopped gives the signal's code
		case err != nil:
			_, _ = fmt.Fprintln(c.stdout, err.Error())
			return 1
		case resolved:
			head += " " + baseUpdateResolved
		}
		if _, err := fmt.Fprintln(c.stdout, head); err != nil {
			return 1
		}
		return 0
	})
}
