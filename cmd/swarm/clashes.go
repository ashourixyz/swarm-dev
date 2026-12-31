package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// clashesArgs is how many arguments _clashes takes: <slug>.
const clashesArgs = 1

// clashesFailed is _clashes' exit code when the board cannot be read, or has no story <slug>.
const clashesFailed = 1

func init() {
	// swarm.sh _clashes <slug> runs it through its marker; it reads the board and writes nothing.
	register("_clashes", entry{needsFrame: true, run: clashes})
}

// clashes is the _clashes entry, which swarm.sh runs as `swarm.sh _clashes <slug>`. It
// prints a `<slug><tab><status>` line for each story of the board, of any epic, whose touches clash
// with <slug>'s (touchesrows.Clashes), read from the same folders the story entry reads, and exits 0;
// with none it prints nothing. A board it cannot read, or one with no story <slug>, exits
// clashesFailed with one line. With any other number of arguments it exits exitUsage with one line.
func clashes(c *call) int {
	if len(c.args) != clashesArgs {
		return c.die(exitUsage, "_clashes takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	b := touchesrows.Board{
		Stories: c.frame.board + "/stories",
		State:   c.frame.project + "/.swarm/board-state/stories",
		Project: c.frame.project,
		Repos:   c.frame.setting(reposDirKey),
	}
	rows, err := touchesrows.Clashes(c.store, b, c.args[0])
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
