package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// TestStoryWorktreeStartsAtOriginsDefault: a story's worktree starts at origin's default branch as
// origin has it now, on its story/<slug> branch, though the repo's own checkout is behind. If the start
// went from the repo's HEAD, or from a base that was not fetched first, the builder would work on old
// code: this goes red. It runs real git on a local bare origin.
func TestStoryWorktreeStartsAtOriginsDefault(t *testing.T) {
	b := baseSetup(t)
	seed := b.svcOrigin + ".seed"
	baseGit(t, seed, "commit", "-q", "--allow-empty", "-m", "second")
	baseGit(t, seed, "push", "-q", b.svcOrigin, "trunk")
	want := baseGit(t, seed, "rev-parse", "trunk")
	if behind := baseGit(t, b.svc, "rev-parse", "HEAD"); behind == want {
		t.Fatalf("the repo's HEAD is origin's %q already; the test needs it behind", want)
	}

	var stdout, stderr bytes.Buffer
	w := storyWire{slug: "a", c: &call{stdout: &stdout, stderr: &stderr, store: store.Files{}, frame: frame{project: b.proj}}}
	on, err := w.base(b.svc)
	if err != nil || on != "trunk" {
		t.Fatalf("the story's base %q, %v, stderr %q; want trunk", on, err, stderr.String())
	}
	wt := filepath.Join(b.repos, "svc-wt", "a")
	if err := w.worktreeAdd(b.svc, wt, on); err != nil {
		t.Fatalf("worktreeAdd: %v, stderr %q", err, stderr.String())
	}
	if got := baseGit(t, wt, "rev-parse", "HEAD"); got != want {
		t.Errorf("the worktree starts at %q; want origin's trunk, %q", got, want)
	}
	if got := baseGit(t, wt, "rev-parse", "--abbrev-ref", "HEAD"); got != "story/a\n" {
		t.Errorf("the worktree is on %q; want story/a", got)
	}
}
