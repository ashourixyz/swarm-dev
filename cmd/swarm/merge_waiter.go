package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// mergeWaiterUsage is the one line a call with the wrong arguments prints.
	mergeWaiterUsage = "_merge-waiter takes claim <owner/repo> <n> <pid> <command>, check <owner/repo> <n> <since|-> [--clock] or release <owner/repo> <n> <pid>"
	// mergeWaiterDir is the folder of claims under the project.
	mergeWaiterDir = ".swarm/merge-waiters"
	// mergeWaiterLimitVar gives the whole wait's limit in whole seconds, for tests; unset is
	// merge.WaitLimit.
	mergeWaiterLimitVar = "SWARM_MERGE_WAIT_LIMIT"
	// mergeWaiterNoStart is check's <since> for a merge whose claim failed, so its start is not known.
	mergeWaiterNoStart = "-"
	// mergeWaiterLast is where the one argument after <pid> or <since> sits, claim's <command> and check's
	// --clock, and so how many arguments release and a plain check take.
	mergeWaiterLast = 4
	// mergeWaiterClockOnly is check's last argument for a look at the clock alone, with no read of the PR.
	mergeWaiterClockOnly = "--clock"
)

// mergeWaiterRepo is an <owner/repo> argument, as merge_pr reads one from a PR's URL.
var mergeWaiterRepo = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

func init() {
	// merge_pr (bin/lib/merge.sh) claims its PR with it, and merge_lock's and queue_merge's waits check it.
	register("_merge-waiter", entry{needsFrame: true, run: mergeWaiter})
}

// mergeWaiter is the _merge-waiter entry, which bash's merge runs through binary_run. claim claims the
// PR for <pid> (merge's $$), naming <command>, and prints `claimed <epoch>` or `held <why>`
// (merge.Waiter's WaiterClaim). check reads the PR once and prints `on <seconds left|->`, or `merged`,
// `closed` or `limit` with the line merge ends on (WaiterCheck); with --clock it reads no PR, and
// prints `on` or `limit` alone. release removes the claim while it
// names <pid> and prints nothing. Each exits 0 when it could say; a store that fails exits 1 with the
// reason on stderr, and other arguments exit exitUsage.
func mergeWaiter(c *call) int {
	if len(c.args) < 4 || !mergeWaiterRepo.MatchString(c.args[1]) {
		return c.die(exitUsage, mergeWaiterUsage)
	}
	n, ok := wholeNumber(c.args[2], math.MaxInt32)
	if !ok || n == 0 {
		return c.die(exitUsage, mergeWaiterUsage+": <n> is a PR number, not '"+c.args[2]+"'")
	}
	w := merge.Waiter{Store: c.store, Host: gh.Host{}, Now: clock.Real, Pause: clock.Sleep,
		Dir: filepath.Join(c.frame.project, mergeWaiterDir), Limit: mergeWaiterLimit()}
	p := merge.WaiterPR{Repo: c.args[1], N: n}
	var line string
	var err error
	switch {
	case c.args[0] == "check" && (len(c.args) == mergeWaiterLast || len(c.args) == mergeWaiterLast+1 && c.args[mergeWaiterLast] == mergeWaiterClockOnly): // outcome-scan: ok check's --clock argument; this line reads no file's columns
		since := int64(-1)
		if c.args[3] != mergeWaiterNoStart {
			s, ok := wholeNumber(c.args[3], math.MaxInt32)
			if !ok {
				return c.die(exitUsage, mergeWaiterUsage+": <since> is epoch seconds or -, not '"+c.args[3]+"'")
			}
			since = int64(s)
		}
		line = w.WaiterCheck(context.Background(), p, since, len(c.args) == mergeWaiterLast)
	case c.args[0] == "claim" && len(c.args) == mergeWaiterLast+1, c.args[0] == "release" && len(c.args) == mergeWaiterLast:
		pid, ok := wholeNumber(c.args[3], math.MaxInt32)
		if !ok || pid == 0 {
			return c.die(exitUsage, mergeWaiterUsage+": <pid> is a process id, not '"+c.args[3]+"'")
		}
		p.Pid = pid
		if c.args[0] == "claim" {
			line, err = w.WaiterClaim(p, c.args[mergeWaiterLast]) // outcome-scan: ok claim's <command> argument; this line reads no file's columns
		} else {
			err = w.WaiterRelease(p)
		}
	default:
		return c.die(exitUsage, mergeWaiterUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if err != nil {
		return c.die(1, "_merge-waiter "+c.args[0]+": "+err.Error())
	}
	if line != "" {
		if _, err := fmt.Fprintln(c.stdout, line); err != nil {
			return c.die(1, "_merge-waiter: writing its line: "+err.Error())
		}
	}
	return 0
}

// mergeWaiterLimit is the whole wait's limit: mergeWaiterLimitVar's whole seconds above 0, else
// merge.WaitLimit.
func mergeWaiterLimit() time.Duration {
	if s, ok := wholeNumber(os.Getenv(mergeWaiterLimitVar), maxWaitSeconds); ok && s > 0 {
		return time.Duration(s) * time.Second
	}
	return merge.WaitLimit
}
