package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// watchNamesRun runs the entry with args in a frame naming project, board and repos, over the real
// store, and gives its exit code, stdout and stderr.
func watchNamesRun(project, board, repos string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: project, board: board, settings: []setting{{key: reposDirKey, value: repos}}}}
	return watchNames(c), out.String(), errs.String()
}

// The entry reads each story's kind (a board-state file's kind: counts, as fm reads it) and repo:
// lines, and checks clones where repo_dir looks. If --agent stops reading the state file's kind, a
// story whose kind the lead set to lead keeps its repo, and the agent row goes red. If --cloned looks
// anywhere but <repos_dir>/<name>/.git, or stops naming the story in its warning, the cloned row does.
// If the project's own name is dropped or checked for a clone, every row does.
func TestWatchNamesReadsTheStoriesAndClones(t *testing.T) {
	root := t.TempDir()
	project, repos := filepath.Join(root, "proj"), filepath.Join(root, "repos")
	board := filepath.Join(project, "docs")
	write := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(project, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(filepath.Join(repos, "svc", ".git", "HEAD"), "ref: refs/heads/main\n")
	a := filepath.Join(board, "stories", "a.md")
	l := filepath.Join(board, "stories", "l.md")
	g := filepath.Join(board, "stories", "g.md")
	write(a, "---\nkind: code\nrepo: svc\n---\n")
	write(l, "---\nkind: code\nrepo: board\n---\n")
	write(filepath.Join(project, ".swarm", "board-state", "stories", "l"), "kind: lead\n")
	write(g, "---\nkind: code\nrepo: gone\n---\n")
	for _, c := range []struct {
		name      string
		args      []string
		out, errs string
	}{
		{"every story", []string{a, l, g}, "proj board gone svc\n", ""},
		{"agent stories only", []string{"--agent", a, l, g}, "proj gone svc\n", ""},
		{"repos with no clone left out", []string{"--agent", "--cloned", a, l, g}, "proj svc\n",
			"warning: watch: gone has no clone at " + repos + "/gone (story g names it), so watch leaves it out\n"},
		{"a story file that is not there", []string{"--cloned", filepath.Join(board, "stories", "none.md")}, "proj\n", ""},
	} {
		code, out, errs := watchNamesRun(project, board, repos, c.args...)
		if code != 0 || out != c.out || errs != c.errs {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, %q", c.name, code, out, errs, c.out, c.errs)
		}
	}
	// Written out here, not taken from watch_names.go, so a change there goes red.
	want := "swarm: _watch-names takes [--agent] [--cloned] [<story file>...], and was given --lead\n"
	if code, out, errs := watchNamesRun(project, board, repos, "--lead", a); code != exitUsage || out != "" || errs != want {
		t.Errorf("an unknown flag: code %d, stdout %q, stderr %q; want %d, nothing, %q", code, out, errs, exitUsage, want)
	}
}
