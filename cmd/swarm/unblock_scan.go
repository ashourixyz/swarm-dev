package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// unblockScanFailed is _unblock-scan's exit code when the board cannot be read: bash's unblock then
// runs its own loop.
const unblockScanFailed = 1

func init() {
	// bash's unblock (bin/lib/board.sh) runs it.
	register("_unblock-scan", entry{needsFrame: true, run: unblockScan})
}

// unblockScan is the _unblock-scan entry, which bash's unblock runs as `binary_run _unblock-scan`. It
// prints a `<slug><tab><open>` line for each story unblock must still visit (unblockscan.Scan), where
// <open> is the story's open deps and empty when it has none, and exits 0. An epic's history
// (epicPlanned) is read once per epic that needs it. A board it cannot read exits
// unblockScanFailed with one line. With any argument it exits exitUsage with one line.
func unblockScan(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_unblock-scan takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	b := unblockscan.Board{
		Reader:  frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Planned: c.epicPlanned,
	}
	rows, err := unblockscan.Scan(b)
	if err != nil {
		return c.die(unblockScanFailed, "cannot read the board for unblock: "+err.Error())
	}
	for _, r := range rows {
		if _, err := fmt.Fprintf(c.stdout, "%s\t%s\n", r.Slug, r.Open); err != nil {
			return c.die(unblockScanFailed, "cannot write the stories to unblock: "+err.Error())
		}
	}
	return 0
}

// epicPlanned is epic_planned <epic>, which graph's EpicPlanned answers: whether stories were ever
// planned for the epic, from the board and its git history. A front-matter read that fails comes back as
// the error. So does the call's context ending: it cuts the git runs, and a git that was cut would read
// as a board with no history, which counts as planned.
func (c *call) epicPlanned(epic string) (bool, error) {
	g, _ := readerGraphBoards(c, git.Repo{Stop: c.ctx})
	planned, err := g.EpicPlanned(epic)
	if cut := c.readCtx().Err(); cut != nil {
		return false, fmt.Errorf("the read of whether epic %s was planned was cut: %w", epic, cut)
	}
	return planned, err
}
