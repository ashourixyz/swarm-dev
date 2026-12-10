package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readerStoryPRsURL is the PR the cases look for.
const readerStoryPRsURL = "https://github.com/o/r/pull/7"

// readerStoryPRsBoard makes a project whose docs/stories/ holds each name (with its .md) listing
// the PR in its prs: line, and gives the project.
func readerStoryPRsBoard(t *testing.T, names ...string) string {
	t.Helper()
	proj := t.TempDir()
	dir := filepath.Join(proj, "docs", "stories")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("---\nprs: ["+readerStoryPRsURL+"]\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return proj
}

// readerStoryPRsRun runs the binary's table with args under a frame on project proj and board, and
// gives the exit code, stdout and stderr.
func readerStoryPRsRun(proj, board string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: proj, board: board}}
	return run(entries, args, c), out.String(), errs.String()
}

// If pr-stories printed slugs, or exited 0, when a story cannot be read, pr_held would read "no
// story lists it" and merge a PR whose story costs money; if stories-prs lost ITEM_GONE's 3, a caller
// could not tell a story a merge deleted from one it cannot read. Each row is a form on a board, and
// its exit code, stdout and stderr.
func TestReaderStoryPRs(t *testing.T) {
	ok := readerStoryPRsBoard(t, "a.md", "b.md")
	locked := readerStoryPRsBoard(t, "a.md", "u.md")
	u := filepath.Join(locked, "docs", "stories", "u.md")
	if err := os.Chmod(u, 0); err != nil {
		t.Fatal(err)
	}
	cantRead := "swarm: open " + u + ": permission denied\n"
	if os.Geteuid() == 0 {
		t.Log("root reads u.md anyway, so the unreadable rows are skipped")
	}
	for _, tc := range []struct {
		name, proj   string
		args         []string
		code         int
		out, errs    string
		needsNonRoot bool
	}{
		{"pr-stories, both list it", ok, []string{"pr-stories", readerStoryPRsURL}, 0, "a\nb\n", "", false},
		{"pr-stories, none lists it", ok, []string{"pr-stories", "https://github.com/o/r/pull/8"}, 0, "", "", false},
		{"pr-stories, a story it cannot read", locked, []string{"pr-stories", readerStoryPRsURL}, 1, "", cantRead, true},
		{"stories-prs", ok, []string{"stories-prs"}, 0, "a [" + readerStoryPRsURL + "]\nb [" + readerStoryPRsURL + "]\n", "", false},
		{"stories-prs, a story it cannot read", locked, []string{"stories-prs"}, 1, "a [" + readerStoryPRsURL + "]\n", cantRead, true},
	} {
		if tc.needsNonRoot && os.Geteuid() == 0 {
			continue
		}
		code, out, errs := readerStoryPRsRun(tc.proj, tc.proj+"/docs", append([]string{"_reader"}, tc.args...)...)
		if code != tc.code || out != tc.out || errs != tc.errs {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, code, out, errs, tc.code, tc.out, tc.errs)
		}
	}
}

// If stories-prs read a story that is gone as no value, or as one it cannot read, a caller could not
// list the board again as pr_stories does: b is on the board's list and deleted at its read, so the
// form exits 3 with the rows before it and says nothing.
func TestReaderStoryPRsGone(t *testing.T) {
	proj := readerStoryPRsBoard(t, "a.md")
	b := filepath.Join(proj, "docs", "stories", "b.md")
	c := &call{stdin: strings.NewReader(""), store: readerStoryPRsGoneStore{victim: b},
		frame: frame{project: proj, board: proj + "/docs"}}
	var out, errs strings.Builder
	c.stdout, c.stderr = &out, &errs
	if err := os.WriteFile(b, []byte("---\nprs: x\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code := run(entries, []string{"_reader", "stories-prs"}, c)
	if want := "a [" + readerStoryPRsURL + "]\n"; code != readerStoryPRsGone || out.String() != want || errs.String() != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want %d, %q, nothing", code, out.String(), errs.String(), readerStoryPRsGone, want)
	}
}

// readerStoryPRsGoneStore is the real store, but victim is deleted at its first read, as a merge
// deletes a story between the board's list and its read.
type readerStoryPRsGoneStore struct {
	store.Files
	victim string
}

func (s readerStoryPRsGoneStore) ReadFile(path string) ([]byte, error) {
	if path == s.victim {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	return s.Files.ReadFile(path)
}

// If either form ran with a missing argument, an extra one, or a frame with no board (which would read
// /stories), it would answer a question bash never asked: each stops in one line with exitUsage.
func TestReaderStoryPRsRefusals(t *testing.T) {
	proj := readerStoryPRsBoard(t)
	board := proj + "/docs"
	for _, tc := range []struct {
		name, board string
		args        []string
		want        string
	}{
		{"pr-stories with no URL", board, []string{"_reader", "pr-stories"}, "swarm: _reader pr-stories takes a PR URL, and was given 0 arguments\n"},
		{"pr-stories with two", board, []string{"_reader", "pr-stories", "a", "b"}, "swarm: _reader pr-stories takes a PR URL, and was given 2 arguments\n"},
		{"stories-prs with one", board, []string{"_reader", "stories-prs", "a"}, "swarm: _reader stories-prs takes no arguments, and was given 1\n"},
		{"pr-stories with no board", "", []string{"_reader", "pr-stories", readerStoryPRsURL},
			"swarm: _reader pr-stories needs the frame's board (SWARMDEV_BOARD), the board it reads\n"},
		{"stories-prs with no board", "", []string{"_reader", "stories-prs"},
			"swarm: _reader stories-prs needs the frame's board (SWARMDEV_BOARD), the board it reads\n"},
	} {
		code, out, errs := readerStoryPRsRun(proj, tc.board, tc.args...)
		if code != exitUsage || out != "" || errs != tc.want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, exitUsage, tc.want)
		}
	}
}
