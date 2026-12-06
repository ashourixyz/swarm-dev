package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// touchesRowsUsage names _touches-rows' one argument in its usage line.
const touchesRowsUsage = "_touches-rows takes <slug>"

// reposDirKey is the setting that names the folder a story's repo: checkout lives in.
const reposDirKey = "repos_dir"

func init() {
	// touches_rows (bin/lib/build.sh) runs it for touches_overlap, in place of touches_rows.py's main mode.
	register("_touches-rows", entry{needsFrame: true, run: touchesRows})
}

// touchesRows is the _touches-rows entry: one line per story of another epic whose touches clash
// with <slug>'s, as touchesrows.Rows gives them (slug, epic, status and the clashing entries, by
// tabs), read from the frame's board, its state under the project's .swarm/board-state/stories and
// the repos_dir setting. A board it cannot read, or a <slug> with no story file, prints no row and
// exits 1 with one line, which touches_overlap reads as a board it cannot read. With any other
// number of arguments it exits exitUsage.
func touchesRows(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, touchesRowsUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	b := touchesrows.Board{
		Stories: c.frame.board + "/stories",
		State:   c.frame.project + "/.swarm/board-state/stories",
		Project: c.frame.project,
		Repos:   c.frame.setting(reposDirKey),
	}
	rows, err := touchesrows.Rows(c.store, b, c.args[0])
	if err != nil {
		return c.die(1, "_touches-rows: "+err.Error())
	}
	if len(rows) == 0 {
		return 0
	}
	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = r.Line()
	}
	if _, err := fmt.Fprintln(c.stdout, strings.Join(lines, "\n")); err != nil {
		return c.die(1, "_touches-rows: writing the rows: "+err.Error())
	}
	return 0
}

// setting is the value the frame hands over for key, or "" when it hands none.
func (f frame) setting(key string) string {
	for _, s := range f.settings {
		if s.key == key {
			return s.value
		}
	}
	return ""
}
