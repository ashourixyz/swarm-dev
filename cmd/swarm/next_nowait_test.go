package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// nextNowaitTestReads is a swarm.sh that answers the bash reads next still makes (_next-reads) as on
// an empty board: no red main, and no no-agent read.
const nextNowaitTestReads = "#!/bin/sh\ncase \"$1 $2\" in \"_next-reads red\"|\"_next-reads step\") printf 'no-agent-exit\\t2\\n' ;; esac\n"

// nextNowaitTestRun runs entry (nextCmd or nextStepWork) on project's empty board, its bash reads
// answered by home's swarm.sh, and gives its stdout and stderr.
func nextNowaitTestRun(t *testing.T, project, home string, entry func(*call) int) (string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, store: store.Files{},
		frame: frame{project: project, board: filepath.Join(project, "docs"), home: home}}
	if code := entry(c); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
	return out.String(), errb.String()
}

// If nextCmd printed the no-wait: line before Report's lines, the step would no longer be next's first
// line after the front lines; if nextStepWork printed it, _step (the lead's Stop hook and /epic's read)
// would change; and if the wiring read another seen file than wait --lead's, the line would never
// come: this goes red. The board is empty, so the step is done and its why follows it.
func TestNextNowaitAfterTheStep(t *testing.T) {
	t.Setenv(nextEnvPane, "")
	t.Setenv(nextEnvHerdr, "")
	project := t.TempDir()
	nextTestWrite(t, filepath.Join(project, "docs", "stories", "README.md"), "# Stories\n")
	seen := filepath.Join(project, ".swarm", "lead", "seen") // the file wait --lead rewrites, spelled out, not the wiring's constant

	nextTestWrite(t, seen, "\n")
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(home, "bin", "swarm.sh"), nextNowaitTestReads)

	freshStep, _ := nextNowaitTestRun(t, project, home, nextStepWork)
	freshNext, _ := nextNowaitTestRun(t, project, home, nextCmd)
	if strings.Contains(freshNext, "no-wait:") {
		t.Errorf("next with a fresh seen file printed the line: %q", freshNext)
	}

	old := time.Now().Add(-time.Duration(next.NoWaitMinutes)*time.Minute - time.Minute)
	if err := os.Chtimes(seen, old, old); err != nil {
		t.Fatal(err)
	}
	staleStep, _ := nextNowaitTestRun(t, project, home, nextStepWork)
	if staleStep != freshStep || strings.Contains(staleStep, "no-wait:") {
		t.Errorf("_step with a stale seen file = %q; want it as with a fresh one, %q", staleStep, freshStep)
	}
	staleNext, _ := nextNowaitTestRun(t, project, home, nextCmd)
	lines := strings.Split(strings.TrimRight(staleNext, "\n"), "\n")
	freshLines := strings.Split(strings.TrimRight(freshNext, "\n"), "\n")
	want := "no-wait: no swarm.sh wait --lead has run for 16 min, exit: swarm.sh wait --lead, in the background"
	if len(lines) != len(freshLines)+1 || lines[len(lines)-1] != want {
		t.Fatalf("next with a stale seen file = %q; want %q, then %q", staleNext, freshNext, want)
	}
	if got := strings.Join(lines[:len(lines)-1], "\n") + "\n"; got != freshNext {
		t.Errorf("next's lines before the no-wait: line = %q; want them as with a fresh seen file, %q", got, freshNext)
	}
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "done") {
		t.Errorf("next's lines = %q; want the step and its why before the no-wait: line", lines)
	}
}
