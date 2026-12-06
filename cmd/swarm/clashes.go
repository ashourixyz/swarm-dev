package main

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// clashesArgs is how many arguments _clashes takes: <slug>.
const clashesArgs = 1

// clashesFailed is _clashes' exit code when the board cannot be read, or has no story <slug>.
const clashesFailed = 1

// boardStateStories is where swarm.sh keeps the keys it writes for the board's stories, under the
// project: BOARD_STATE_DIR's stories folder (bin/lib/board.sh).
const boardStateStories = ".swarm/board-state/stories"

// boardStories is the board's stories folder, under board_dir.
const boardStories = "stories"

// reposDirKey is the setting the frame hands repos_dir in, resolved as `swarm.sh config` shows it.
const reposDirKey = "repos_dir"

func init() {
	// bash's clash_parent (bin/lib/board.sh) runs it.
	register("_clashes", entry{needsFrame: true, run: clashes})
}

// clashes is the _clashes entry, which bash's clash_parent runs as `binary_run _clashes <slug>`. It
// prints a `<slug><tab><status>` line for each story of the board, of any epic, whose touches clash
// with <slug>'s (touchesrows.Clashes), and exits 0; with none it prints nothing. A board it cannot
// read, or one with no story <slug>, exits clashesFailed with one line. With any other number of
// arguments it exits exitUsage with one line.
func clashes(c *call) int {
	if len(c.args) != clashesArgs {
		return c.die(exitUsage, "_clashes takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	reposDir := ""
	for _, s := range c.frame.settings {
		if s.key == reposDirKey {
			reposDir = s.value
		}
	}
	rows, err := touchesrows.Clashes(c.store, filepath.Join(c.frame.board, boardStories), c.args[0],
		c.frame.project, reposDir, filepath.Join(c.frame.project, boardStateStories))
	if err != nil {
		return c.die(clashesFailed, "cannot read the board's touches for "+c.args[0]+": "+err.Error())
	}
	for _, r := range rows {
		if _, err := fmt.Fprintf(c.stdout, "%s\t%s\n", r.Slug, r.Status); err != nil {
			return c.die(clashesFailed, "cannot write the clashes: "+err.Error())
		}
	}
	return 0
}
