package frontmatter

// drop.go is bin/lib/board.sh's state_drop and delete_item, which the binary's _state-drop entry runs:
// an item's board state removed, and with DeleteItem its file taken off the board too.

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// The parts of the paths drop.go names.
const (
	// escalatedDir is escalated_file's folder under PROJECT_DIR (bash's, once): where
	// internal/leadblock's Block writes the lead's block for a story.
	escalatedDir = "/.swarm/escalated/"
	// hldDir is the board's HLD folder, whose files DeleteItem takes as well; they have no state file.
	hldDir = "hld"
	// deletedPrefix starts the line DeleteItem gives for a file it deleted, as delete_item echoed it.
	deletedPrefix = "deleted: "
)

// Move takes an item file off a board outside the project's repo in place of deleting it, as the
// binary wires finishsafe.Move, and gives the line that says where it went. On an error nothing moved.
type Move func(item string) (line string, err error)

// EscalatedFile is escalated_file <slug>: PROJECT_DIR/.swarm/escalated/<slug>, where lead_block writes
// the lead's block for the story <slug>.
func (r Reader) EscalatedFile(slug string) string { return r.ProjectDir + escalatedDir + slug }

// dropItem splits item as state_name does: the board folder it is right under (stories, epics or hld),
// compared as a string, never cleaned, and its slug, the name without .md. ok is false for any other
// file, and for a slug of "", "." or "..", which as a path would name the folder itself or the one
// above it: so no drop reaches past the item's own state, where bash's rm -rf would have.
func (r Reader) dropItem(item string) (folder, slug string, ok bool) {
	dir, name := cutLast(item)
	slug, ok = strings.CutSuffix(name, itemSuffix)
	if !ok || slug == "" || slug == "." || slug == ".." {
		return "", "", false
	}
	for _, f := range []string{storiesDir, epicsDir, hldDir} {
		if dir == r.Board+"/"+f {
			return f, slug, true
		}
	}
	return "", "", false
}

// Drop is state_drop <item>: for a story or epic file on the board, which may be gone, it removes its
// state file (PROJECT_DIR/.swarm/board-state/<stories|epics>/<slug>) and the item's lock beside it,
// each with everything under it as rm -rf does, then, for a story, its escalated block (EscalatedFile),
// so a later item with the slug starts with no state. Each one missing is skipped. Any other file has
// no state, and Drop does nothing. It takes no lock, as bash's did not. It stops at the first step that
// fails, giving the os error; a state file and lock it could not both remove keep the block.
func (w Writer) Drop(item string) error {
	folder, slug, ok := w.dropItem(item)
	if !ok || folder == hldDir {
		return nil
	}
	state := w.ProjectDir + stateDir + "/" + folder + "/" + slug
	if err := errors.Join(w.Store.RemoveAll(state), w.Store.RemoveAll(state+writerLockSuffix)); err != nil {
		return err
	}
	if folder != storiesDir {
		return nil
	}
	if err := w.Store.Remove(w.EscalatedFile(slug)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// DeleteItem is delete_item <item>: it takes a story, epic or HLD file off the board and drops its state
// (Drop). With move nil (a board in the project's repo), it drops the state, then deletes the file, and
// gives `deleted: <item>`. Otherwise move takes the file off first, and the state goes only once it has:
// a file that does not move keeps its state. Then it gives move's line, with Drop's error when the drop
// after it failed. It refuses a file that is not right under the board's stories/, epics/ or hld/ with
// a .md name, touching nothing, as finishsafe.Move refuses one.
func (w Writer) DeleteItem(item string, move Move) (line string, err error) {
	if _, _, ok := w.dropItem(item); !ok {
		return "", fmt.Errorf("%s is no story, epic or HLD file of the board %s", item, w.Board)
	}
	if move == nil {
		if err := w.Drop(item); err != nil {
			return "", err
		}
		if err := w.Store.Remove(item); err != nil {
			return "", err
		}
		return deletedPrefix + item, nil
	}
	if line, err = move(item); err != nil {
		return "", err
	}
	return line, w.Drop(item)
}
