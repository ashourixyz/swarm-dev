package main

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/finished"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// finishedArgs is how many arguments _finished takes: <board> <prefix> <ref> <events>.
const finishedArgs = 4

// finishedFail is _finished's exit when git fails, is cut at finished.GitSeconds or gives output the
// read cannot follow: 1, the exit of finished.py's traceback. stories_finished drops it with stderr.
const finishedFail = 1

func init() {
	// board.sh's stories_finished runs it in place of bin/lib/finished.py.
	register("_finished", entry{needsFrame: true, run: func(c *call) int { return finishedRows(c, git.Repo{}) }})
}

// finishedRows is the _finished entry, which stories_finished (bin/lib/board.sh) runs as
// `binary_run _finished <board> <prefix> <ref> <events>`. It prints finished.Rows' rows, one line
// each: story, the epic, then the kind and after: values, "-" for an empty one, tab-separated. It reads
// <board>'s repo through git and <events> and the board's stories/ through the store, and writes
// nothing. On a failure it prints the rows read before it, then one line on stderr, and exits
// finishedFail. With any other number of arguments it exits exitUsage with one line.
func finishedRows(c *call, repo iface.Repo) int {
	if len(c.args) != finishedArgs {
		return c.die(exitUsage, "_finished takes <board> <prefix> <ref> <events>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	rows, err := finished.Rows(repo, c.store, finished.Input{Board: c.args[0], Prefix: c.args[1], Ref: c.args[2], Events: c.args[3]})
	var out strings.Builder
	for _, r := range rows {
		out.WriteString(r.Line() + "\n")
	}
	// A stdout that fails to take the rows leaves stories_finished fewer rows, so fewer epics built,
	// as a failed python3 did.
	_, _ = c.stdout.Write([]byte(out.String()))
	if err != nil {
		return c.die(finishedFail, "_finished: "+err.Error())
	}
	return 0
}
