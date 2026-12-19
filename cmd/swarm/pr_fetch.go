package main

// pr_fetch.go is the _pr-fetch, _remerge-git and _refs-drop entries, which bash's pr_fetch, remerge_git
// and dropped_refs_drop (bin/lib/merge.sh) ran, each in a single binary_run line, until their last caller
// moved to Go: the dropped-lines command, base_union's and base_merges_only's Go run internal/merge's
// PRFetch, RemergeGit and DropRefs in-process, the one copy of their rules. Nothing in bash runs the
// entries now; their tests and diff_fixtures_pr_fetch.sh still pin what each prints.

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// How many arguments each entry takes.
const (
	prFetchArgs   = 8 // <who> <owner/repo> <n> <head> <base> <id> <wait> <moved wait>
	prFetchGitMin = 1 // <min>
	prFetchDrop   = 2 // <dir> <ref>
)

// prFetchDigits are the only characters of a PR's number and of a run's id, the two parts of a ref's name.
const prFetchDigits = "0123456789"

// prFetchHost is the gh the GitHub lookup reads through: in a process group of its own, which the end
// of the wait kills whole, as within killed gh and all it ran.
var prFetchHost iface.CodeHost = gh.Host{Group: true}

// prFetchRepo is the git the entries run, its group killed whole at its bound or at stop's end, so a
// fetch cut there leaves no ssh running.
func prFetchRepo(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} }

func init() {
	register("_pr-fetch", entry{needsFrame: true, run: func(c *call) int { return prFetchEntry(c, prFetchRepo, prFetchHost) }})
	// Neither needs the frame: each reads its arguments and git, and nothing else.
	register("_remerge-git", entry{run: func(c *call) int { return prFetchRemerge(c, prFetchRepo(context.Background())) }})
	register("_refs-drop", entry{run: func(c *call) int { return prFetchRefsDrop(c, prFetchRepo(context.Background())) }})
}

// prFetchEntry is the _pr-fetch entry, `<who> <owner/repo> <n> <head> <base> <id> <wait> <moved wait>`:
// pr_fetch for the frame's project (merge.PRFetch), the fetch within <wait> (within's seconds, or an
// @<epoch> deadline; DROPPED_FETCH_WAIT) and the GitHub lookup's tries within <moved wait> whole seconds
// (BASE_MOVED_WAIT). It prints the refs' stem, the fetched base commit and then the clone, on three
// lines, so a clone path with spaces survives, and exits 0; or prints the stop's line and exits 1, having
// deleted the refs. A wrong number of arguments, a <n> or <id> that is not digits, or a <moved wait>
// that is no whole number exits 1 with one line on stderr and nothing on stdout. A TERM, HUP or INT
// kills git's or gh's group, deletes the refs and exits 128 plus its number (refsStopped), as within did.
func prFetchEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	if len(c.args) != prFetchArgs {
		return c.die(1, "_pr-fetch takes <who> <owner/repo> <n> <head> <base> <id> <wait> <moved wait>, and was given "+refsGiven(c.args))
	}
	a := c.args
	moved, err := strconv.Atoi(a[7])
	if err != nil || !prFetchNumber(a[2]) || !prFetchNumber(a[5]) {
		return c.die(1, "_pr-fetch: <n> and <id> must be digits and <moved wait> a whole number of seconds, and was given "+refsGiven(c.args))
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
		got, err := merge.PRFetch(merge.PRFetchDeps{
			Repo: repo(stop), Drop: drop, Host: host, Nap: clock.Nap, Stop: stop,
			RepoDir: func(name string) (string, error) {
				return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
			},
		}, merge.PRFetchArgs{Who: a[0], Repo: a[1], N: a[2], Head: a[3], Base: a[4], ID: a[5], Fetch: fetch, FetchSpec: a[6], Moved: moved}) // outcome-scan: ok the entry's own arguments, no file
		if stop.Err() != nil {
			if err == nil {
				merge.DropRefs(drop, got.Dir, got.Ref) // bash, stopped too, never reads them
			}
			return 1 // refsStopped gives the signal's code
		}
		if err != nil {
			_, _ = fmt.Fprintln(c.stdout, err.Error())
			return 1
		}
		if _, err := fmt.Fprintf(c.stdout, "%s\n%s\n%s\n", got.Ref, got.Tip, got.Dir); err != nil {
			merge.DropRefs(drop, got.Dir, got.Ref) // bash never read them, so it cannot drop them
			return 1
		}
		return 0
	})
}

// prFetchRemerge is the _remerge-git entry, `<min>`, which bash's remerge_git ran: it prints git's
// version (merge.RemergeGit: cut at its first space, or `of unknown version` when git fails) and exits 0
// when it is <min> or newer, else 1. <min> has no default here: bash's DROPPED_GIT_MIN is its one copy, and
// _base-union reads merge.UnionGitMin in-process. A wrong number of arguments exits 1 with one line on stderr.
func prFetchRemerge(c *call, repo iface.Repo) int {
	if len(c.args) != prFetchGitMin {
		return c.die(1, "_remerge-git takes <min>, and was given "+refsGiven(c.args))
	}
	ver, ok := merge.RemergeGit(repo, c.args[0])
	if _, err := fmt.Fprintln(c.stdout, ver); err != nil || !ok {
		return 1
	}
	return 0
}

// prFetchRefsDrop is the _refs-drop entry, `<dir> <ref>`, which bash's dropped_refs_drop ran: it deletes
// <ref>'s /head and /base in <dir> (merge.DropRefs), and exits 0 whether or not they were there. An empty
// <dir> (git -C "" would read the cwd's repo), a <ref> outside merge.PRFetchRefs or a wrong number of
// arguments exits 1 with one line on stderr, deleting nothing.
func prFetchRefsDrop(c *call, repo iface.Repo) int {
	if len(c.args) != prFetchDrop || c.args[0] == "" || !strings.HasPrefix(c.args[1], merge.PRFetchRefs) {
		return c.die(1, "_refs-drop takes <dir> <ref>, the dir not empty and the ref under "+merge.PRFetchRefs+", and was given "+refsGiven(c.args))
	}
	merge.DropRefs(repo, c.args[0], c.args[1])
	return 0
}

// prFetchNumber reports whether s is one or more digits.
func prFetchNumber(s string) bool { return s != "" && strings.Trim(s, prFetchDigits) == "" }
