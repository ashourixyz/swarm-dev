// Package finishsafe takes a story, epic or HLD file off a board outside the project's repo without
// losing it: it moves the file into a done folder beside it, where no board reader looks, in place of
// deleting it, and the moved file says `status: done`. bash's delete_item (bin/lib/board.sh) runs it through the binary's _state-drop --item
// entry (cmd/swarm/state_drop.go), for finish, drop, reconcile and a retired fix-main story. A board in the repo never comes here: git
// keeps the file there, as its board PR deletes it.
package finishsafe

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// doneDir is the folder under stories/, epics/ or hld/ that holds the files taken off the board.
const doneDir = "done"

// itemExt is the extension of every story, epic and HLD file.
const itemExt = ".md"

// maxNames is how many names Move tries in the done folder before it gives up: <slug>.md, then
// <slug>.2.md and on. A slug has no dot, so no other slug's file takes one of these names.
const maxNames = 1000

// fmDelimiter is the line that opens and closes a file's front matter, as internal/frontmatter reads it.
const fmDelimiter = "---"

// statusPrefix starts a front-matter status line, and doneStatus is the one the moved file gets: the
// board's live status lives in the item's state file, which delete_item drops after the move.
const (
	statusPrefix = "status:"
	doneStatus   = "status: done"
)

// notRepo is the text git prints when the folder it runs in is no git checkout.
const notRepo = "not a git repository"

// itemDirs are the board's folders whose files Move takes: a file anywhere else is refused.
var itemDirs = []string{"stories", "epics", "hld"}

// Edits says what git knows of the file's edits before the move.
type Edits int

// The answers git can give.
const (
	NoEdits     Edits = iota // the folder is no git checkout, or git has committed every edit
	Uncommitted              // git has not committed the file as it is: modified, staged, untracked or ignored
	Unknown                  // git ran but failed, or ran past its bound, so nobody knows
)

// Input is one move.
type Input struct {
	Board string        // the board's folder, as bin/swarm.sh's BOARD gives it
	File  string        // the file to take off, <Board>/stories/<slug>.md, epics/ or hld/
	Bound time.Duration // how long git status may run
}

// Result is one move that happened.
type Result struct {
	From, To string
	Edits    Edits
	Why      string // for Unknown: what git said, or why it could not run
}

// Line is the line delete_item prints in place of its old `deleted: <file>`: `moved: <from> -> <to>`,
// and a note when the file had edits git had not committed, or when git could not say.
func (r Result) Line() string {
	line := "moved: " + r.From + " -> " + r.To
	switch r.Edits {
	case Uncommitted:
		line += " (it had edits git has not committed: the moved file holds them)"
	case Unknown:
		line += " (git could not say whether it had edits not yet committed: " + r.Why + ")"
	}
	return line
}

// Move moves in.File to <its folder>/done/<slug>.md, or <slug>.<n>.md when that name is taken, so no
// earlier record is written over. The moved file says `status: done` in its front matter (markDone),
// as the item's state file, which held its live status, goes once it has moved; every other byte, its
// mode and its times are as they were. It writes the new file (fill), then removes the old one. It asks git
// first whether the file has edits git has not committed, so Line can say the moved file is the
// record. It refuses a file that is not a .md file right under the board's stories/, epics/ or hld/,
// a missing one and a symlink: a moved relative link would point somewhere else, and git status on
// the link says nothing of its target's edits. On an error nothing has moved: the new file is removed
// again, and the old one stays as it was.
func Move(st iface.Store, repo iface.Repo, in Input) (Result, error) {
	dir, name := filepath.Split(in.File)
	dir = filepath.Clean(dir)
	slug, ok := strings.CutSuffix(name, itemExt)
	if !ok || slug == "" || !boardFolder(in.Board, dir) {
		return Result{}, fmt.Errorf("%s is no story, epic or HLD file of the board %s", in.File, in.Board)
	}
	info, err := st.Lstat(in.File)
	switch {
	case err != nil:
		return Result{}, fmt.Errorf("cannot read %s: %w", in.File, err)
	case info.Mode()&fs.ModeSymlink != 0:
		return Result{}, fmt.Errorf("%s is a symlink, so moving it would not keep the record; "+
			"copy the file it points to into %s by hand and remove the link", in.File, filepath.Join(dir, doneDir))
	case !info.Mode().IsRegular():
		return Result{}, fmt.Errorf("%s is no regular file", in.File)
	}
	edits, why := askGit(repo, dir, name, in.Bound)
	data, err := st.ReadFile(in.File)
	if err != nil {
		return Result{}, fmt.Errorf("cannot read %s: %w", in.File, err)
	}
	done := filepath.Join(dir, doneDir)
	if err := st.MkdirAll(done); err != nil {
		return Result{}, fmt.Errorf("cannot make %s: %w", done, err)
	}
	to, err := claim(st, done, slug)
	if err != nil {
		return Result{}, err
	}
	if err := fill(st, in.File, to, markDone(data)); err != nil {
		_ = st.Remove(to) // the new copy; the file is still where it was
		return Result{}, err
	}
	if err := st.Remove(in.File); err != nil {
		_ = st.Remove(to) // the new copy; the file is still where it was
		return Result{}, fmt.Errorf("cannot move %s to %s: %w", in.File, to, err)
	}
	return Result{From: in.File, To: to, Edits: edits, Why: why}, nil
}

// markDone gives data with its front matter saying `status: done`. The front matter is the lines
// after the first line that is exactly ---, up to the next such line, as internal/frontmatter reads
// it. The first status: line there becomes `status: done`, keeping its newline; with none, the line
// goes right after the opening ---. A file with no --- line gets a front matter at its top holding
// only that line. Every other byte stays as it was.
func markDone(data []byte) []byte {
	open := -1 // the offset just past the opening --- line
	for at := 0; at < len(data); {
		end := len(data)
		if i := bytes.IndexByte(data[at:], '\n'); i >= 0 {
			end = at + i
		}
		text := data[at:end]
		switch {
		case string(text) == fmDelimiter && open < 0:
			open = min(end+1, len(data))
		case string(text) == fmDelimiter:
			return markDoneInsert(data, open)
		case open >= 0 && bytes.HasPrefix(text, []byte(statusPrefix)):
			return slices.Concat(data[:at], []byte(doneStatus), data[end:])
		}
		at = end + 1
	}
	if open < 0 {
		return slices.Concat([]byte(fmDelimiter+"\n"+doneStatus+"\n"+fmDelimiter+"\n"), data)
	}
	return markDoneInsert(data, open)
}

// markDoneInsert puts `status: done` and a newline into data at offset at, the start of the line after
// the opening ---, with a newline before it when that --- line has none (it ends the file).
func markDoneInsert(data []byte, at int) []byte {
	line := doneStatus + "\n"
	if data[at-1] != '\n' {
		line = "\n" + line
	}
	return slices.Concat(data[:at], []byte(line), data[at:])
}

// boardFolder reports whether dir is the board's stories/, epics/ or hld/ folder.
func boardFolder(board, dir string) bool {
	for _, d := range itemDirs {
		if dir == filepath.Join(board, d) {
			return true
		}
	}
	return false
}

// fill makes the empty file to hold data, then gives it from's mode and times. It writes data
// through a temp file that only its owner may read (WriteAtomic), renamed over to, so a story others
// may not read is never readable by them in done/, even for a moment, and a read-only story is
// written all the same, its mode given once the bytes are in.
func fill(st iface.Store, from, to string, data []byte) error {
	if err := st.WriteAtomic(to, data); err != nil {
		return fmt.Errorf("cannot write %s: %w", to, err)
	}
	if err := st.KeepMeta(from, to); err != nil {
		return fmt.Errorf("cannot give %s the mode and times of %s: %w", to, from, err)
	}
	return nil
}

// claim makes an empty file at the first free name in done, so no earlier record is written over,
// and gives that name.
func claim(st iface.Store, done, slug string) (string, error) {
	for n := 1; n <= maxNames; n++ {
		name := slug + itemExt
		if n > 1 {
			name = slug + "." + strconv.Itoa(n) + itemExt
		}
		p := filepath.Join(done, name)
		err := st.CreateExclusive(p, nil)
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("cannot make %s: %w", p, err)
		}
	}
	return "", fmt.Errorf("%s already holds %d files for %s", done, maxNames, slug)
}

// askGit runs git status on name in dir. Any line it prints means git has not committed the file as
// it is; that git is not ignoring nor tracking it counts too, as does a file git ignores, since git
// keeps no copy of either. A folder that is no git checkout has nothing to say.
func askGit(repo iface.Repo, dir, name string, bound time.Duration) (Edits, string) {
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: bound,
		Args: []string{"status", "--porcelain", "--untracked-files=all", "--ignored=matching", "--", name}})
	switch {
	case err != nil:
		return Unknown, err.Error()
	case got.TimedOut:
		return Unknown, "git status ran past " + bound.String()
	case got.Code == 0 && strings.TrimSpace(got.Stdout) != "":
		return Uncommitted, ""
	case got.Code == 0, strings.Contains(got.Stderr, notRepo):
		return NoEdits, ""
	}
	first, _, _ := strings.Cut(strings.TrimSpace(got.Stderr), "\n")
	return Unknown, "git status exited " + strconv.Itoa(got.Code) + ": " + first
}
