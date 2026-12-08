package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/watch"
)

// watchMergedArgs is how many arguments _watch-merged takes: <seen file> <owner/repo> <scope> <heads>.
const watchMergedArgs = 4

// watchMergedUsage starts the line a run with the wrong arguments dies with.
const watchMergedUsage = "_watch-merged takes <seen file> <owner/repo> <scope> <heads>"

// watchMergedGhBound bounds one read of a PR's state, so a hung gh cannot stall the watch's poll.
const watchMergedGhBound = 30 * time.Second

// watchMergedRead is the line the entry prints last when it read a PR: the read is a REST call, so
// watch_prs counts it toward its pause (rate_backoff) as it counts its own REST reads.
const watchMergedRead = "rest"

// watchMergedFilter is the read's -q filter: merged for a merged PR, else the PR's state (open or
// closed), as watch.Merged takes it.
const watchMergedFilter = `if .merged_at then "merged" else .state end`

func init() {
	// watch_prs (bin/lib/merge.sh) runs it on each poll of a scoped watch, for each repo it listed.
	register("_watch-merged", entry{needsFrame: true, run: watchMerged})
}

// watchMerged is the _watch-merged entry, which bash's watch_prs runs as `binary_run _watch-merged
// <seen file> <owner/repo> <scope> <heads>` with the poll's rows of that repo on stdin. <scope> is the
// epic's slug, or - for the backlog, and <heads> the watch's head branches in one argument, split on
// spaces. It reads <seen file> (watch-seen; a missing one is empty), judges the poll with watch.Merged,
// reading each PR it asks for with one gh api call, adds the records it gives to <seen file>, then
// prints each merged: line, then watchMergedRead when it read any PR, and exits 0. A stdin or seen
// file it cannot read, or records it cannot add, prints nothing and exits 1 with one line, so the next
// poll judges again. Any other number of arguments exits exitUsage.
func watchMerged(c *call) int {
	if len(c.args) != watchMergedArgs {
		return c.die(exitUsage, watchMergedUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	seenFile := c.args[0]
	input, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_watch-merged: reading the poll's rows: "+err.Error())
	}
	seen, err := c.store.ReadFile(seenFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c.die(1, "_watch-merged: reading "+seenFile+": "+err.Error())
	}
	w := watch.MergeWatch{Repo: c.args[1], Scope: c.args[2], Heads: strings.Fields(c.args[3])}
	host := gh.Host{}
	read := false
	lines, add := watch.Merged(w, watch.MergeRows(string(input)), strings.Split(string(seen), "\n"),
		func(n int) (string, bool) { read = true; return watchMergedState(host, w.Repo, n) })
	if len(add) > 0 {
		if err := c.store.AppendLines(seenFile, add); err != nil {
			return c.die(1, "_watch-merged: adding to "+seenFile+": "+err.Error())
		}
	}
	if read {
		lines = append(lines, watchMergedRead)
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(c.stdout, l); err != nil {
			return c.die(1, "_watch-merged: writing the merged lines: "+err.Error())
		}
	}
	return 0
}

// watchMergedState reads PR <n> of <repo> with gh api through host, within watchMergedGhBound: its
// filter's answer, or false when gh did not start, was cut short or failed.
func watchMergedState(host iface.CodeHost, repo string, n int) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), watchMergedGhBound)
	defer cancel()
	res := host.Run(ctx, "api", "repos/"+repo+"/pulls/"+strconv.Itoa(n), "-q", watchMergedFilter)
	if res.NoStart != nil || res.CutShort || res.Signal != 0 || res.Exit != 0 {
		return "", false
	}
	return strings.TrimSpace(string(res.Stdout)), true
}
