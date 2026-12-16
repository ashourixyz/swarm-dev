package frontmatter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// dropProject is a temp project with its board in docs/, and a Writer over it with the real store.
type dropProject struct {
	t     *testing.T
	dir   string
	board string
	w     Writer
}

func newDropProject(t *testing.T) dropProject {
	t.Helper()
	dir := t.TempDir()
	board := filepath.Join(dir, "docs")
	return dropProject{t: t, dir: dir, board: board, w: Writer{Reader: Reader{Store: store.Files{}, Board: board, ProjectDir: dir}}}
}

// write makes the file at rel under the project, and its folders.
func (p dropProject) write(rel, text string) string {
	p.t.Helper()
	path := filepath.Join(p.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
	return path
}

// state makes slug's state file under <folder>, its lock folder with a holder file as a writer leaves
// it, and for a story its escalated block. It gives the three paths.
func (p dropProject) state(folder, slug string) (state, lock, block string) {
	p.t.Helper()
	state = p.write(".swarm/board-state/"+folder+"/"+slug, "status: ready\nstatus@base: blocked\n")
	lock = state + ".lock"
	p.write(".swarm/board-state/"+folder+"/"+slug+".lock/holder", "1 2026-12-16T10:00:00Z review "+slug+"\n")
	block = p.write(".swarm/escalated/"+slug, "the escalated block\n")
	return state, lock, block
}

// dropThere reports whether anything is at path, a symlink not followed.
func dropThere(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

// If Drop kept the state file, the lock (with its holder file inside) or a story's escalated block, a
// later story with the slug would start with the dropped one's status or block; if it reached another
// story's, that story would lose its state: this goes red. The item file is gone, as reconcile drops
// the state of a story a pull deleted.
func TestDropRemovesAStorysStateLockAndBlockAndNoOthers(t *testing.T) {
	p := newDropProject(t)
	state, lock, block := p.state(storiesDir, "s")
	otherState, otherLock, otherBlock := p.state(storiesDir, "t")
	if err := p.w.Drop(filepath.Join(p.board, "stories", "s.md")); err != nil {
		t.Fatalf("Drop = %v, want nil", err)
	}
	for _, path := range []string{state, lock, block} {
		if dropThere(t, path) {
			t.Errorf("%s is still there after Drop; want it gone", path)
		}
	}
	for _, path := range []string{otherState, otherLock, otherBlock} {
		if !dropThere(t, path) {
			t.Errorf("%s, story t's, is gone after s's Drop; want it kept", path)
		}
	}
}

// If Drop took an epic's slug as a story's, it would remove the escalated block of a story that shares
// the slug: this goes red.
func TestDropOfAnEpicKeepsTheEscalatedBlock(t *testing.T) {
	p := newDropProject(t)
	state, lock, block := p.state(epicsDir, "e")
	if err := p.w.Drop(filepath.Join(p.board, "epics", "e.md")); err != nil {
		t.Fatalf("Drop = %v, want nil", err)
	}
	if dropThere(t, state) || dropThere(t, lock) {
		t.Errorf("the epic's state file or lock is still there after Drop; want both gone")
	}
	if !dropThere(t, block) {
		t.Errorf("%s is gone after an epic's Drop; want it kept", block)
	}
}

// A file that is no story or epic right under the board has no state, so Drop removes nothing. If it
// read a name whose slug is "" or ".." as one, its rm -rf would take every story's state, or the whole
// board-state folder: this goes red.
func TestDropOfAnyOtherFileRemovesNothing(t *testing.T) {
	p := newDropProject(t)
	state, lock, block := p.state(storiesDir, "s")
	items := []string{
		filepath.Join(p.board, "hld", "s.md"),
		filepath.Join(p.board, "stories", "s.txt"),
		filepath.Join(p.board, "stories", "done", "s.md"),
		p.board + "/stories/./s.md",
		filepath.Join(p.dir, "other", "stories", "s.md"),
		filepath.Join(p.board, "stories", ".md"),
		filepath.Join(p.board, "stories", "..md"),
		filepath.Join(p.board, "stories", "...md"),
	}
	for _, item := range items {
		if err := p.w.Drop(item); err != nil {
			t.Errorf("Drop(%s) = %v, want nil", item, err)
		}
	}
	for _, path := range []string{state, lock, block, filepath.Join(p.dir, ".swarm", "board-state", "stories")} {
		if !dropThere(t, path) {
			t.Errorf("%s is gone after Drop of files with no state; want it kept", path)
		}
	}
}

// If Drop went on past a state file it could not remove, the story would lose its escalated block and
// keep a state that says otherwise; if it hid the error, its caller would not stop: this goes red.
func TestDropStopsWhenTheStateCannotGo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes a file from a folder it may not write")
	}
	p := newDropProject(t)
	state, _, block := p.state(storiesDir, "s")
	dir := filepath.Dir(state)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if err := p.w.Drop(filepath.Join(p.board, "stories", "s.md")); err == nil {
		t.Errorf("Drop with %s read-only = nil, want the remove's error", dir)
	}
	if !dropThere(t, state) || !dropThere(t, block) {
		t.Errorf("after a failed Drop, the state file or the escalated block is gone; want both kept")
	}
}

// On a board in the repo (no move), if DeleteItem kept the file or the state, or gave another line,
// reconcile and retire_fixes would leave the story on the board or its state behind: this goes red.
func TestDeleteItemInTheRepoDropsTheStateThenDeletesTheFile(t *testing.T) {
	p := newDropProject(t)
	item := p.write("docs/stories/s.md", "---\nstatus: review\n---\n# s\n")
	state, lock, block := p.state(storiesDir, "s")
	line, err := p.w.DeleteItem(item, nil)
	if err != nil || line != "deleted: "+item {
		t.Fatalf("DeleteItem = %q, %v; want %q and nil", line, err, "deleted: "+item)
	}
	for _, path := range []string{item, state, lock, block} {
		if dropThere(t, path) {
			t.Errorf("%s is still there after DeleteItem; want it gone", path)
		}
	}
}

// delete_item's rm had no -f: a file that is already gone fails, after its state went. If DeleteItem
// passed it, a caller would log a delete that did not happen: this goes red.
func TestDeleteItemInTheRepoFailsOnAFileThatIsGone(t *testing.T) {
	p := newDropProject(t)
	state, _, _ := p.state(storiesDir, "s")
	line, err := p.w.DeleteItem(filepath.Join(p.board, "stories", "s.md"), nil)
	if err == nil || line != "" {
		t.Errorf("DeleteItem of a gone file = %q, %v; want no line and an error", line, err)
	}
	if dropThere(t, state) {
		t.Errorf("%s is still there; want it dropped before the delete, as delete_item did", state)
	}
}

// On a board outside the repo, the file moves first and the state goes only once it has. If DeleteItem
// dropped the state before the move, a move that fails would leave a story on the board with no state;
// if it dropped none after it, a later story with the slug would read the old one's: this goes red.
func TestDeleteItemOutsideTheRepoMovesThenDrops(t *testing.T) {
	p := newDropProject(t)
	item := p.write("docs/stories/s.md", "---\nstatus: review\n---\n# s\n")
	state, lock, block := p.state(storiesDir, "s")
	stateAtMove := false
	line, err := p.w.DeleteItem(item, func(got string) (string, error) {
		stateAtMove = dropThere(t, state)
		return "moved: " + got + " -> elsewhere", nil
	})
	if err != nil || line != "moved: "+item+" -> elsewhere" {
		t.Fatalf("DeleteItem = %q, %v; want the move's line and nil", line, err)
	}
	if !stateAtMove {
		t.Errorf("the state file was gone when the move ran; want it dropped only after the move")
	}
	for _, path := range []string{state, lock, block} {
		if dropThere(t, path) {
			t.Errorf("%s is still there after DeleteItem; want it gone", path)
		}
	}
	errMove := errors.New("cannot move")
	state, _, block = p.state(storiesDir, "s")
	line, err = p.w.DeleteItem(item, func(string) (string, error) { return "", errMove })
	if !errors.Is(err, errMove) || line != "" {
		t.Errorf("DeleteItem with a failed move = %q, %v; want no line and the move's error", line, err)
	}
	if !dropThere(t, state) || !dropThere(t, block) {
		t.Errorf("after a failed move, the state file or the escalated block is gone; want both kept")
	}
}

// If DeleteItem took a file that is no story, epic or HLD of the board, `_state-drop --item` run by hand
// would delete any file its user may: this goes red.
func TestDeleteItemRefusesAFileOffTheBoard(t *testing.T) {
	p := newDropProject(t)
	file := p.write("notes/s.md", "notes\n")
	moved := false
	for _, move := range []Move{nil, func(string) (string, error) { moved = true; return "moved", nil }} {
		if line, err := p.w.DeleteItem(file, move); err == nil || line != "" {
			t.Errorf("DeleteItem(%s) = %q, %v; want no line and an error", file, line, err)
		}
	}
	if moved || !dropThere(t, file) {
		t.Errorf("a file off the board was moved or deleted; want it left as it was")
	}
}
