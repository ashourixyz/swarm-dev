package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
)

// epicReaderTestBound bounds each git the test runs itself.
const epicReaderTestBound = time.Minute

// epicReaderGit runs git in dir, failing the test when it fails, and gives its stdout.
func epicReaderGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), epicReaderTestBound)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return string(out)
}

// The board reader reads the base with the real git in the worktree it is given, and the head
// through the call's store. If epicReaderBoard runs git in the project, or reads the head from
// anywhere but the worktree, this goes red.
func TestEpicReaderBoard(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	wt := t.TempDir()
	epicReaderGit(t, wt, "init", "-q", "--template=", "-b", "main")
	if err := os.WriteFile(filepath.Join(wt, "e.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	epicReaderGit(t, wt, "add", "e.md")
	epicReaderGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	epicReaderGit(t, wt, "update-ref", "refs/remotes/origin/main", "HEAD")
	if err := os.WriteFile(filepath.Join(wt, "e.md"), []byte("head\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &call{store: store.Files{}, frame: frame{project: t.TempDir()}}
	r := epicReaderBoard(c, wt, "main", "R100\told.md\te.md")
	base, berr := r.Base("e.md")
	head, herr := r.Head("e.md")
	from, _ := r.From("e.md")
	if string(base) != "base\n" || berr != nil || string(head) != "head\n" || herr != nil || from != "old.md" {
		t.Errorf("base %q (%v), head %q (%v), from %q; want base, head and old.md", base, berr, head, herr, from)
	}
}

// The merge reader reads the PR through the gh on PATH, and fetches the base into the frame's
// project with the real git. If epicReaderMerge leaves the host unset, fetches into another folder or
// drops the PR's fields, this goes red.
func TestEpicReaderMerge(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	origin, project := filepath.Join(root, "origin"), filepath.Join(root, "project")
	for _, dir := range []string{origin, project} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		epicReaderGit(t, dir, "init", "-q", "--template=", "-b", "main")
	}
	epicReaderGit(t, origin, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "base")
	epicReaderGit(t, project, "remote", "add", "origin", origin)
	// The stub gh prints its last argument, the API path it was asked.
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nfor a; do :; done; printf '%s' \"$a\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	c := &call{store: store.Files{}, frame: frame{project: project}}
	r := epicReaderMerge(c, epicguard.MergeReader{GHRepo: "o/r", PR: "7", BaseBranch: "main", HeadSHA: "abc", Wait: 30})
	base, err := r.Base("e.md")
	if want := "repos/o/r/contents/e.md?ref=main"; string(base) != want || err != nil {
		t.Errorf("Base(e.md) = %q, %v; want %q", base, err, want)
	}
	ref, err := r.Ref()
	if ref != "origin/main" || err != nil {
		t.Errorf("Ref() = %q, %v; want origin/main", ref, err)
	}
	if got, want := epicReaderGit(t, project, "rev-parse", "origin/main"), epicReaderGit(t, origin, "rev-parse", "main"); got != want {
		t.Errorf("the project's origin/main is %q; want origin's main, %q", got, want)
	}
}
