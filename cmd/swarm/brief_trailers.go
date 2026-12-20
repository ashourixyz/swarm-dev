package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/brief"
)

func init() {
	// brief_trailers (bin/lib/lifecycle.sh) runs it for board-pr open's commit and, through base_union
	// (bin/lib/merge.sh), for the merge of the base that swarm.sh merge commits itself.
	register("_brief-trailers", entry{needsFrame: true, run: briefTrailersEntry})
}

// briefTrailersEntry is the _brief-trailers entry: brief.BriefTrailers for commit_trailers and the project's
// brief (the frame's project brief path) on stdout, one per line, nothing for none. It writes nothing and
// exits 0. A brief that is no file names no trailer; one that cannot be read names none either, and stderr
// says so, as the bash's grep did. An argument, or a frame with no project brief field, exits exitUsage
// with one line.
func briefTrailersEntry(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_brief-trailers takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	path, err := c.frame.projectBrief()
	if err != nil {
		return c.die(exitUsage, "_brief-trailers: "+err.Error())
	}
	var text []byte
	if c.store.IsFile(path) {
		if text, err = c.store.ReadFile(path); err != nil {
			_, _ = fmt.Fprintln(c.stderr, "swarm: could not read "+path+": "+err.Error())
		}
	}
	// The trailers are the run's whole answer; a stream that fails to take them cannot be told so, as
	// bash's awk went on too.
	_, _ = fmt.Fprint(c.stdout, brief.BriefTrailers(c.frame.setting(briefTrailersKey), string(text)))
	return 0
}
