package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// tidyEntryRun runs the tidy entry the table holds, with args under environ and the real store.
func tidyEntryRun(environ []string, args ...string) result {
	var stdout, stderr bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, frame: readFrame(environ), store: store.Files{}}
	code := entries["tidy"].run(c)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// The tidy entry's --yes keeps a worktree whose branch gh lists as an open PR's head, and writes the
// pane-closed line of the pane it closed. If the entry passed closers that read no PR, the worktree
// would go; if they logged nothing, events.tsv would hold no line.
func TestTidyEntryReadsPRsAndLogsPanes(t *testing.T) {
	w := tidyCmdSetup(t)
	writeExecutable(t, filepath.Join(w.bin, "gh"), "#!/bin/sh\necho \"gh $*\" >> "+w.log+"\necho story/old\n")
	if err := os.MkdirAll(filepath.Join(w.proj, ".swarm"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := tidyEntryRun(tidyCmdFrame(w, "HERDR_ENV=1", "HERDR_PANE_ID=w:1"), "--yes")
	kept := "  keep    old  its branch story/old has an open PR\n"
	if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, "closed 1\n") || !strings.Contains(got.stdout, kept) {
		t.Errorf("tidy --yes: code %d, stdout %q, stderr %q; want 0, closed 1 and %q in it, nothing", got.code, got.stdout, got.stderr, kept)
	}
	if _, err := os.Stat(w.tree); err != nil {
		t.Errorf("tidy --yes: worktree %v; want it kept, as its branch's PR is open", err)
	}
	log, err := os.ReadFile(filepath.Join(w.proj, ".swarm", "events.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if line := string(log); strings.Count(line, "\n") != 1 || !strings.Contains(line, "\tpane-closed\ttb\t") || !strings.Contains(line, "pane=w:2") {
		t.Errorf("events.tsv holds %q; want one pane-closed line for tb with pane=w:2", line)
	}
}

// With no backlog conductor's name in the frame, as binary_run leaves it for an entry
// BINARY_BACKLOG_ENTRIES does not name, tidy dies before it runs herdr, gh or a removal. If it went on
// with closers it could not build, it would close panes it then could not log.
func TestTidyEntryNeedsItsFrame(t *testing.T) {
	w := tidyCmdSetup(t)
	env := slices.DeleteFunc(tidyCmdFrame(w, "HERDR_ENV=1", "HERDR_PANE_ID=w:1"), func(kv string) bool {
		return strings.HasPrefix(kv, frameEnvBacklogConductor+"=")
	})
	got := tidyEntryRun(env, "--yes")
	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: tidy: "+frameEnvBacklogConductor+" is unset") {
		t.Errorf("tidy with no backlog conductor: code %d, stdout %q, stderr %q; want 1, nothing, the unset field", got.code, got.stdout, got.stderr)
	}
	if calls := tidyCmdCalls(t, w); calls != "" {
		t.Errorf("tidy with no backlog conductor ran %q; want nothing", calls)
	}
}
