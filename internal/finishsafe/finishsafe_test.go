package finishsafe

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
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

// If Move wrote a second record of a slug over the first, said nothing of edits git has not committed
// or named some where there were none, moved a symlink, whose relative target would then be lost, or
// went on past a done folder it cannot make, a row goes red. git is the real one.
func TestMoveNamesAndRefuses(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	const body, moved = "---\nstatus: review\n---\n# s\n", "---\nstatus: done\n---\n# s\n"
	put := func(t *testing.T, path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(t *testing.T, board string) {
		t.Helper()
		for _, args := range [][]string{{"init", "-q"}, {"add", "-A"},
			{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "board"}} {
			if out, err := exec.Command("git", append([]string{"-C", board}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %q: %v\n%s", args, err, out)
			}
		}
	}
	const line = "moved: <board>/stories/s.md -> <board>/stories/done/"
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, board string)
		line  string            // Result.Line(), the board written <board>
		err   string            // a part of the error, with no line
		files map[string]string // each file under the board after, "" for none there
	}{
		{"a second record of the slug", func(t *testing.T, board string) { put(t, board+"/stories/done/s.md", "the first\n") },
			line + "s.2.md", "", map[string]string{"stories/done/s.md": "the first\n", "stories/done/s.2.md": moved, "stories/s.md": ""}},
		{"edits git has not committed", func(t *testing.T, board string) {
			commit(t, board)
			put(t, board+"/stories/s.md", body+"more\n")
		}, line + "s.md (it had edits git has not committed: the moved file holds them)", "", map[string]string{"stories/done/s.md": moved + "more\n"}},
		{"every edit committed", commit, line + "s.md", "", map[string]string{"stories/done/s.md": moved}},
		{"a symlink", func(t *testing.T, board string) {
			put(t, board+"/notes/s.md", body)
			if err := os.Remove(board + "/stories/s.md"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../notes/s.md", board+"/stories/s.md"); err != nil {
				t.Fatal(err)
			}
		}, "", "<board>/stories/s.md is a symlink", map[string]string{"stories/s.md": body, "notes/s.md": body, "stories/done/s.md": ""}},
		{"done is a file", func(t *testing.T, board string) { put(t, board+"/stories/done", "a file\n") },
			"", "cannot make <board>/stories/done: ", map[string]string{"stories/s.md": body, "stories/done": "a file\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			board, file := finishsafeTestStory(t, body)
			tc.setup(t, board)
			got, err := Move(store.Files{}, git.Repo{}, Input{Board: board, File: file, Bound: time.Minute})
			tag := func(s string) string { return strings.ReplaceAll(s, board, "<board>") }
			switch {
			case tc.err == "" && (err != nil || tag(got.Line()) != tc.line):
				t.Errorf("Move = %q, %v; want %q", tag(got.Line()), err, tc.line)
			case tc.err != "" && (err == nil || !strings.Contains(tag(err.Error()), tc.err)):
				t.Errorf("Move = %+v, %v; want an error with %q", got, err, tc.err)
			}
			for name, want := range tc.files {
				held, err := os.ReadFile(filepath.Join(board, name))
				if string(held) != want || (want == "") != (err != nil) {
					t.Errorf("%s holds %q (%v); want %q", name, held, err, want)
				}
			}
			if info, err := os.Lstat(file); tc.name == "a symlink" && (err != nil || info.Mode()&os.ModeSymlink == 0) {
				t.Errorf("stories/s.md is no link any more: %v, %v", info, err)
			}
		})
	}
}
