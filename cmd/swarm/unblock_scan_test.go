package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// unblockScanProject is a git project with a commit, whose board docs/ has the active epic e with no
// story, so e was never planned. It gives the call that reads it.
func unblockScanProject(t *testing.T) *call {
	t.Helper()
	p := t.TempDir()
	epic := filepath.Join(p, "docs", "epics", "e.md")
	for _, dir := range []string{filepath.Dir(epic), filepath.Join(p, "docs", "stories")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(epic, []byte("---\nstatus: active\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-qm", "board"}} {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p, "-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	return &call{frame: frame{project: p, board: filepath.Join(p, "docs")}, store: store.Files{}}
}

// TestUnblockScanPlannedCut: a read the call's context cuts is an error. If someone drops the check, the
// cut git reads as a board with no history, so a never-planned epic counts as done and what depends on
// it starts.
func TestUnblockScanPlannedCut(t *testing.T) {
	c := unblockScanProject(t)
	if planned, err := c.epicPlanned("e"); planned || err != nil {
		t.Fatalf("epicPlanned with no cut = %v, %v; want false and no error", planned, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c.ctx = ctx
	if planned, err := c.epicPlanned("e"); planned || !errors.Is(err, context.Canceled) {
		t.Errorf("epicPlanned cut = %v, %v; want false and context.Canceled", planned, err)
	}
}
