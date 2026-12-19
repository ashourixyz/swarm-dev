package store

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// bashTimeout bounds the one bash the RealPath test runs.
const bashTimeout = 30 * time.Second

// If ReadFile drops or changes a byte (a last newline, a NUL, bytes that are not UTF-8), the rule
// that reads .claude.json decides on other text than the file holds: this goes red.
func TestReadFileReturnsEveryByte(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	want := []byte("{\"a\": 1}\n\x00\xff no newline at the end")
	if err := os.WriteFile(path, want, fileMode); err != nil {
		t.Fatal(err)
	}
	got, err := Files{}.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("ReadFile(%s) = %q, %v; want %q, nil", path, got, err, want)
	}
}

// If ReadFile hides a failed read (a missing file, a folder) behind empty bytes and no error, the
// caller cannot tell "no file" from "an empty file": this goes red.
func TestReadFileReturnsTheReadsError(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name, path string
		is         error // the error the read must wrap, or nil for any error
	}{
		{"a missing file", filepath.Join(dir, "none"), fs.ErrNotExist},
		{"a folder", dir, nil},
	} {
		got, err := Files{}.ReadFile(c.path)
		if err == nil || (c.is != nil && !errors.Is(err, c.is)) {
			t.Errorf("%s: ReadFile(%s) = %q, %v; want an error (wrapping %v)", c.name, c.path, got, err, c.is)
		}
	}
}

// If ReadFile or Stat of a missing path returns an error that does not wrap fs.ErrNotExist, a caller
// testing errors.Is(err, fs.ErrNotExist) takes "no file" for a read that failed: this goes red.
func TestMissingPathErrorsWrapNotExist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "none")
	if _, err := (Files{}).ReadFile(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadFile(%s) error = %v, want one wrapping fs.ErrNotExist", path, err)
	}
	if _, err := (Files{}).Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%s) error = %v, want one wrapping fs.ErrNotExist", path, err)
	}
}

// If Lstat follows the last symlink, as Stat does, a dangling symlink reads as no file: this goes red.
func TestLstatSeesADanglingSymlink(t *testing.T) {
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(filepath.Dir(link), "gone"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := (Files{}).Stat(link); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%s) error = %v, want one wrapping fs.ErrNotExist", link, err)
	}
	info, err := Files{}.Lstat(link)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("Lstat(%s) = %v, %v; want a symlink's info and no error", link, info, err)
	}
}

// If ReadFile of a file it may not read returns an error that does not wrap fs.ErrPermission, a
// caller cannot tell "not allowed" from other failures: this goes red. Root reads any file, so the
// case is skipped as root.
func TestReadFileOfAnUnreadableFileWrapsPermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a chmod 000 file")
	}
	path := filepath.Join(t.TempDir(), "locked")
	if err := os.WriteFile(path, []byte("x\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := (Files{}).ReadFile(path); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("ReadFile(%s) error = %v, want one wrapping fs.ErrPermission", path, err)
	}
}

// If RealPath returns its argument unresolved, or takes a . or .. otherwise than bash's cd does (a
// .. after a missing folder or a file, a .. after a symlink, a logical path that is no folder), a
// caller compares a path against the one bash would print and finds them different: this goes red.
// Each case's want is checked against `cd <path> && pwd -P`, run for all of them in one bash.
func TestRealPathMatchesPwdP(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"target/sub", "base", "real"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, fileMode); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"base/link": "target/sub", "dang": "gone", "rl": "real"} {
		if err := os.Symlink(filepath.Join(root, to), filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, path string
		ok         bool // whether cd succeeds, pinned so a bash that fails every case cannot pass
	}{
		{"a symlink to a folder", "base/link", true},
		{"a .. after a symlink, taken lexically", "base/link/..", true},
		{"a .. after a symlink, its lexical path no folder", "base/link/../sub", true},
		{"a .. after a symlink, back through another", "rl/../real", true},
		{"a .. after a missing folder", "missing/..", false},
		{"a .. after a file", "file/..", false},
		{"a .. after a dangling symlink", "dang/..", false},
		{"a missing path", "missing", false},
	}
	args := []string{"-c", `for d in "$@"; do (cd "$d" 2>/dev/null && pwd -P) || echo "cd failed"; done`, "bash"}
	for _, c := range cases {
		args = append(args, root+"/"+c.path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), bashTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bash", args...).Output()
	if err != nil {
		t.Fatalf("bash cd && pwd -P: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("bash printed %d lines for %d cases: %q", len(lines), len(cases), out)
	}
	for i, c := range cases {
		path := root + "/" + c.path // not filepath.Join, which would take the .. away before bash sees it
		if bashOK := lines[i] != "cd failed"; bashOK != c.ok {
			t.Fatalf("%s: bash cd %s printed %q, want it to succeed: %v", c.name, path, lines[i], c.ok)
		}
		got, err := Files{}.RealPath(path)
		switch {
		case !c.ok && err == nil:
			t.Errorf("%s: RealPath(%s) = %q, nil; want an error, as cd fails", c.name, path, got)
		case c.ok && (err != nil || got != lines[i]):
			t.Errorf("%s: RealPath(%s) = %q, %v; want %q, nil", c.name, path, got, err, lines[i])
		}
	}
	if want := filepath.Join(root, "base/link"); lines[0] == want {
		t.Fatalf("pwd -P printed the link itself, %s: the test cannot tell resolved from unresolved", want)
	}
}

// If RealPath accepts a regular file, as cd does not, a caller takes a file for a project folder:
// this goes red.
func TestRealPathOfAFileFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if got, err := (Files{}).RealPath(path); err == nil {
		t.Errorf("RealPath(%s) = %q, nil; want an error for a file", path, got)
	}
}

// If AppendLine does not make the missing folder, the first event in a fresh project is lost; if it
// writes more or fewer lines than it is called with, or makes the file with other than bash's >> mode,
// the log differs from the one bash writes: this goes red.
func TestAppendLineMakesTheFolderAndAddsOneLineEachCall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p", ".swarm", "events.tsv")
	for _, line := range []string{"one\ta", "two\tb"} {
		if err := (Files{}).AppendLine(path, line); err != nil {
			t.Fatalf("AppendLine(%s, %q) = %v, want nil", path, line, err)
		}
	}
	got, err := os.ReadFile(path)
	if want := "one\ta\ntwo\tb\n"; err != nil || string(got) != want {
		t.Errorf("%s holds %q, %v; want %q", path, got, err, want)
	}
	mask := syscall.Umask(0)
	syscall.Umask(mask)
	info, err := os.Stat(path)
	// 0666 is written out, not appendMode, so a change to the constant goes red here.
	if want := fs.FileMode(0o666 &^ mask); err != nil || info.Mode().Perm() != want {
		t.Errorf("%s mode = %v, %v; want %v (0666 less the umask %03o)", path, info.Mode().Perm(), err, want, mask)
	}
}

// If AppendLine makes a parent with its .. taken lexically, a path with a .. after a symlink gets a
// folder where mkdir -p makes none, and the open, which takes the .. physically, finds no folder:
// this goes red. base/link points at target/sub, so mkdir -p base/link/../new makes target/new.
func TestAppendLineMakesTheParentMkdirPMakes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "target", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "base"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "target", "sub"), filepath.Join(root, "base", "link")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "base", "link") + "/../new/events.tsv"
	if err := (Files{}).AppendLine(path, "x"); err != nil {
		t.Fatalf("AppendLine(%s) = %v, want nil", path, err)
	}
	want := filepath.Join(root, "target", "new", "events.tsv")
	if got, err := os.ReadFile(want); err != nil || string(got) != "x\n" {
		t.Errorf("%s holds %q, %v; want %q", want, got, err, "x\n")
	}
	if _, err := os.Lstat(filepath.Join(root, "base", "new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("base/new: Lstat error = %v; want none made, as mkdir -p makes none", err)
	}
}

// If AppendLine hides a folder it could not make behind a nil error, the caller believes a line was
// logged that never was: this goes red. The file in the folder's place must be left as it was.
func TestAppendLineFailsWhenTheFolderCannotBeMade(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "q", ".swarm")
	if err := os.MkdirAll(filepath.Dir(blocker), 0o700); err != nil {
		t.Fatal(err)
	}
	want := []byte("a regular file\n")
	if err := os.WriteFile(blocker, want, fileMode); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocker, "events.tsv")
	if err := (Files{}).AppendLine(path, "lost"); err == nil {
		t.Errorf("AppendLine(%s) = nil, want an error: %s is a file", path, blocker)
	}
	if got, err := os.ReadFile(blocker); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s holds %q, %v after AppendLine; want %q", blocker, got, err, want)
	}
}

// pythonTimeout bounds the one python3 the Glob test runs.
const pythonTimeout = 30 * time.Second

// If Glob reads its folder as a pattern (a folder named with [, ], *, ?, or \, which Match takes as an
// escape), or matches a dot name its pattern level does not ask for, a caller lists another folder's
// files, or none, where Python's glob.glob(os.path.join(glob.escape(dir), pattern)) lists these: this
// goes red. So it does if Glob cleans a .. after a symlink in dir away, naming a file other than the
// one it found. Each case is pinned and checked against that Python, run for all of them in one
// python3. The decoy folder is the one the literal folder's name matches when read as a pattern.
func TestGlobMatchesPythonsEscapedGlob(t *testing.T) {
	root := t.TempDir()
	literal, decoy := `a[b]*?c\d`, "abXYcd"
	for _, f := range []string{
		literal + "/x-1.json", literal + "/x-2.json", literal + "/y.txt", decoy + "/x-9.json",
		".cache/x.json", ".cache/.h.json", ".cache/p/f.jsonl", ".cache/p-b/f.jsonl", ".cache/.q/f.jsonl",
		"target/a.json", "target/sub/s.json", "base/b.json",
	} {
		path := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, fileMode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "target", "sub"), filepath.Join(root, "base", "link")); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, dir, pattern string
		want               []string // under root, pinned so a python3 that prints nothing cannot pass
	}{
		{"a folder named with [, ], *, ? and \\", literal, "x-*.json", []string{literal + "/x-1.json", literal + "/x-2.json"}},
		{"a * level skips dot names, in a dot folder", ".cache", "*.json", []string{".cache/x.json"}},
		{"a dot level matches dot names", ".cache", ".*.json", []string{".cache/.h.json"}},
		// p-b/ sorts before p/, though the folder p sorts before p-b
		{"a * level above another skips dot folders, sorted as paths", ".cache", "*/f.jsonl",
			[]string{".cache/p-b/f.jsonl", ".cache/p/f.jsonl"}},
		{"a level that is a name", ".cache", "p/f.jsonl", []string{".cache/p/f.jsonl"}},
		// link/.. is target, physically; cleaned, it would read base/a.json, which is not there
		{"a .. after a symlink in dir, kept as written", "base/link/..", "*.json", []string{"base/link/../a.json"}},
		{"a missing folder", "none", "*", nil},
	}
	script := `import glob, os, sys
for d, p in zip(sys.argv[1::2], sys.argv[2::2]):
    print("\0".join(sorted(glob.glob(os.path.join(glob.escape(d), p)))))`
	args := []string{"-c", script}
	for _, c := range cases {
		args = append(args, root+"/"+c.dir, c.pattern) // not filepath.Join, which would clean a ..
	}
	ctx, cancel := context.WithTimeout(context.Background(), pythonTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "python3", args...).Output()
	if err != nil {
		t.Fatalf("python3 glob.glob: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("python3 printed %d lines for %d cases: %q", len(lines), len(cases), out)
	}
	for i, c := range cases {
		want := []string{}
		for _, w := range c.want {
			want = append(want, root+"/"+w)
		}
		if py := strings.Join(want, "\x00"); lines[i] != py {
			t.Fatalf("%s: python3 listed %q, want %q", c.name, lines[i], py)
		}
		got, err := Files{}.Glob(root+"/"+c.dir, c.pattern)
		if err != nil || strings.Join(got, "\x00") != lines[i] {
			t.Errorf("%s: Glob(%s, %s) = %q, %v; want %q, nil", c.name, c.dir, c.pattern, got, err, want)
		}
	}
}

// If Glob changes a byte of its folder's name that is not UTF-8 (to U+FFFD, as a range over runes
// does), it lists another folder or none: this goes red. It runs on a file system that takes such a
// name: macOS's APFS refuses it, and Linux's CI runs it.
func TestGlobKeepsAFolderNamesBytes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x\xff[")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Skipf("this file system refuses a folder name that is not UTF-8: %v", err)
	}
	file := filepath.Join(dir, "a.json")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if got, err := (Files{}).Glob(dir, "*.json"); err != nil || strings.Join(got, ",") != file {
		t.Errorf("Glob(%q, *.json) = %q, %v; want [%q], nil", dir, got, err, file)
	}
}

// If Glob swallows a malformed pattern as no match, a caller's typo lists nothing and reads as an empty
// folder: this goes red. So it does if Glob checks a level only up to its first part that fails to
// match, as filepath.Match does, or takes a pattern with an empty, . or .. level, which no folder lists.
func TestGlobOfABadPatternFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".cache")
	file := filepath.Join(dir, "p", "f.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	// p*[ and p*\ are malformed only past a *, where filepath.Match(level, "") stops checking.
	for _, pattern := range []string{
		"[", "p*[", "p*\\", "*/x*[", "p/./*.jsonl", "p/../p/*.jsonl", "p//*.jsonl", "./p/*.jsonl", "p/",
	} {
		if got, err := (Files{}).Glob(dir, pattern); !errors.Is(err, filepath.ErrBadPattern) {
			t.Errorf("Glob(dir, %q) = %q, %v; want filepath.ErrBadPattern", pattern, got, err)
		}
	}
	// A * inside a class splits no part: a check that split there would refuse this good pattern.
	if got, err := (Files{}).Glob(dir, "p/[*f]*.jsonl"); err != nil || strings.Join(got, ",") != file {
		t.Errorf("Glob(dir, %q) = %q, %v; want [%q], nil", "p/[*f]*.jsonl", got, err, file)
	}
}

// If IsFile takes a folder, a missing path or a dangling symlink for a file, or misses a file behind a
// symlink, a caller reads a story that is not there or skips one that is: this goes red.
func TestIsFileIsTrueForARegularFileAlone(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "f")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"to-file": file, "to-root": root, "dang": filepath.Join(root, "gone")} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]bool{
		"f": true, "to-file": true, ".": false, "to-root": false, "dang": false, "gone": false,
	} {
		if got := (Files{}).IsFile(filepath.Join(root, path)); got != want {
			t.Errorf("IsFile(%s) = %v, want %v", path, got, want)
		}
	}
}

// If MkdirAll stops short of the last folder, fails on one already there, or hides a file in the way
// behind a nil error, a caller writes into a folder that is not there: this goes red.
func TestMkdirAllMakesEachFolderAndFailsOnAFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a", "b", "c")
	for i := 0; i < 2; i++ { // the second call finds every folder already made
		if err := (Files{}).MkdirAll(path); err != nil {
			t.Fatalf("MkdirAll(%s) call %d = %v, want nil", path, i+1, err)
		}
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Errorf("%s after MkdirAll: %v, %v; want a folder", path, info, err)
	}
	blocker := filepath.Join(root, "file")
	if err := os.WriteFile(blocker, []byte("kept"), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).MkdirAll(filepath.Join(blocker, "sub")); err == nil {
		t.Errorf("MkdirAll(%s/sub) = nil, want an error: %s is a file", blocker, blocker)
	}
	if got, err := os.ReadFile(blocker); err != nil || string(got) != "kept" {
		t.Errorf("%s holds %q, %v after MkdirAll; want %q", blocker, got, err, "kept")
	}
}

// dirNames returns the names in dir, sorted, failing the test when it cannot read it.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// If WriteAtomic leaves its temp file beside the target, keeps the old bytes, or makes the file
// readable by others where Python's mkstemp makes it 0600, the next reader sees a stray .tmp or stale
// content: this goes red.
func TestWriteAtomicReplacesTheFileAndLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pulls.json")
	if err := os.WriteFile(path, []byte("old content, longer than the new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).WriteAtomic(path, []byte("new")); err != nil {
		t.Fatalf("WriteAtomic(%s) = %v, want nil", path, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Errorf("%s holds %q, %v; want %q", path, got, err, "new")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != fileMode {
		t.Errorf("%s mode: %v, %v; want %v", path, info.Mode(), err, os.FileMode(fileMode))
	}
	if got := dirNames(t, dir); strings.Join(got, ",") != "pulls.json" {
		t.Errorf("%s holds %q after WriteAtomic; want only pulls.json", dir, got)
	}
}

// If WriteAtomic leaves its temp file behind when the rename fails, or loses the error, the folder
// fills with .tmp files and the caller believes the write landed: this goes red. The target here is a
// folder, which no file can be renamed over, and what it held must be left as it was.
func TestWriteAtomicLeavesNoTempFileWhenTheWriteFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "pulls.json")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(target, "old")
	if err := os.WriteFile(old, []byte("old"), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).WriteAtomic(target, []byte("new")); err == nil {
		t.Errorf("WriteAtomic(%s) = nil, want an error: it is a folder", target)
	}
	if got := dirNames(t, dir); strings.Join(got, ",") != "pulls.json" {
		t.Errorf("%s holds %q after a failed WriteAtomic; want only pulls.json, no temp file", dir, got)
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != "old" {
		t.Errorf("%s holds %q, %v after a failed WriteAtomic; want %q", old, got, err, "old")
	}
	missing := filepath.Join(dir, "none", "pulls.json")
	if err := (Files{}).WriteAtomic(missing, []byte("new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("WriteAtomic(%s) = %v, want an error wrapping fs.ErrNotExist: its folder is missing", missing, err)
	}
}

// If WriteFile appended, or kept the tail of a longer file it replaced, a record written over a stale
// temp would not read as JSON; if it lost the error, main_ci would think its wait recorded: this goes
// red.
func TestWriteFileReplacesWhatThePathHeld(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.json.tmp")
	if err := os.WriteFile(path, []byte("stale content, longer than the new"), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).WriteFile(path, []byte(`{"a": 1}`)); err != nil {
		t.Fatalf("WriteFile(%s) = %v, want nil", path, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != `{"a": 1}` {
		t.Errorf("%s holds %q, %v; want %q", path, got, err, `{"a": 1}`)
	}
	fresh := filepath.Join(dir, "new")
	if err := (Files{}).WriteFile(fresh, []byte("x")); err != nil {
		t.Fatalf("WriteFile(%s) = %v, want nil", fresh, err)
	}
	if got, err := os.ReadFile(fresh); err != nil || string(got) != "x" {
		t.Errorf("%s holds %q, %v; want %q", fresh, got, err, "x")
	}
	missing := filepath.Join(dir, "none", "r.json.tmp")
	if err := (Files{}).WriteFile(missing, []byte("x")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("WriteFile(%s) = %v, want an error wrapping fs.ErrNotExist: its folder is missing", missing, err)
	}
}

// If Rename copied and left the old file, or refused a target that is there, a record's temp would
// stay beside it or a rewrite of the record would fail; if it lost the error, the caller would take a
// rename that never happened for one that did: this goes red.
func TestRenameMovesAFileOverAnother(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "r.json.tmp"), filepath.Join(dir, "r.json")
	for path, data := range map[string]string{from: "new", to: "old content"} {
		if err := os.WriteFile(path, []byte(data), fileMode); err != nil {
			t.Fatal(err)
		}
	}
	if err := (Files{}).Rename(from, to); err != nil {
		t.Fatalf("Rename(%s, %s) = %v, want nil", from, to, err)
	}
	if got, err := os.ReadFile(to); err != nil || string(got) != "new" {
		t.Errorf("%s holds %q, %v; want %q", to, got, err, "new")
	}
	if got := dirNames(t, dir); strings.Join(got, ",") != "r.json" {
		t.Errorf("%s holds %q after Rename; want only r.json", dir, got)
	}
	if err := (Files{}).Rename(from, to); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Rename of a moved file = %v, want an error wrapping fs.ErrNotExist", err)
	}
}

// If Remove takes an empty folder, as os.Remove does and Python's os.remove does not, follows a
// symlink to its target, or drops the error for a missing file, a caller deletes what it never named
// or takes a failed delete for a done one: this goes red.
func TestRemoveDeletesAFileOrLinkAndNeverAFolder(t *testing.T) {
	root := t.TempDir()
	file, link, folder := filepath.Join(root, "f"), filepath.Join(root, "l"), filepath.Join(root, "d")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).Remove(link); err != nil {
		t.Errorf("Remove(%s) = %v, want nil", link, err)
	}
	if got := dirNames(t, root); strings.Join(got, ",") != "d,f" {
		t.Errorf("%s holds %q after removing the link; want d,f", root, got)
	}
	if err := (Files{}).Remove(file); err != nil {
		t.Errorf("Remove(%s) = %v, want nil", file, err)
	}
	if err := (Files{}).Remove(folder); err == nil {
		t.Errorf("Remove(%s) = nil, want an error: it is a folder", folder)
	}
	if got := dirNames(t, root); strings.Join(got, ",") != "d" {
		t.Errorf("%s holds %q; want only the folder d", root, got)
	}
	if err := (Files{}).Remove(file); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Remove(%s) of a removed file = %v, want an error wrapping fs.ErrNotExist", file, err)
	}
}

// If CreateExclusive opened without O_EXCL, a second lock taker would truncate the first one's pid
// and both would hold the lock; if it lost the error's fs.ErrExist, the taker could not tell "held"
// from "cannot be made"; if it wrote nothing, a waiter would read no pid: this goes red. A dangling
// symlink and a folder count as there, as they do for Python's O_EXCL open.
func TestCreateExclusiveFailsOnAnExistingPathAndWritesOtherwise(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "k.lock")
	if err := (Files{}).CreateExclusive(path, []byte("123")); err != nil {
		t.Fatalf("CreateExclusive(%s) = %v, want nil", path, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "123" {
		t.Errorf("%s holds %q, %v; want %q", path, got, err, "123")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&^exclusiveMode != 0 {
		t.Errorf("%s mode: %v, %v; want no bit past %v", path, info.Mode(), err, os.FileMode(exclusiveMode))
	}
	dang, folder := filepath.Join(root, "dang"), filepath.Join(root, "d")
	if err := os.Symlink(filepath.Join(root, "gone"), dang); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, dang, folder} {
		if err := (Files{}).CreateExclusive(p, []byte("456")); !errors.Is(err, fs.ErrExist) {
			t.Errorf("CreateExclusive(%s) over what is there = %v, want an error wrapping fs.ErrExist", p, err)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "123" {
		t.Errorf("%s holds %q, %v after a second CreateExclusive; want the first's %q", path, got, err, "123")
	}
	if got := dirNames(t, root); strings.Join(got, ",") != "d,dang,k.lock" {
		t.Errorf("%s holds %q; want d,dang,k.lock, and no target made for the dangling link", root, got)
	}
}

// If RemoveDir took a folder that holds a file (os.RemoveAll), or a file (os.Remove), main_ci's
// tidy-up would delete another wait's record or a file it never named: this goes red.
func TestRemoveDirTakesOnlyAnEmptyFolder(t *testing.T) {
	root := t.TempDir()
	empty, full, file := filepath.Join(root, "empty"), filepath.Join(root, "full"), filepath.Join(root, "f")
	for _, d := range []string{empty, full} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{file, filepath.Join(full, "rec.json")} {
		if err := os.WriteFile(f, []byte("kept"), fileMode); err != nil {
			t.Fatal(err)
		}
	}
	if err := (Files{}).RemoveDir(empty); err != nil {
		t.Errorf("RemoveDir(%s) = %v, want nil", empty, err)
	}
	for _, p := range []string{full, file} {
		if err := (Files{}).RemoveDir(p); err == nil {
			t.Errorf("RemoveDir(%s) = nil, want an error: it is not an empty folder", p)
		}
	}
	if got := dirNames(t, root); strings.Join(got, ",") != "f,full" {
		t.Errorf("%s holds %q; want f,full", root, got)
	}
	if got := dirNames(t, full); strings.Join(got, ",") != "rec.json" {
		t.Errorf("%s holds %q; want rec.json", full, got)
	}
	if err := (Files{}).RemoveDir(empty); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("RemoveDir(%s) of a removed folder = %v, want an error wrapping fs.ErrNotExist", empty, err)
	}
}

// If MakeDir made a folder that is already there (os.MkdirAll), two writers would both hold one board
// lock; if it made a missing parent, a lock under a removed .swarm would come back: this goes red.
func TestMakeDirMakesOnlyWhereNothingIs(t *testing.T) {
	root := t.TempDir()
	lock := filepath.Join(root, "s.lock")
	if err := (Files{}).MakeDir(lock); err != nil {
		t.Fatalf("MakeDir(%s) = %v, want nil", lock, err)
	}
	if info, err := os.Stat(lock); err != nil || !info.IsDir() {
		t.Fatalf("%s after MakeDir: %v, %v; want a folder", lock, info, err)
	}
	file, dang := filepath.Join(root, "f"), filepath.Join(root, "dang")
	if err := os.WriteFile(file, []byte("kept"), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "gone"), dang); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{lock, file, dang} {
		if err := (Files{}).MakeDir(p); !errors.Is(err, fs.ErrExist) {
			t.Errorf("MakeDir(%s) over what is there = %v, want an error wrapping fs.ErrExist", p, err)
		}
	}
	if err := (Files{}).MakeDir(filepath.Join(root, "no", "s.lock")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("MakeDir under a missing folder = %v, want an error wrapping fs.ErrNotExist", err)
	}
	if got := dirNames(t, root); strings.Join(got, ",") != "dang,f,s.lock" {
		t.Errorf("%s holds %q; want dang,f,s.lock", root, got)
	}
}

// If Alive took a refused signal for a dead process, a lock another user's process holds would be
// broken; if it signalled 0 or less, it would ask about a process group; if it passed a pid past
// pid_t to the syscall, the pid would wrap to another one, here this test's own: this goes red.
func TestAliveIsTrueForARunningPidAndFalseOtherwise(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), bashTimeout)
	defer cancel()
	child := exec.CommandContext(ctx, "true")
	if err := child.Run(); err != nil {
		t.Fatalf("true: %v", err)
	}
	for _, c := range []struct {
		name string
		pid  int
		want bool
	}{
		{"this test's pid", os.Getpid(), true},
		{"pid 1, which root owns unless the test runs as root", 1, true},
		{"a child that has exited and been waited for", child.Process.Pid, false},
		{"0, this process's group", 0, false},
		{"-1, every process the test may signal", -1, false},
		{"this test's pid plus 2^32, which a cut to pid_t would turn into this test's", os.Getpid() + 1<<32, false},
	} {
		if got := (Files{}).Alive(c.pid); got != c.want {
			t.Errorf("Alive(%d), %s = %v, want %v", c.pid, c.name, got, c.want)
		}
	}
}

// tailLog is the session log the ReadTail and ReadFrom tests read.
const tailLog = "{\"a\": 1}\n{\"b\": 2}\nno newline at the end"

// writeTailLog writes tailLog to a new file and returns its path.
func writeTailLog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(tailLog), fileMode); err != nil {
		t.Fatal(err)
	}
	return path
}

// If ReadTail seeks before the start of a file shorter than n in place of reading all of it, or gives
// more or less than the last n bytes of a longer one, or a wrong size, last_work and ended read a
// session log's end wrongly: this goes red.
func TestReadTailGivesTheLastNBytesAndTheSize(t *testing.T) {
	path := writeTailLog(t)
	size := int64(len(tailLog))
	for _, c := range []struct {
		name string
		n    int64
		want string
	}{
		{"n past the size", size + 100, tailLog},
		{"n equal to the size", size, tailLog},
		{"n under the size", 7, tailLog[len(tailLog)-7:]},
		{"n of 0", 0, ""},
		{"n below 0", -1, ""},
	} {
		tail, gotSize, err := (Files{}).ReadTail(path, c.n)
		if err != nil || string(tail) != c.want || gotSize != size {
			t.Errorf("%s: ReadTail(%s, %d) = %q, %d, %v; want %q, %d, nil", c.name, path, c.n, tail, gotSize, err, c.want, size)
		}
	}
}

// If ReadTail or ReadFrom of a missing path returns an error that does not wrap fs.ErrNotExist, or
// none, a caller cannot tell "no log yet" from a read that failed; if either reads a folder as an empty
// file, a log path that names a folder reads as no work: this goes red.
func TestReadTailAndReadFromFailAMissingPathAndAFolder(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "none.jsonl")
	if tail, size, err := (Files{}).ReadTail(missing, 10); !errors.Is(err, fs.ErrNotExist) || tail != nil || size != 0 {
		t.Errorf("ReadTail(%s) = %q, %d, %v; want nil, 0 and an error wrapping fs.ErrNotExist", missing, tail, size, err)
	}
	if got, err := (Files{}).ReadFrom(missing, 0); !errors.Is(err, fs.ErrNotExist) || got != nil {
		t.Errorf("ReadFrom(%s) = %q, %v; want nil and an error wrapping fs.ErrNotExist", missing, got, err)
	}
	if tail, _, err := (Files{}).ReadTail(dir, 10); err == nil {
		t.Errorf("ReadTail(%s), a folder = %q, nil; want an error", dir, tail)
	}
	if got, err := (Files{}).ReadFrom(dir, 0); err == nil {
		t.Errorf("ReadFrom(%s), a folder = %q, nil; want an error", dir, got)
	}
}

// If ReadFrom ignores offset, or reads from a byte before it, session_took finds a prompt the agent
// took before its mark; if an offset at or past the end gives bytes or an error, a log that has not
// grown since the mark reads wrongly; if an offset below 0 reads from the start, a bad mark reads the
// whole log: this goes red.
func TestReadFromGivesTheBytesPastOffset(t *testing.T) {
	path := writeTailLog(t)
	size := int64(len(tailLog))
	for _, c := range []struct {
		name   string
		offset int64
		want   string
	}{
		{"the start", 0, tailLog},
		{"a line's start", 9, tailLog[9:]},
		{"the end", size, ""},
		{"past the end", size + 100, ""},
	} {
		got, err := (Files{}).ReadFrom(path, c.offset)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: ReadFrom(%s, %d) = %q, %v; want %q, nil", c.name, path, c.offset, got, err, c.want)
		}
	}
	if got, err := (Files{}).ReadFrom(path, -1); err == nil {
		t.Errorf("ReadFrom(%s, -1) = %q, nil; want an error", path, got)
	}
}

// If WalkFiles takes dir as a pattern, a projects folder named with [ or * lists nothing or another
// folder; if it stops short of a log two folders down, keeps a name that only holds the suffix
// (a.jsonl.tmp), keeps a dot name Python's glob skips, keeps a folder named like a log, or gives a
// mtime other than the file's, usage counts other logs than usage_estimate.py did: this goes red.
func TestWalkFilesFindsEachFileBySuffixUnderALiteralDir(t *testing.T) {
	root := filepath.Join(t.TempDir(), "p[r]*j")
	deep := filepath.Join(root, "a", "b")
	for _, d := range []string{deep, filepath.Join(root, ".hidden"), filepath.Join(root, "dir.jsonl")} {
		if err := os.MkdirAll(d, dirMode); err != nil {
			t.Fatal(err)
		}
	}
	// A sibling of root that the [r]* in its name would match as a pattern.
	decoy := filepath.Join(filepath.Dir(root), "prxj")
	if err := os.MkdirAll(decoy, dirMode); err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	want := map[string]time.Time{
		filepath.Join(deep, "a.jsonl"):   stamp,
		filepath.Join(root, "top.jsonl"): stamp.Add(time.Hour),
	}
	for path, mtime := range map[string]time.Time{
		filepath.Join(deep, "a.jsonl"):            stamp,
		filepath.Join(root, "top.jsonl"):          stamp.Add(time.Hour),
		filepath.Join(deep, "a.jsonl.tmp"):        stamp,
		filepath.Join(deep, "notes.txt"):          stamp,
		filepath.Join(deep, ".a.jsonl"):           stamp,
		filepath.Join(root, ".hidden", "h.jsonl"): stamp,
		filepath.Join(decoy, "d.jsonl"):           stamp,
	} {
		if err := os.WriteFile(path, []byte("{}\n"), fileMode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	got, err := (Files{}).WalkFiles(root, ".jsonl")
	if err != nil || len(got) != len(want) {
		t.Fatalf("WalkFiles(%s, .jsonl) = %v, %v; want %v, nil", root, got, err, want)
	}
	for path, mtime := range want {
		if m, ok := got[path]; !ok || !m.Equal(mtime) {
			t.Errorf("WalkFiles(%s, .jsonl)[%s] = %v, %v; want %v, true", root, path, m, ok, mtime)
		}
	}
}

// If WalkFiles of a missing dir gives no error, a caller cannot tell "no projects folder" from an
// empty one: this goes red.
func TestWalkFilesFailsAMissingDir(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none")
	if got, err := (Files{}).WalkFiles(missing, ".jsonl"); !errors.Is(err, fs.ErrNotExist) || got != nil {
		t.Errorf("WalkFiles(%s) = %v, %v; want nil and an error wrapping fs.ErrNotExist", missing, got, err)
	}
}

// If ReadDir followed a symlink, handover's copy would take a link to a folder for a folder of its own
// and copy what it names; if it skipped dot names or lost the order, it would leave files out or copy
// them in another order than os.walk: this goes red.
func TestReadDirListsDotNamesAndSymlinksSortedByName(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "b")
	if err := os.Mkdir(folder, dirMode); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".hidden", "c"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, fileMode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(folder, filepath.Join(root, "a-link")); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name string
		kind fs.FileMode
	}{{".hidden", 0}, {"a-link", fs.ModeSymlink}, {"b", fs.ModeDir}, {"c", 0}}
	got, err := (Files{}).ReadDir(root)
	if err != nil || len(got) != len(want) {
		t.Fatalf("ReadDir(%s) = %v, %v; want %d entries and nil", root, got, err, len(want))
	}
	for i, w := range want {
		if got[i].Name() != w.name || got[i].Type() != w.kind {
			t.Errorf("ReadDir(%s)[%d] = %s of type %v; want %s of type %v", root, i, got[i].Name(), got[i].Type(), w.name, w.kind)
		}
	}
}

// If ReadDir lost the os error's type or errno, handover could not say why a folder was not read, as
// os.walk's onerror does with its strerror; if it gave entries with the error, a caller could copy a
// part listing: this goes red.
func TestReadDirFailsAMissingFolderAndAFileWithTheirErrno(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	for path, errno := range map[string]syscall.Errno{filepath.Join(root, "none"): syscall.ENOENT, file: syscall.ENOTDIR} {
		got, err := (Files{}).ReadDir(path)
		var pathErr *fs.PathError
		if got != nil || !errors.As(err, &pathErr) || !errors.Is(err, errno) {
			t.Errorf("ReadDir(%s) = %v, %v; want nil and an *fs.PathError carrying %v", path, got, err, errno)
		}
	}
}

// If KeepMeta lost the mode or either time, or cut the times to the second, a restored conductor
// report would read as staler or fresher than the epic's last merge, and a 0640 file would come back
// open to all; if it lost a missing source's error, the copy would keep the write's own times
// quietly: this goes red.
func TestKeepMetaCopiesTheModeAndBothTimesToTheNanosecond(t *testing.T) {
	dir := t.TempDir()
	src, dest := filepath.Join(dir, "src"), filepath.Join(dir, "dest")
	for _, path := range []string{src, dest} {
		if err := os.WriteFile(path, []byte("x"), fileMode); err != nil {
			t.Fatal(err)
		}
	}
	const srcMode = 0o640
	atime := time.Date(2001, 2, 3, 4, 5, 6, 123456789, time.UTC)
	mtime := time.Date(2002, 3, 4, 5, 6, 7, 987654321, time.UTC)
	if err := os.Chmod(src, srcMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(src, atime, mtime); err != nil {
		t.Fatal(err)
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	// What the file system kept of the times set, which may be less than the nanosecond.
	keptA, err := accessTime(srcInfo)
	if err != nil {
		t.Fatal(err)
	}
	keptM := srcInfo.ModTime()
	if keptA.Equal(keptM) || keptA.Sub(atime).Abs() >= time.Second || keptM.Sub(mtime).Abs() >= time.Second {
		t.Fatalf("%s's times read back as %v and %v; want about %v and %v", src, keptA, keptM, atime, mtime)
	}
	if err := (Files{}).KeepMeta(src, dest); err != nil {
		t.Fatalf("KeepMeta(%s, %s) = %v, want nil", src, dest, err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	destA, err := accessTime(info)
	if err != nil || info.Mode().Perm() != srcMode || !destA.Equal(keptA) || !info.ModTime().Equal(keptM) {
		t.Errorf("after KeepMeta %s has mode %v, atime %v (%v), mtime %v; want %v, %v, %v",
			dest, info.Mode().Perm(), destA, err, info.ModTime(), fs.FileMode(srcMode), keptA, keptM)
	}
	missing := filepath.Join(dir, "none")
	if err := (Files{}).KeepMeta(missing, dest); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("KeepMeta(%s, %s) = %v, want an error wrapping fs.ErrNotExist", missing, dest, err)
	}
}

// noSys is a file info whose Sys holds no stat, as a FileInfo from no real stat gives.
type noSys struct{ fs.FileInfo }

func (noSys) Sys() any { return nil }

// If accessTime gave a stand-in time, such as the mtime or the zero time, for a stat it cannot read,
// KeepMeta would set dest's access time to a value src never had, or leave it as the write left it,
// and say nothing: this goes red.
func TestAccessTimeFailsAStatWithNoAccessTime(t *testing.T) {
	info, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := accessTime(noSys{info}); !errors.Is(err, errNoAccessTime) || !got.IsZero() {
		t.Errorf("accessTime of a stat with no Sys = %v, %v; want the zero time and errNoAccessTime", got, err)
	}
}

// If Chmod took the umask from the mode, or left a folder's bits as they were, handover's out folder
// would stay open to other users: this goes red. It runs under umask 022, the usual one.
func TestChmodSets0700UnderUmask022(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	for _, from := range []fs.FileMode{0o755, 0o500} {
		dir := filepath.Join(t.TempDir(), "out")
		if err := os.Mkdir(dir, from); err != nil {
			t.Fatal(err)
		}
		if err := (Files{}).Chmod(dir, 0o700); err != nil {
			t.Fatalf("Chmod(%s, 0700) from %v = %v, want nil", dir, from, err)
		}
		if got := privatePerm(t, dir); got != 0o700 {
			t.Errorf("Chmod(%s, 0700) from %v left %v, want 0700", dir, from, got)
		}
	}
	if err := (Files{}).Chmod(filepath.Join(t.TempDir(), "missing"), 0o700); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Chmod of a missing path = %v, want an error wrapping fs.ErrNotExist", err)
	}
}

// If MkdirTemp gave the same folder twice, or one outside dir, two handovers at once would share
// their throwaway index; if an empty dir were not $TMPDIR, the temp folder would land where
// ${TMPDIR:-/tmp} does not put it: this goes red.
func TestMkdirTempMakesANewFolderEachCall(t *testing.T) {
	dir := t.TempDir()
	seen := map[string]bool{}
	for range 3 {
		p, err := (Files{}).MkdirTemp(dir, "handover.*")
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() || filepath.Dir(p) != dir || !strings.HasPrefix(filepath.Base(p), "handover.") || seen[p] {
			t.Errorf("MkdirTemp(%s, handover.*) = %s (%v), want a new folder handover.<random> in it", dir, p, err)
		}
		seen[p] = true
	}
	t.Setenv("TMPDIR", dir)
	if p, err := (Files{}).MkdirTemp("", "handover.*"); err != nil || filepath.Dir(p) != dir {
		t.Errorf("MkdirTemp(\"\", handover.*) with TMPDIR=%s = %s, %v; want a folder in TMPDIR", dir, p, err)
	}
	if _, err := (Files{}).MkdirTemp(filepath.Join(dir, "missing"), "handover.*"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("MkdirTemp in a missing folder = %v, want an error wrapping fs.ErrNotExist", err)
	}
}

// If WriteFilePerm ignored perm, init's hook would not be runnable and a copy would not get its
// template's mode; if it set perm exactly, as Chmod does, a copy would differ from cp's under a umask
// of 002: this goes red.
func TestWriteFilePermMakesANewFileWithPermLessTheUmask(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	rows := []struct {
		mask       int
		perm, want fs.FileMode
	}{
		{0o022, 0o644, 0o644},
		{0o022, 0o777, 0o755},
		{0o002, 0o644, 0o644},
		{0o002, 0o777, 0o775},
	}
	for _, row := range rows {
		syscall.Umask(row.mask)
		path := filepath.Join(t.TempDir(), "copy")
		if err := (Files{}).WriteFilePerm(path, []byte("new\n"), row.perm); err != nil {
			t.Fatalf("WriteFilePerm(%s, %v) under umask %03o = %v, want nil", path, row.perm, row.mask, err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "new\n" {
			t.Errorf("after WriteFilePerm, %s holds %q, %v; want %q", path, got, err, "new\n")
		}
		if mode := privatePerm(t, path); mode != row.want {
			t.Errorf("WriteFilePerm(%s, %v) under umask %03o made %v, want %v", path, row.perm, row.mask, mode, row.want)
		}
	}
}

// If WriteFilePerm appended to a file already there, or gave it perm, init's rewrite of a hook or a
// copy would keep stale bytes or change a mode the user set: this goes red.
func TestWriteFilePermTruncatesAFileAndKeepsItsMode(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	path := filepath.Join(t.TempDir(), "hook")
	if err := os.WriteFile(path, []byte("an older and longer text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).WriteFilePerm(path, []byte("new\n"), 0o777); err != nil {
		t.Fatalf("WriteFilePerm over %s = %v, want nil", path, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new\n" {
		t.Errorf("after WriteFilePerm, %s holds %q, %v; want %q", path, got, err, "new\n")
	}
	if mode := privatePerm(t, path); mode != 0o600 {
		t.Errorf("WriteFilePerm over a 0600 file left %v, want 0600", mode)
	}
	if err := (Files{}).WriteFilePerm(filepath.Join(t.TempDir(), "missing", "f"), nil, 0o644); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("WriteFilePerm in a missing folder = %v, want an error wrapping fs.ErrNotExist", err)
	}
}

// storeTestMakeBound is the bound a stub make runs under: long enough for sh to start and write its
// pids on a loaded machine, and short enough that a stub that sleeps is cut well before its own end.
const storeTestMakeBound = 2 * time.Second

// storeTestRealMakeBound is the bound the real make runs under, which a loaded macOS runner took past
// storeTestMakeBound. A make that answers ends well inside it, so it costs no time.
const storeTestRealMakeBound = time.Minute

// If HasMakeTarget ran another target, or read make's failure as a yes, init would not say a Makefile
// lacks its check target, which CI's make check needs: this goes red. It runs the real make.
func TestHasMakeTargetIsTrueOnlyForAMakefileWithTheTarget(t *testing.T) {
	rows := []struct {
		name, makefile string
		want           bool
	}{
		{"a Makefile with check", "check:\n\t@echo checked\n", true},
		{"a Makefile without check", "test:\n\t@echo tested\n", false},
		{"no Makefile", "", false},
	}
	for _, row := range rows {
		dir := t.TempDir()
		if row.makefile != "" {
			if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte(row.makefile), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got := (Files{}).HasMakeTarget(dir, "check", storeTestRealMakeBound); got != row.want {
			t.Errorf("HasMakeTarget for %s = %v, want %v", row.name, got, row.want)
		}
	}
	if (Files{}).HasMakeTarget(filepath.Join(t.TempDir(), "missing"), "check", storeTestRealMakeBound) {
		t.Error("HasMakeTarget in a missing folder = true, want false")
	}
}

// storeTestGone reports whether no process answers kill(pid, 0), waiting up to a few seconds for a
// killed process to be reaped. A negative pid names a process group.
func storeTestGone(pid int) bool {
	for range 50 {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// If HasMakeTarget waited for a make that never ends, init would hang with it; if it killed make
// alone, a program make started would outlive init, as within never lets it: this goes red.
func TestHasMakeTargetKillsMakesWholeGroupAtTheBound(t *testing.T) {
	stub := t.TempDir()
	makePid, childPid := filepath.Join(stub, "make.pid"), filepath.Join(stub, "child.pid")
	script := "#!/bin/sh\necho $$ > '" + makePid + "'\nsleep 30 &\necho $! > '" + childPid + "'\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(stub, "make"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	start := time.Now()
	got := (Files{}).HasMakeTarget(t.TempDir(), "check", storeTestMakeBound)
	took := time.Since(start)
	if got || took > storeTestMakeBound+time.Second {
		t.Errorf("HasMakeTarget with a make that sleeps = %v after %v, want false within %v", got, took, storeTestMakeBound+time.Second)
	}
	pids := map[string]int{}
	for name, path := range map[string]string{"make": makePid, "child": childPid} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("the stub make wrote no %s pid: %v", name, err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || pid <= 0 {
			t.Fatalf("the stub make's %s pid is %q", name, data)
		}
		pids[name] = pid
	}
	if !storeTestGone(pids["child"]) {
		t.Errorf("make's child %d still runs after HasMakeTarget returned, want it killed with make", pids["child"])
		_ = syscall.Kill(pids["child"], syscall.SIGKILL)
	}
	if !storeTestGone(-pids["make"]) {
		t.Errorf("make's process group %d still has a process after HasMakeTarget returned, want none", pids["make"])
		_ = syscall.Kill(-pids["make"], syscall.SIGKILL)
	}
}
