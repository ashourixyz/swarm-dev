package main

// base_union.go is the _base-union entry: merge's own merge of the base on a conflict only in list
// files, internal/merge's Union, on its own. bash's base_union ran it until base-update-switch; the
// _base-update entry (base_update.go) now runs Union in-process as its resolver, through baseUnionDeps.

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/listfile"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// baseUnionArgs is how many arguments _base-union takes:
// <owner/repo> <pr> <head> <base> <branch> <fetch wait> <moved wait>.
const baseUnionArgs = 7

// baseUnionLine starts the line the entry prints for a merge it pushed.
const baseUnionLine = "union: "

// baseUnionDeadline starts an @<epoch> deadline, which <fetch wait> must not be.
const baseUnionDeadline = "@"

func init() {
	register("_base-union", entry{needsFrame: true, run: func(c *call) int { return baseUnionEntry(c, prFetchRepo, prFetchHost) }})
}

// baseUnionEntry is the _base-union entry, `<owner/repo> <pr> <head> <base> <branch> <fetch wait>
// <moved wait>` with the brief's trailers on stdin: merge.Union for the frame's project, with
// listfile.Is as the list-file test. <fetch wait> is within's seconds, at least
// one (DROPPED_FETCH_WAIT), never an @<epoch> deadline, which the push after the signed commit could
// pass, and <moved wait> whole seconds (BASE_MOVED_WAIT). It prints `union: <new commit> <file>...`
// and exits 0, or prints why on one line and exits 1, the refs it fetched deleted either way. A wrong
// number of arguments, a <pr> that is not digits, a <fetch wait> that is a deadline or a <moved wait>
// that is no whole number exits 1 with one line on stderr, having run nothing. A TERM, HUP or INT
// kills git's or gh's group, deletes the refs and exits 128 plus its number (refsStopped).
func baseUnionEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	if len(c.args) != baseUnionArgs {
		return c.die(1, "_base-union takes <owner/repo> <pr> <head> <base> <branch> <fetch wait> <moved wait>, and was given "+refsGiven(c.args))
	}
	a := c.args
	moved, err := strconv.Atoi(a[6])
	if err != nil || !prFetchNumber(a[1]) || strings.HasPrefix(a[5], baseUnionDeadline) {
		return c.die(1, "_base-union: <pr> must be digits, <fetch wait> seconds and <moved wait> a whole number of seconds, and was given "+refsGiven(c.args))
	}
	fetch, _ := reportwindow.Bound(a[5], clock.Real()) // seconds always run, raised to one
	trailers, err := io.ReadAll(c.stdin)
	if err != nil {
		_, _ = fmt.Fprintln(c.stdout, "cannot read the brief's trailers: "+err.Error())
		return 1
	}
	return refsStopped(func(stop context.Context) int {
		got, err := merge.Union(baseUnionDeps(c, repo, host, stop),
			merge.UnionArgs{Repo: a[0], N: a[1], Head: a[2], Base: a[3], Branch: a[4], ID: strconv.Itoa(os.Getpid()), // outcome-scan: ok the entry's own arguments, no file
				FetchWait: fetch, FetchSpec: a[5], Moved: moved, Trailers: string(trailers)})
		switch {
		case stop.Err() != nil:
			return 1 // refsStopped gives the signal's code
		case err != nil:
			_, _ = fmt.Fprintln(c.stdout, err.Error())
			return 1
		}
		if _, err := fmt.Fprintln(c.stdout, baseUnionLine+got.Commit+" "+strings.Join(got.Files, " ")); err != nil {
			return 1
		}
		return 0
	})
}

// baseUnionDeps is what merge.Union reads through for the frame's project: git through repo under
// stop, the refs dropped through a git no stop ends, so a signal's stop still leaves no ref, gh
// through host, the clone repos_dir names, and listfile.Is as the list-file test. _base-update's
// resolver runs Union through it too.
func baseUnionDeps(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost, stop context.Context) merge.UnionDeps {
	return merge.UnionDeps{
		Fetch: merge.PRFetchDeps{Repo: repo(stop), Drop: repo(context.Background()), Host: host, Nap: clock.Nap, Stop: stop,
			RepoDir: func(name string) (string, error) {
				return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
			}},
		Store: c.store, IsList: listfile.Is,
	}
}
