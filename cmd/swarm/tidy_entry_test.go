package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// tidyEntryGh puts a gh on PATH that logs its arguments to log, prints out and exits with code.
func tidyEntryGh(t *testing.T, log, out, code string) {
	t.Helper()
	bin := t.TempDir()
	body := "#!/bin/sh\necho \"$*\" >> " + log + "\nprintf '%s' '" + out + "'\nexit " + code + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

// close_heads over a repo with an origin lists that origin's open PRs, one head a line, blank lines
// dropped; a gh that fails is HeadsUnknown; a repo with no origin is HeadsNoOrigin and runs no gh. If
// the origin's URL, the open state or the limit went from gh's call, if a failing gh read as no PR, or
// a missing origin as unknown, this goes red.
func TestTidyEntryHeads(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	repo, bare := filepath.Join(root, "repo"), filepath.Join(root, "repo-none")
	baseGit(t, root, "init", "-q", repo)
	baseGit(t, repo, "remote", "add", "origin", "https://github.com/o/r.git")
	baseGit(t, root, "init", "-q", bare)
	log := filepath.Join(root, "gh.log")

	tidyEntryGh(t, log, "story/a\n\n \nboard/b\n", "0")
	heads, end := tidyEntryHeads(git.Repo{}, gh.Host{}, repo)
	if end != tidy.HeadsRead || !slices.Equal(heads, []string{"story/a", "board/b"}) {
		t.Errorf("heads %q, %v; want [story/a board/b], read", heads, end)
	}
	call, _ := os.ReadFile(log)
	want := "pr list -R https://github.com/o/r.git --state open --limit 1000 --json headRefName --jq .[].headRefName\n"
	if string(call) != want {
		t.Errorf("gh ran %q; want %q", call, want)
	}

	tidyEntryGh(t, log, "story/a\n", "1")
	if heads, end := tidyEntryHeads(git.Repo{}, gh.Host{}, repo); end != tidy.HeadsUnknown || heads != nil {
		t.Errorf("a gh that fails: %q, %v; want none, unknown", heads, end)
	}

	_ = os.Remove(log)
	if heads, end := tidyEntryHeads(git.Repo{}, gh.Host{}, bare); end != tidy.HeadsNoOrigin || heads != nil {
		t.Errorf("no origin: %q, %v; want none, no origin", heads, end)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Errorf("no origin ran gh (%v); want no gh run", err)
	}
}

// PaneClosed keeps each pane, its name and its record name, in order and an empty one kept, and
// tidyEntryLog hands them all to one run of bash's _pane-closed arm; with none closed it runs nothing.
// If the form's name, an argument or its order changed, or each pane ran bash on its own, the stub's
// record differs.
func TestTidyEntryPaneClosed(t *testing.T) {
	home := stubHome(t)
	var stdout, stderr bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, frame: readFrame(withHome(home))}
	record := filepath.Join(home, "bin", "record")
	tidyEntryLog(c, nil)
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatalf("no pane closed ran bash (%v); want no run", err)
	}
	var closed []string
	cl := newTidyClosers(&closed)
	cl.PaneClosed("w:2", "sa-done", "")
	cl.PaneClosed("w:3", "", "sb")
	tidyEntryLog(c, closed)
	got, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	want := "arg [_pane-closed]\narg [w:2]\narg [sa-done]\narg []\narg [w:3]\narg []\narg [sb]\nstdin"
	if !strings.HasPrefix(string(got), want) {
		t.Errorf("the bridge gave %q; want it to start %q", got, want)
	}
}
