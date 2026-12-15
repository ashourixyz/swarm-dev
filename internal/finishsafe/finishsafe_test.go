package finishsafe

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// finishsafeTestBound is the git bound each test move passes; the stub repo never runs git.
const finishsafeTestBound = time.Second

// finishsafeTestMode is the mode each test story is given, so a moved file that lost it shows.
const finishsafeTestMode = 0o640

// finishsafeTestTime is the modification time each test story is given, so a moved file that lost it
// shows.
var finishsafeTestTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// finishsafeTestRepo answers every git status as git does outside a checkout.
type finishsafeTestRepo struct{ iface.Repo }

func (finishsafeTestRepo) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Code: 128, Stderr: "fatal: " + notRepo + " (or any of the parent directories): .git\n"}, nil
}

// finishsafeTestFailing is the real store with a Remove of one path that fails.
type finishsafeTestFailing struct {
	store.Files
	failRemove string
}

var errFinishsafeTestRemove = errors.New("remove refused by the test")

func (s finishsafeTestFailing) Remove(path string) error {
	if path == s.failRemove {
		return errFinishsafeTestRemove
	}
	return s.Files.Remove(path)
}

// finishsafeTestWatch is the real store that, after each write into a folder, records the mode of
// every file there that holds bytes, by name.
type finishsafeTestWatch struct {
	store.Files
	t     *testing.T
	modes map[string]os.FileMode
}

func (s finishsafeTestWatch) record(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		s.t.Errorf("ReadDir(%s) = %v", dir, err)
		return
	}
	for _, e := range entries {
		info, err := os.Stat(filepath.Join(dir, e.Name()))
		if err == nil && info.Size() > 0 {
			s.modes[e.Name()] = info.Mode().Perm()
		}
	}
}

func (s finishsafeTestWatch) WriteAtomic(path string, data []byte) error {
	defer s.record(filepath.Dir(path))
	return s.Files.WriteAtomic(path, data)
}

func (s finishsafeTestWatch) WriteFile(path string, data []byte) error {
	defer s.record(filepath.Dir(path))
	return s.Files.WriteFile(path, data)
}

func (s finishsafeTestWatch) CreateExclusive(path string, data []byte) error {
	defer s.record(filepath.Dir(path))
	return s.Files.CreateExclusive(path, data)
}

// finishsafeTestStory writes body to <board>/stories/s.md at finishsafeTestMode, and gives the board
// and the file.
func finishsafeTestStory(t *testing.T, body string) (board, file string) {
	t.Helper()
	return finishsafeTestStoryAt(t, body, finishsafeTestMode)
}

// finishsafeTestStoryAt writes body to <board>/stories/s.md at mode, and gives the board and the file.
func finishsafeTestStoryAt(t *testing.T, body string, mode os.FileMode) (board, file string) {
	t.Helper()
	board = t.TempDir()
	file = filepath.Join(board, "stories", "s.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, finishsafeTestTime, finishsafeTestTime); err != nil {
		t.Fatal(err)
	}
	return board, file
}

// If Move renames the file as it is again, a story reconcile finishes keeps `status: review` in
// done/ and its done is lost; if it rewrites more than the status line, or drops the mode, the record
// changes. Each case goes red then.
func TestMoveWritesStatusDone(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"a status: review line is replaced, the body's status: line kept",
			"---\nstatus: review\nprs: [https://github.com/o/r/pull/1]\n---\n\n# s\n\nstatus: a body line\n",
			"---\nstatus: done\nprs: [https://github.com/o/r/pull/1]\n---\n\n# s\n\nstatus: a body line\n"},
		{"a status: line with no space and no trailing newline is replaced",
			"---\nkind: code\nstatus:blocked",
			"---\nkind: code\nstatus: done"},
		{"a front matter with no status: line gets one after its opening ---",
			"---\nkind: code\n---\n\n# s\nstatus: review\n",
			"---\nstatus: done\nkind: code\n---\n\n# s\nstatus: review\n"},
		{"an opening --- that ends the file gets the line after a newline",
			"---",
			"---\nstatus: done\n"},
		{"a file with no front matter gets one at its top",
			"# s\n\nNo front matter.\n",
			"---\nstatus: done\n---\n# s\n\nNo front matter.\n"},
		{"a file already done is as it was",
			"---\nstatus: done\n---\n# s\n",
			"---\nstatus: done\n---\n# s\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			board, file := finishsafeTestStory(t, c.body)
			got, err := Move(store.Files{}, finishsafeTestRepo{}, Input{Board: board, File: file, Bound: finishsafeTestBound})
			if err != nil {
				t.Fatalf("Move = %v, want nil", err)
			}
			to := filepath.Join(board, "stories", doneDir, "s.md")
			if got.To != to || got.Edits != NoEdits {
				t.Errorf("Move = %+v, want To %s and NoEdits", got, to)
			}
			moved, err := os.ReadFile(to)
			if err != nil {
				t.Fatal(err)
			}
			if string(moved) != c.want {
				t.Errorf("done/s.md holds %q, want %q", moved, c.want)
			}
			if info, err := os.Stat(to); err != nil || info.Mode().Perm() != finishsafeTestMode || !info.ModTime().Equal(finishsafeTestTime) {
				t.Errorf("done/s.md stat = %v, %v; want mode %o and mtime %s", info, err, finishsafeTestMode, finishsafeTestTime)
			}
			if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("stories/s.md after Move: Lstat err = %v, want it gone", err)
			}
		})
	}
}

// If a Move whose remove of the old file fails leaves its new copy in done/, the story is in two
// places, and the next finish files a second record; if it loses the error, delete_item drops the
// state of a story still on the board. This goes red then.
func TestMoveThatCannotRemoveTheOldFileLeavesNoCopy(t *testing.T) {
	body := "---\nstatus: review\n---\n# s\n"
	board, file := finishsafeTestStory(t, body)
	_, err := Move(finishsafeTestFailing{failRemove: file}, finishsafeTestRepo{}, Input{Board: board, File: file, Bound: finishsafeTestBound})
	if !errors.Is(err, errFinishsafeTestRemove) {
		t.Fatalf("Move = %v, want the remove's error", err)
	}
	if kept, err := os.ReadFile(file); err != nil || string(kept) != body {
		t.Errorf("stories/s.md after a failed Move = %q, %v; want %q as it was", kept, err, body)
	}
	if _, err := os.Lstat(filepath.Join(board, "stories", doneDir, "s.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("done/s.md after a failed Move: Lstat err = %v, want no copy", err)
	}
}

// If Move writes the story's bytes into done/ in a file others may read before it gives the copy the
// story's mode, a story only its owner and group may read is readable by everyone there for a moment,
// as a new file starts at 0644 less the umask. This goes red then.
func TestMoveWritesTheCopyOnlyItsOwnerMayRead(t *testing.T) {
	board, file := finishsafeTestStory(t, "---\nstatus: review\n---\n# s\n")
	watch := finishsafeTestWatch{t: t, modes: map[string]os.FileMode{}}
	if _, err := Move(watch, finishsafeTestRepo{}, Input{Board: board, File: file, Bound: finishsafeTestBound}); err != nil {
		t.Fatalf("Move = %v, want nil", err)
	}
	if len(watch.modes) == 0 {
		t.Fatal("no write into done/ gave a file bytes; the watch saw nothing")
	}
	for name, mode := range watch.modes {
		if mode&0o077 != 0 {
			t.Errorf("done/%s held the story's bytes at mode %o, which others may read; want 0600 until the move is done", name, mode)
		}
	}
}

// If Move gives the copy a read-only story's mode before it writes the bytes, the write fails and a
// read-only story can no longer be finished, as it could when Move renamed it. This goes red then.
func TestMoveTakesAReadOnlyStory(t *testing.T) {
	const readOnly = 0o444
	body := "---\nstatus: review\n---\n# s\n"
	board, file := finishsafeTestStoryAt(t, body, readOnly)
	got, err := Move(store.Files{}, finishsafeTestRepo{}, Input{Board: board, File: file, Bound: finishsafeTestBound})
	if err != nil {
		t.Fatalf("Move of a %o story = %v, want nil", readOnly, err)
	}
	moved, err := os.ReadFile(got.To)
	if err != nil || string(moved) != "---\nstatus: done\n---\n# s\n" {
		t.Errorf("done/s.md = %q, %v; want the story with status: done", moved, err)
	}
	if info, err := os.Stat(got.To); err != nil || info.Mode().Perm() != readOnly {
		t.Errorf("done/s.md stat = %v, %v; want mode %o", info, err, readOnly)
	}
}
