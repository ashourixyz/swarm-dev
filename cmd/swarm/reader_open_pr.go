package main

import (
	"errors"
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/unblock"
)

// readerOpenPRParentForm is the form's name.
const readerOpenPRParentForm = "parent-branch"

func init() {
	registerReader(readerOpenPRParentForm, readerForm{run: readerOpenPRParent})
}

// readerOpenPRParent is `_reader parent-branch <repo-dir> <slug>`, which bash's stack_start
// ran for each parent of a stacked story (the story entry reads it in process): unblock.Board's ParentBranch, the
// parent's open PR and its head branch as `<PR URL> <branch>` and a LF, exiting 0. With no open PR
// it prints nothing and exits readerUnblockNone, as open_pr failed. When the parent's PRs cannot be
// told apart (a read that fails, or the newest two opened in the same second), it prints one line on
// stderr naming every PR it found and exits readerUnblockNone too. It writes nothing. Any other number
// of arguments, or a bad bound, exits exitUsage with one line.
func readerOpenPRParent(c *call) int {
	b, code := c.readerUnblockBoard(readerOpenPRParentForm, "<repo-dir> <slug>", readerUnblockPairs)
	if code != 0 {
		return code
	}
	got, err := b.ParentBranch(c.args[0], c.args[1])
	if errors.Is(err, unblock.ErrNoOpenPR) {
		return readerUnblockNone
	}
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _reader "+readerOpenPRParentForm+": "+err.Error())
		return readerUnblockNone
	}
	return c.readerUnblockSay(readerOpenPRParentForm, got.URL+" "+got.Branch)
}
