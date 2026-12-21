package main

// merges_only.go is the _base-merges-only entry: bash's base_merges_only (bin/lib/merge.sh), which
// merge_pr.s head check runs, is one binary_run line of it, and review --head runs it in process
// (cmd/swarm/review.go), so internal/merge.s MergesOnly is the one copy of its rules.

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// mergesOnlyArgs is how many arguments the entry takes:
// <owner/repo> <n> <reviewed> <head> <base> <git min> <fetch wait> <moved wait>.
const mergesOnlyArgs = 8

// mergesOnlyUsage starts the line a run with the wrong arguments dies with.
const mergesOnlyUsage = "_base-merges-only takes <owner/repo> <n> <reviewed> <head> <base> <git min> <fetch wait> <moved wait>," +
	" <owner/repo> and <base> as a PR URL and a branch name hold them, <n> digits, each head a full 40-character SHA" +
	" and <moved wait> a whole number of seconds"

// mergesOnlyRepo and mergesOnlyBase are the <owner/repo> and <base> merge_pr and review --head let
// through, checked again at the entry, so neither can put a : or a space into the fetch's refspec.
var (
	mergesOnlyRepo = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	mergesOnlyBase = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
)

// mergesOnlyCarried is what the entry prints for a head the review carries to.
const mergesOnlyCarried = "carried"

func init() {
	register("_base-merges-only", entry{needsFrame: true, run: func(c *call) int { return mergesOnlyEntry(c, prFetchRepo, prFetchHost) }})
}

// mergesOnlyEntry is the _base-merges-only entry, `<owner/repo> <n> <reviewed> <head> <base> <git min>
// <fetch wait> <moved wait>`: base_merges_only for the frame's project (merge.MergesOnly), git at <git
// min> or newer (DROPPED_GIT_MIN), the fetch within <fetch wait> (within's seconds, or an @<epoch>
// deadline; DROPPED_FETCH_WAIT) and the GitHub lookup within <moved wait> (BASE_MOVED_WAIT). Its refs
// are named for this process's pid, as bash's were for swarm.sh's. It prints the merges after
// <reviewed>, oldest first, on one line, or `carried`, and exits 0; or prints why not on one line and
// exits 1; or, when the fetch stops, prints its `base-merges: ` line as a die line on stderr and exits 1,
// as pr_fetch's die did. A wrong argument exits 1 with one line on stderr and nothing on stdout. A TERM,
// HUP or INT kills git's or gh's group, deletes the refs, prints nothing and exits 128 plus its number
// (refsStopped).
func mergesOnlyEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	a := c.args
	if len(a) != mergesOnlyArgs {
		return c.die(1, mergesOnlyUsage+", and was given "+refsGiven(a))
	}
	into := a[4] // outcome-scan: ok the entry's own <base> argument, no file
	moved, err := strconv.Atoi(a[7])
	if err != nil || !mergesOnlyRepo.MatchString(a[0]) || !prFetchNumber(a[1]) || !fullSHA(a[2]) || !fullSHA(a[3]) ||
		!mergesOnlyBase.MatchString(into) {
		return c.die(1, mergesOnlyUsage+", and was given "+refsGiven(a))
	}
	fetch := func() time.Duration { // read as the fetch starts, as within read its deadline then
		bound, ok := reportwindow.Bound(a[6], clock.Real())
		if !ok {
			return 0 // the deadline has passed: within starts no fetch
		}
		return bound
	}
	drop := repo(context.Background()) // no stop ends the drop, so a signal's stop still leaves no ref
	return refsStopped(func(stop context.Context) int {
		got, err := merge.MergesOnly(merge.PRFetchDeps{
			Repo: repo(stop), Drop: drop, Host: host, Nap: clock.Nap, Stop: stop,
			RepoDir: func(name string) (string, error) {
				return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
			},
		}, merge.MergesOnlyArgs{Reviewed: a[2], GitMin: a[5], Fetch: merge.PRFetchArgs{Repo: a[0], N: a[1], Head: a[3], Base: into,
			ID: strconv.Itoa(os.Getpid()), Fetch: fetch, FetchSpec: a[6], Moved: moved}})
		switch {
		case stop.Err() != nil:
			return 1 // refsStopped gives the signal's code; bash, stopped too, printed nothing
		case err != nil:
			return c.die(1, err.Error())
		case got.Why != "":
			_, _ = fmt.Fprintln(c.stdout, got.Why)
			return 1
		case got.Carried:
			return mergesOnlyPrint(c, mergesOnlyCarried)
		}
		return mergesOnlyPrint(c, strings.Join(got.Merges, " "))
	})
}

// mergesOnlyPrint prints the entry's one line of a pass and exits 0, or 1 when stdout takes no line:
// a pass bash cannot read is none.
func mergesOnlyPrint(c *call, line string) int {
	if _, err := fmt.Fprintln(c.stdout, line); err != nil {
		return 1
	}
	return 0
}
