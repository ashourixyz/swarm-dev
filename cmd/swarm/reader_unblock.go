package main

import (
	"fmt"
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/unblock"
)

// The forms' names.
const (
	readerOpenPR       = "open-pr"
	readerBuildExists  = "build-exists"
	readerClashParent  = "clash-parent"
	readerUnblockNone  = 1 // a form's exit when it has no answer: no open PR, no build, no clash parent
	readerUnblockPairs = 2 // open-pr and build-exists take <repo-dir> <slug>
)

func init() {
	registerReader(readerOpenPR, readerForm{run: readerOpenPRForm})
	registerReader(readerBuildExists, readerForm{run: readerBuildExistsForm})
	registerReader(readerClashParent, readerForm{run: readerClashParentForm})
}

// readerOpenPRForm is `_reader open-pr <repo-dir> <slug>`, which bash's open_pr (bin/lib/board.sh)
// runs (the handover brief calls OpenPR in process): unblock.Board's OpenPR, the URL of the open PR on
// story/<slug> in the repo's origin, and a LF, exiting 0. With none, or a git or gh call that fails
// or runs past SWARM_UNBLOCK_WAIT's bound, it prints nothing and exits readerUnblockNone, as open_pr
// failed. It writes nothing. Any other number of arguments, or a bad bound, exits exitUsage with one line.
func readerOpenPRForm(c *call) int {
	b, code := c.readerUnblockBoard(readerOpenPR, "<repo-dir> <slug>", readerUnblockPairs)
	if code != 0 {
		return code
	}
	url, ok := b.OpenPR(c.args[0], c.args[1])
	if !ok {
		return readerUnblockNone
	}
	return c.readerUnblockSay(readerOpenPR, url)
}

// readerBuildExistsForm is `_reader build-exists <repo-dir> <slug>`, which bash's build_exists
// (bin/lib/board.sh) runs for no_agent_lines: unblock.Board's
// BuildExists, exit 0 while the story's worktree, story/<slug> or origin/story/<slug> is there, and
// readerUnblockNone otherwise, a show-ref that fails or runs past the bound too. It prints and writes
// nothing. Any other number of arguments, or a bad bound, exits exitUsage with one line.
func readerBuildExistsForm(c *call) int {
	b, code := c.readerUnblockBoard(readerBuildExists, "<repo-dir> <slug>", readerUnblockPairs)
	if code != 0 {
		return code
	}
	if !b.BuildExists(c.args[0], c.args[1]) {
		return readerUnblockNone
	}
	return 0
}

// readerClashParentForm is `_reader clash-parent <story file>`, which bash's clash_parent
// ran (the story entry reads it in process): unblock.Board's ClashParent, with stack_on_clash on, the
// one story the ready story starts stacked on in place of waiting for it to merge, and a LF, exiting
// 0. With none it prints nothing and exits readerUnblockNone. A board it cannot read is none too, so
// the story waits as with the setting off, after a line on stderr saying why. It writes nothing. Any
// other number of arguments, or a bad bound, exits exitUsage with one line.
func readerClashParentForm(c *call) int {
	b, code := c.readerUnblockBoard(readerClashParent, "<story file>", 1)
	if code != 0 {
		return code
	}
	on, err := b.ClashParent(c.args[0])
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _reader "+readerClashParent+": "+err.Error())
		return readerUnblockNone
	}
	if on == "" {
		return readerUnblockNone
	}
	return c.readerUnblockSay(readerClashParent, on)
}

// readerUnblockBoard checks the form's argument count, n, and gives unblockBoard, or the exit of a
// call that failed after its line.
func (c *call) readerUnblockBoard(form, usage string, n int) (b unblock.Board, code int) {
	if len(c.args) != n {
		return b, c.die(exitUsage, "_reader "+form+" takes "+usage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	b, err := c.unblockBoard()
	if err != nil {
		return b, c.die(exitUsage, "_reader "+form+": "+err.Error())
	}
	return b, 0
}

// readerUnblockSay prints line and a LF, exiting 0, or 1 when stdout does not take it.
func (c *call) readerUnblockSay(form, line string) int {
	if _, err := io.WriteString(c.stdout, line+"\n"); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	return 0
}
