package leadstop

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The Fresh cases below were recorded on 2026-12-08 from hooks/lead-stop.sh's fresh_step, run by
// GNU bash 3.2.57 on macOS. The recorder sourced the function, wrote each file, dated it with perl's
// utime to the real clock less the age, and stubbed board to print a board folder (or fail). Every
// story, epic and folder of that board was dated 2020, except in the board-newer case, which added
// a story after the file.

// cacheTestNow is the clock every Fresh case reads, a whole second.
var cacheTestNow = time.Unix(1700000100, 0)

// errCacheTestBoard is a board lookup that failed.
var errCacheTestBoard = errors.New("no board_dir")

// cacheTestBoard is a board check that answers newer and err, and records each file it was asked about.
type cacheTestBoard struct {
	newer bool
	err   error
	asked []string
}

func (b *cacheTestBoard) check(file string) (bool, error) {
	b.asked = append(b.asked, file)
	return b.newer, b.err
}

// cacheTestFile writes data to a stop-step file under a new temp dir and dates it to cacheTestNow
// less age. With dir set it makes a folder there in place of the file; with missing, nothing.
type cacheTestFile struct {
	data    string
	age     time.Duration
	dir     bool
	missing bool
}

func (f cacheTestFile) make(t *testing.T) string {
	t.Helper()
	path := StepPath(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	switch {
	case f.missing:
		return path
	case f.dir:
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	default:
		if err := os.WriteFile(path, []byte(f.data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := (store.Files{}).SetModTime(path, cacheTestNow.Add(-f.age)); err != nil {
		t.Fatal(err)
	}
	return path
}

// Each case is a regression Fresh would let through. If the age check dropped its 60 s bound or its
// future bound, a kept collect were reused, the board check's answer or error were ignored, the
// first line were taken without its newline, or the board were asked before the cheap checks, a case
// here goes red.
func TestFreshMatchesFreshStep(t *testing.T) {
	cases := []struct {
		name      string
		file      cacheTestFile
		board     cacheTestBoard
		want      string
		fresh     bool
		wantAsked bool // the board check is asked about the file
	}{
		{name: "59s", file: cacheTestFile{data: "story x\n", age: 59 * time.Second}, want: "story x", fresh: true, wantAsked: true},
		{name: "60s", file: cacheTestFile{data: "story x\n", age: 60 * time.Second}},
		{name: "61s", file: cacheTestFile{data: "story x\n", age: 61 * time.Second}},
		{name: "0s", file: cacheTestFile{data: "story x\n"}, want: "story x", fresh: true, wantAsked: true},
		{name: "future 1s", file: cacheTestFile{data: "story x\n", age: -time.Second}},
		{name: "collect", file: cacheTestFile{data: "collect e\n", age: time.Second}},
		{name: "bare collect", file: cacheTestFile{data: "collect\n", age: time.Second}, want: "collect", fresh: true, wantAsked: true},
		{name: "empty line", file: cacheTestFile{data: "\n", age: time.Second}},
		{name: "empty file", file: cacheTestFile{age: time.Second}},
		{name: "no newline", file: cacheTestFile{data: "story x", age: time.Second}},
		{name: "two lines", file: cacheTestFile{data: "story x\nconduct y\n", age: time.Second}, want: "story x", fresh: true, wantAsked: true},
		{name: "spaces kept", file: cacheTestFile{data: "  story x  \n", age: time.Second}, want: "  story x  ", fresh: true, wantAsked: true},
		{name: "board fails", file: cacheTestFile{data: "story x\n", age: time.Second}, board: cacheTestBoard{err: errCacheTestBoard}, wantAsked: true},
		{name: "board newer", file: cacheTestFile{data: "story x\n", age: 5 * time.Second}, board: cacheTestBoard{newer: true}, wantAsked: true},
		{name: "missing", file: cacheTestFile{missing: true}},
		{name: "a folder", file: cacheTestFile{dir: true, age: time.Second}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := tc.file.make(t)
			board := tc.board
			got, fresh := Cache{Store: store.Files{}, Path: path}.Fresh(cacheTestNow, board.check)
			if got != tc.want || fresh != tc.fresh {
				t.Errorf("Fresh() = %q, %v; fresh_step gave %q, %v", got, fresh, tc.want, tc.fresh)
			}
			var wantAsked []string
			if tc.wantAsked {
				wantAsked = []string{path}
			}
			if !slices.Equal(board.asked, wantAsked) {
				t.Errorf("Fresh asked the board about %q, want %q", board.asked, wantAsked)
			}
		})
	}
}

// If Fresh took the age from the exact times, a file 59.2 s old by the nanosecond but 60 s old by
// whole seconds would be reused where perl's time - stat[9] says 60: this goes red.
func TestFreshAgeIsWholeSeconds(t *testing.T) {
	path := cacheTestFile{data: "story x\n"}.make(t)
	if err := (store.Files{}).SetModTime(path, time.Unix(1700000000, 900_000_000)); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000060, 100_000_000)
	board := cacheTestBoard{}
	if got, fresh := (Cache{Store: store.Files{}, Path: path}).Fresh(now, board.check); fresh {
		t.Errorf("Fresh() = %q, true; want a step 60 whole seconds old not reused", got)
	}
}

// If Fresh or Keep reached the store or the board for the checkout the tests run from, a test run
// would read or write the real project's .swarm: this goes red. The store is nil, so any call
// panics.
func TestForbiddenReadsAndWritesNothing(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("the forbidden checkout reached the store: %v", r)
		}
	}()
	c := Cache{Path: "/nonexistent/.swarm/lead/stop-step", Forbidden: true}
	board := cacheTestBoard{}
	if got, fresh := c.Fresh(cacheTestNow, board.check); got != "" || fresh {
		t.Errorf("Fresh() = %q, %v; want \"\", false", got, fresh)
	}
	if len(board.asked) != 0 {
		t.Errorf("Fresh asked the board about %q for the forbidden checkout", board.asked)
	}
	if err := c.Keep("story k", time.Unix(1700000000, 0)); err != nil {
		t.Errorf("Keep() = %v, want nil, as keep_step returns 0", err)
	}
}

// Recorded on 2026-12-08 from hooks/lead-stop.sh's keep_step and fresh_step, run by GNU bash 3.2.57
// on macOS, with project <root>/x/link/.. and link a symlink to <root>/y/deep. keep_step left the
// step in <root>/y/.swarm/lead/stop-step, the folder the file system gives for that name, and nothing
// else under <root>/x; fresh_step then gave the line. If StepPath or Keep's folder took the .. out
// by its text, the step would be kept in <root>/x/.swarm, another project's: this goes red.
func TestStepPathKeepsAProjectNamedThroughALink(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"x", filepath.Join("y", "deep")} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "y", "deep"), filepath.Join(root, "x", "link")); err != nil {
		t.Fatal(err)
	}
	project := root + "/x/link/.."
	path := StepPath(project)
	if want := root + "/x/link/../.swarm/lead/stop-step"; path != want {
		t.Errorf("StepPath(%s) = %s, want %s, as STOP_STEP has it", project, path, want)
	}
	c := Cache{Store: store.Files{}, Path: path}
	start := cacheTestNow.Add(-5 * time.Second)
	if err := c.Keep("story k", start); err != nil {
		t.Errorf("Keep() = %v, want nil", err)
	}
	kept := filepath.Join(root, "y", ".swarm", "lead", "stop-step")
	if data, err := os.ReadFile(kept); err != nil || string(data) != "story k\n" {
		t.Errorf("%s holds %q, %v; want %q", kept, data, err, "story k\n")
	}
	if got := keepTestEntries(t, filepath.Join(root, "x")); !slices.Equal(got, []string{"link"}) {
		t.Errorf("Keep left %q in %s, want only link", got, filepath.Join(root, "x"))
	}
	board := cacheTestBoard{}
	if got, fresh := c.Fresh(cacheTestNow, board.check); got != "story k" || !fresh {
		t.Errorf("Fresh() = %q, %v; fresh_step gave %q, true", got, fresh, "story k")
	}
}

// keepTestEntries lists dir's names.
func keepTestEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// Recorded from keep_step as above: with no .swarm/lead folder, `keep_step 1700000000` left the
// folder holding only stop-step, its text "story k" and a newline, and its mtime and atime both
// 1700000000. If Keep dated the file to the write, dropped the start's whole second, left its temp
// file or did not make the folder, this goes red.
func TestKeepDatesTheFileToTheStartsSecond(t *testing.T) {
	project := t.TempDir()
	path := StepPath(project)
	start := time.Unix(1700000000, 700_000_000)
	if err := (Cache{Store: store.Files{}, Path: path}).Keep("story k", start); err != nil {
		t.Fatalf("Keep() = %v, want nil", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "story k\n" {
		t.Errorf("the kept file holds %q, %v; want %q", data, err, "story k\n")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Unix(1700000000, 0); !info.ModTime().Equal(want) {
		t.Errorf("the kept file's mtime is %v, want the start's whole second %v", info.ModTime(), want)
	}
	if got := keepTestEntries(t, filepath.Dir(path)); !slices.Equal(got, []string{"stop-step"}) {
		t.Errorf("Keep left %q in the folder, want only stop-step", got)
	}
}

// If Keep kept the old text, the next Fresh would read the old step. If it wrote over the kept file
// in place rather than renaming a new file over it, a stop reading the file as Keep wrote it could
// see part of a line. A hard link to the old file shows which: a rename leaves it the old text, and
// a write in place changes it. Either way this goes red.
func TestKeepReplacesTheKeptStep(t *testing.T) {
	path := cacheTestFile{data: "story old\n", age: time.Second}.make(t)
	old := path + ".old"
	if err := os.Link(path, old); err != nil {
		t.Fatal(err)
	}
	if err := (Cache{Store: store.Files{}, Path: path}).Keep("conduct e", time.Unix(1700000000, 0)); err != nil {
		t.Fatalf("Keep() = %v, want nil", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "conduct e\n" {
		t.Errorf("the kept file holds %q, %v; want %q", data, err, "conduct e\n")
	}
	if data, err := os.ReadFile(old); err != nil || string(data) != "story old\n" {
		t.Errorf("the old file now holds %q, %v; want %q, as a rename leaves it", data, err, "story old\n")
	}
}

// If Keep left its temp file when the rename failed (Path is a folder), the folder would fill with
// them; and if a second Keep in the same second did not replace the first's step, the next Fresh
// would reuse the first: this goes red. That two Keeps never share a temp file is
// TestCreateTempMakesANewFileEachCall's, in the store.
func TestKeepTempFile(t *testing.T) {
	t.Run("rename fails", func(t *testing.T) {
		path := cacheTestFile{dir: true}.make(t)
		if err := (Cache{Store: store.Files{}, Path: path}).Keep("story k", time.Unix(1700000000, 0)); err == nil {
			t.Error("Keep() over a folder = nil, want the rename's error")
		}
		if got := keepTestEntries(t, filepath.Dir(path)); !slices.Equal(got, []string{"stop-step"}) {
			t.Errorf("Keep left %q in the folder, want only the stop-step folder", got)
		}
	})
	t.Run("two in one second", func(t *testing.T) {
		path := cacheTestFile{missing: true}.make(t)
		c := Cache{Store: store.Files{}, Path: path}
		for _, line := range []string{"story a", "story b"} {
			if err := c.Keep(line, time.Unix(1700000000, 0)); err != nil {
				t.Fatalf("Keep(%q) = %v, want nil", line, err)
			}
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "story b\n" {
			t.Errorf("the kept file holds %q, %v; want %q", data, err, "story b\n")
		}
		if got := keepTestEntries(t, filepath.Dir(path)); !slices.Equal(got, []string{"stop-step"}) {
			t.Errorf("Keep left %q in the folder, want only stop-step", got)
		}
	})
}
