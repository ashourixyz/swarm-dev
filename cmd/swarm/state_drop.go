package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/finishsafe"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// stateDropName is the entry's name.
	stateDropName = "_state-drop"
	// stateDropItemFlag, first, makes it delete_item: the item's file goes too.
	stateDropItemFlag = "--item"
	// stateDropFailed is the exit of a drop or delete that failed or was refused: state_drop and
	// delete_item then stop the shell, as die does.
	stateDropFailed = 1
	// stateDropUsage starts the line a call with the wrong arguments prints.
	stateDropUsage = stateDropName + " takes [" + stateDropItemFlag + "] <file>"
	// stateDropGitBound bounds the one git status --item runs on a board outside the repo
	// (finishsafe.Move), to say whether the moved file had edits git had not committed.
	stateDropGitBound = 30 * time.Second
)

func init() {
	// state_drop and delete_item (bin/lib/board.sh) run it, so dropping an item's board state has one
	// copy, internal/frontmatter's Drop. It stays out of READ_ONLY_COMMANDS: run by hand, it deletes.
	register(stateDropName, entry{needsFrame: true, run: func(c *call) int { return stateDrop(c, git.Repo{}) }})
}

// stateDrop is the _state-drop entry. state_drop runs it as `binary_run _state-drop <file>`:
// frontmatter.Writer's Drop over the frame's board and project, the item's state file, its lock and a
// story's escalated block removed. delete_item runs it as `binary_run _state-drop --item <file>`:
// frontmatter.Writer's DeleteItem, which on a board in the repo (the frame's boardInRepo) drops the
// state, deletes the file and prints `deleted: <file>`, and on one outside it moves the file into done/
// beside it (stateDropMove), prints finishsafe's moved: line, then drops the state. A drop or delete
// that failed exits stateDropFailed with one line, after the moved: line when the file had moved. With
// no <file>, or more than one, it exits exitUsage with one line.
func stateDrop(c *call, repo iface.Repo) int {
	args := c.args
	item := len(args) > 0 && args[0] == stateDropItemFlag
	if item {
		args = args[1:]
	}
	if len(args) != 1 {
		return c.die(exitUsage, stateDropUsage+", and was given "+strconv.Itoa(len(args))+" <file> argument(s)")
	}
	w := frontmatter.Writer{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}}
	if !item {
		if err := w.Drop(args[0]); err != nil {
			return c.die(stateDropFailed, stateDropName+": "+err.Error())
		}
		return 0
	}
	line, err := w.DeleteItem(args[0], c.stateDropMove(repo))
	if line != "" {
		// The file is off the board: a stdout that fails to take the line cannot undo it.
		_, _ = fmt.Fprintln(c.stdout, line)
	}
	if err != nil {
		return c.die(stateDropFailed, stateDropName+": "+err.Error())
	}
	return 0
}

// stateDropMove is DeleteItem's move: nil on a board in the repo, where git keeps the file and the item
// is deleted, and otherwise finishsafe.Move, which moves the file into done/ beside it so the record is
// kept, and its moved: line.
func (c *call) stateDropMove(repo iface.Repo) frontmatter.Move {
	if c.frame.boardInRepo {
		return nil
	}
	return func(item string) (string, error) {
		got, err := finishsafe.Move(c.store, repo, finishsafe.Input{Board: c.frame.board, File: item, Bound: stateDropGitBound})
		if err != nil {
			return "", err
		}
		return got.Line(), nil
	}
}
