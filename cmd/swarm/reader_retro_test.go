package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readerRetroGood is a done retro file covering v<from>..v<to>.
func readerRetroGood(from, to string) string {
	return "---\ncovers: v" + from + "..v" + to + "\ndone: 2026-11-20\n---\n"
}

// readerRetroRepo makes a git repo with files (path from the root, then text) in one commit, with no
// config but the test's own and every GIT_ variable unset for the rest of t, so a hook's GIT_DIR
// cannot point the form's git elsewhere. It gives the repo's folder.
func readerRetroRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	for p, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q", "--template="},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--no-verify", "-m", "retros"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	return dir
}

// readerRetroRun runs `_reader retro-done` with args through the binary's table, as main does, under
// f, and gives the exit code, stdout and stderr.
func readerRetroRun(f frame, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}, frame: f}
	return run(entries, append([]string{"_reader", readerRetroDone}, args...), c), out.String(), errs.String()
}

// The form takes the board, its rel and in-repo from the frame. A repo with a done retros/v1.3.0.md
// at its root and a done docs/retros/v1.4.0.md: with an empty board rel (a board at the root) 1.3.0
// passes and 1.4.0 is not there; with docs/ it is the other way round. With in-repo 0 it prints the
// outside line naming the frame's board, whatever the repo holds. If the form ignored the frame's
// in-repo, ignored an empty board rel or the rel it was given, named another board, turned the exit
// codes round or dropped the line's LF, a row goes red.
func TestReaderRetroFrame(t *testing.T) {
	dir := readerRetroRepo(t, map[string]string{
		"retros/v1.3.0.md":      readerRetroGood("1.2.0", "1.3.0"),
		"docs/retros/v1.4.0.md": readerRetroGood("1.2.0", "1.4.0"),
	})
	root := frame{project: dir, board: dir, boardRel: "", boardInRepo: true}
	docs := frame{project: dir, board: filepath.Join(dir, "docs"), boardRel: "docs/", boardInRepo: true}
	// An outside board's rel is its full path with a /, as board_rel gives it.
	vault := filepath.Join(t.TempDir(), "vault")
	outside := frame{project: dir, board: vault, boardRel: vault + "/", boardInRepo: false}
	for _, tc := range []struct {
		name    string
		f       frame
		version string
		code    int
		out     string
	}{
		{"an empty board rel reads the root's retros/", root, "1.3.0", 0, "covers v1.2.0..v1.3.0, done 2026-11-20\n"},
		{"an empty board rel finds no docs/ file", root, "1.4.0", 1, "no retros/v1.4.0.md at HEAD\n"},
		{"board rel docs/ reads docs/retros/", docs, "1.4.0", 0, "covers v1.2.0..v1.4.0, done 2026-11-20\n"},
		{"board rel docs/ finds no root file", docs, "1.3.0", 1, "no docs/retros/v1.3.0.md at HEAD\n"},
		{"in-repo 0", outside, "1.3.0", 1, "no retro file can be read at HEAD: the board (" + vault + ") is outside the project's repo\n"},
	} {
		code, out, errs := readerRetroRun(tc.f, "HEAD", tc.version, "1.2.0")
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// If the form ran with two arguments or four, reading a ref or taking a fourth as anything, the row
// goes red: each must stop in one line on stderr with exitUsage and print nothing on stdout.
func TestReaderRetroArgs(t *testing.T) {
	f := frame{project: t.TempDir(), board: "/b", boardRel: "b/", boardInRepo: true}
	for _, args := range [][]string{{"HEAD", "1.3.0"}, {"HEAD", "1.3.0", "1.2.0", "x"}} {
		code, out, errs := readerRetroRun(f, args...)
		want := "swarm: _reader retro-done takes a ref, a version and a tag, and was given " + strconv.Itoa(len(args)) + "\n"
		if code != exitUsage || out != "" || errs != want {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, code, out, errs, exitUsage, want)
		}
	}
}
