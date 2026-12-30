package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// A Claude Code list that fails would read every Claude agent as not waiting, so the poll counts as no
// read: the waits already said are kept and not said again. If the watch took it as nobody waiting,
// this goes red.
func TestWatchFailedClaudeListIsNoRead(t *testing.T) {
	fx := watchTestSetup(t)
	t.Setenv("PATH", fx.root+"/bin:"+os.Getenv("PATH"))
	w := &watchWire{c: &call{store: store.Files{}, frame: frame{project: fx.proj, agentsLog: fx.proj + "/.swarm/agents.tsv"}}}
	if lines, ok := w.waiting(context.Background()); !ok || len(lines) != 1 {
		t.Fatalf("with both lists read: %q, %v; want agent a waiting", lines, ok)
	}
	writeExecutable(t, filepath.Join(fx.root, "bin", "claude"), "#!/bin/sh\nexit 1\n")
	if lines, ok := w.waiting(context.Background()); ok {
		t.Errorf("with claude's list failed: %q, true; want no read", lines)
	}
}
