package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// storyTextRepo is a Repo double for the entry: git log names a commit, git show prints show, and
// each call's arguments are logged.
type storyTextRepo struct {
	show  iface.GitResult
	calls []string
}

func (r *storyTextRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, strings.Join(call.Args, " "))
	if call.Args[0] == "log" {
		return iface.GitResult{Stdout: "c0ffee\n"}, nil
	}
	return r.show, nil
}
func (*storyTextRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic("no signer") }
func (*storyTextRepo) LookPath(string) (string, error)                        { panic("no signer") }
func (*storyTextRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic("no probe") }

// storyTextFailWriter is a stdout that takes nothing.
type storyTextFailWriter struct{}

func (storyTextFailWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

// storyTextRun runs the entry on board with args, and gives its exit code, stdout and stderr.
func storyTextRun(board string, repo iface.Repo, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: filepath.Dir(board), board: board}}
	return storyText(c, repo), out.String(), errs.String()
}

// If the entry read another folder than the frame's board, changed the text's bytes (a CRLF, the
// trailing blank lines git show prints), said anything or exited non-zero for a story it could not
// find or a git that failed, as story_text's callers never expect, a row goes red.
func TestStoryTextPrints(t *testing.T) {
	board := filepath.Join(t.TempDir(), "docs")
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(board, "stories", "here.md"), []byte("kind: code\r\n# here"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, slug, out string
		show            iface.GitResult
		calls           int
	}{
		{"a story on the board, its bytes as they are", "here", "kind: code\r\n# here", iface.GitResult{}, 0},
		{"a merged story, git show's bytes as they are", "gone", "kind: code\n\n\n", iface.GitResult{Stdout: "kind: code\n\n\n"}, 2},
		{"a git show that fails: nothing, exit 0", "gone", "", iface.GitResult{Code: 128, Stdout: "part"}, 2},
	} {
		repo := &storyTextRepo{show: tc.show}
		code, out, errs := storyTextRun(board, repo, tc.slug)
		if code != 0 || out != tc.out || errs != "" || len(repo.calls) != tc.calls {
			t.Errorf("%s: code %d, stdout %q, stderr %q after git %q; want 0, %q, nothing after %d git runs",
				tc.name, code, out, errs, repo.calls, tc.out, tc.calls)
		}
	}
}

// If the entry left the table, stopped needing the frame (it reads the board), or took a wrong
// argument count or a stdout that takes nothing for a whole story, a row goes red.
func TestStoryTextStops(t *testing.T) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	// Written out here, not taken from the code, so a change there goes red.
	want := "swarm: _story-text needs the frame bin/swarm.sh sets up: run it through bin/swarm.sh\n"
	if code := run(entries, []string{"_story-text", "s"}, c); code != exitUsage || out.String() != "" || errs.String() != want {
		t.Errorf("no frame: code %d, stdout %q, stderr %q; want %d, nothing, %q", code, out.String(), errs.String(), exitUsage, want)
	}
	board := t.TempDir()
	for _, args := range [][]string{{}, {"a", "b"}} {
		code, out, errs := storyTextRun(board, &storyTextRepo{}, args...)
		want := "swarm: _story-text takes one <slug>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if code != exitUsage || out != "" || errs != want {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, code, out, errs, exitUsage, want)
		}
	}
	var stderr strings.Builder
	c = &call{args: []string{"gone"}, stdin: strings.NewReader(""), stdout: storyTextFailWriter{}, stderr: &stderr,
		store: store.Files{}, frame: frame{project: board, board: board}}
	if code := storyText(c, &storyTextRepo{show: iface.GitResult{Stdout: "text\n"}}); code != exitUsage ||
		stderr.String() != "swarm: _story-text: cannot print: closed\n" {
		t.Errorf("a stdout that takes nothing: code %d, stderr %q; want %d and the cannot-print line", code, stderr.String(), exitUsage)
	}
}
