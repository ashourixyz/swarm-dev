package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/fixmain"
)

// fixMainSlugArgs is how many arguments _fix-main-slug takes: <slug> <events.tsv>.
const fixMainSlugArgs = 2

// fixMainSlugNotWrote is _fix-main-slug's exit code when fix_main did not write the slug.
const fixMainSlugNotWrote = 1

func init() {
	// bash's fix_main_wrote and fix_main_slug_why (bin/lib/board.sh) run it.
	register("_fix-main-slug", entry{run: fixMainSlug})
}

// fixMainSlug is the _fix-main-slug entry, which bash runs as
// `binary_run _fix-main-slug <slug> <events.tsv>`. It prints fixmain.Why's line and a newline, or
// nothing for a slug a planner may take. It exits 0 when fix_main wrote the slug (fixmain.Wrote over
// the log's bytes; a log it cannot read names no story), and fixMainSlugNotWrote otherwise. It prints
// the why line either way, since board-pr refuses any untracked fix-main- story in a board PR, one
// fix_main wrote too. It writes no file. With any other number of arguments it exits exitUsage with
// one line, and so it does when stdout fails to take the why line.
func fixMainSlug(c *call) int {
	if len(c.args) != fixMainSlugArgs {
		return c.die(exitUsage, "_fix-main-slug takes <slug> <events.tsv>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug := c.args[0]
	if why := fixmain.Why(slug); why != "" {
		if _, err := io.WriteString(c.stdout, why+"\n"); err != nil {
			return c.die(exitUsage, "cannot write the why line: "+err.Error())
		}
	}
	// A missing or unreadable log names no story, as fix_main_wrote's awk read it.
	events, err := c.store.ReadFile(c.args[1])
	if err != nil {
		events = nil
	}
	if fixmain.Wrote(slug, events) {
		return 0
	}
	return fixMainSlugNotWrote
}
