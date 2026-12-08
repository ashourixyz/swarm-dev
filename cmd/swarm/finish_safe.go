package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/finishsafe"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// finishSafeGitBound bounds _finish-safe's one git status.
const finishSafeGitBound = 30 * time.Second

// finishSafeFail is _finish-safe's exit when the file did not move: delete_item then stops, as a
// failed rm stopped it.
const finishSafeFail = 1

func init() {
	// delete_item (bin/lib/board.sh) runs it on a board outside the repo, in place of rm.
	register("_finish-safe", entry{needsFrame: true, run: func(c *call) int { return finishSafeCmd(c, git.Repo{}) }})
}

// finishSafeCmd is the _finish-safe entry, which delete_item runs as `binary_run _finish-safe <file>`.
// It moves <file> into the done folder beside it (finishsafe.Move) and prints finishsafe's moved:
// line. On a failure nothing moves, and it exits finishSafeFail with one line. With any other number
// of arguments it exits exitUsage with one line.
func finishSafeCmd(c *call, repo iface.Repo) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_finish-safe takes <file>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	got, err := finishsafe.Move(c.store, repo, finishsafe.Input{Board: c.frame.board, File: c.args[0], Bound: finishSafeGitBound})
	if err != nil {
		return c.die(finishSafeFail, "_finish-safe: "+err.Error())
	}
	// The move is done: a stdout that fails to take the line cannot undo it.
	_, _ = fmt.Fprintln(c.stdout, got.Line())
	return 0
}
