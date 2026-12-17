package main

import (
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

func init() {
	// Its cache folder comes as an argument, so the entry reads nothing of the frame and needs none.
	register("_poll-cache", entry{run: pollCache})
}

// pollCache is the _poll-cache entry: the Python poll cache's command form, `_poll-cache <dir>
// <max-age> -- gh <args...>`, run by merge.PollCache with the real code host and store, this process's
// pid, which a lock it takes holds, and a pause no scale reaches. tests/poll_cache_lock_test.sh runs it;
// the watch entry's reads (internal/watch's reads.go) run merge.PollCache in process.
func pollCache(c *call) int {
	d := merge.PollCmd{
		Host: gh.Host{}, Store: c.store, Pid: os.Getpid(), Pause: clock.Sleep,
		Stdout: c.stdout, Stderr: c.stderr,
	}
	return merge.PollCache(d, c.args)
}
