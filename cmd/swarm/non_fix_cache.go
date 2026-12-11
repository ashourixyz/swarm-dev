package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
)

// nonFixCacheArgs is how many arguments _non-fix-cache takes: get|put <rule> <owner/repo> <board rel>
// <from> <to>.
const nonFixCacheArgs = 6

// nonFixUsage starts the line a run with the wrong arguments dies with.
const nonFixUsage = "_non-fix-cache takes get|put <rule> <owner/repo> <board rel> <from> <to>"

// The two operations _non-fix-cache's first argument names.
const (
	nonFixGet = "get"
	nonFixPut = "put"
)

// exitNoAnswer is a get that found no answer, or a put that could not read stdin: bash reads either as
// a cache that did not work, and the patch gate then works the answer out.
const exitNoAnswer = 1

func init() {
	// It replaced the inline Python that imported gh_cache.py in bash's non_fix_cache. No bash caller is
	// left, since the patch gate moved to Go, but an old session's bash still runs it.
	register("_non-fix-cache", entry{needsFrame: true, run: nonFixCache})
}

// nonFixCache is the _non-fix-cache entry, which an old session's non_fix_cache (bin/lib/board.sh) runs as
// `binary_run _non-fix-cache get|put <rule> <owner/repo> <board rel> <from> <to>`, with the cache's
// folder and the fresh run handed over as the gh cache reads them (ghcache.Root and ghcache.Fresh).
// get prints the cached answer, with nothing added, and exits 0; it exits exitNoAnswer when
// GetNonFix finds none. put writes stdin, its last character off, through PutNonFix and exits 0, or
// exitNoAnswer when stdin cannot be read. Any other first argument, or any other number of
// arguments, exits exitUsage with one line.
func nonFixCache(c *call) int {
	if len(c.args) != nonFixCacheArgs {
		return c.die(exitUsage, nonFixUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if c.args[0] != nonFixGet && c.args[0] != nonFixPut {
		return c.die(exitUsage, nonFixUsage+", and was given '"+c.args[0]+"' first")
	}
	n := ghcache.NonFix{Rule: c.args[1], Repo: c.args[2], Board: c.args[3], From: c.args[4], To: c.args[5]} // outcome-scan: ok the entry's own arguments, no file's columns
	cache := ghcache.Cache{Store: c.store}
	if c.args[0] == nonFixPut {
		input, err := io.ReadAll(c.stdin)
		if err != nil {
			return exitNoAnswer
		}
		cache.PutNonFix(n, input)
		return 0
	}
	got, ok := cache.GetNonFix(n)
	if !ok {
		return exitNoAnswer
	}
	if _, err := io.WriteString(c.stdout, got); err != nil {
		return exitNoAnswer
	}
	return 0
}
