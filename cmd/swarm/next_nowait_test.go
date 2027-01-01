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

// nextNowaitTestRun runs entry (nextCmd or nextStepWork) on project's empty board, and gives its stdout and
// stderr.
func nextNowaitTestRun(t *testing.T, project string, entry func(*call) int) (string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, store: store.Files{},
		frame: frame{project: project, board: filepath.Join(project, "docs"), env: statusArmsFrameEnv(nextArmsFx{proj: project})}}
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

	freshStep, _ := nextNowaitTestRun(t, project, nextStepWork)
	freshNext, _ := nextNowaitTestRun(t, project, nextCmd)
	if strings.Contains(freshNext, "no-wait:") {
		t.Errorf("next with a fresh seen file printed the line: %q", freshNext)
	}

	old := time.Now().Add(-time.Duration(next.NoWaitMinutes)*time.Minute - time.Minute)
	if err := os.Chtimes(seen, old, old); err != nil {
		t.Fatal(err)
	}
	staleStep, _ := nextNowaitTestRun(t, project, nextStepWork)
	if staleStep != freshStep || strings.Contains(staleStep, "no-wait:") {
		t.Errorf("_step with a stale seen file = %q; want it as with a fresh one, %q", staleStep, freshStep)
	}
	staleNext, _ := nextNowaitTestRun(t, project, nextCmd)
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

// nextNowaitTestStale is a project with an empty board whose wait --lead last polled 16 minutes ago.
func nextNowaitTestStale(t *testing.T) string {
	t.Helper()
	t.Setenv(nextEnvHerdr, "")
	project := t.TempDir()
	nextTestWrite(t, filepath.Join(project, "docs", "stories", "README.md"), "# Stories\n")
	seen := filepath.Join(project, ".swarm", "lead", "seen")
	nextTestWrite(t, seen, "\n")
	old := time.Now().Add(-time.Duration(next.NoWaitMinutes)*time.Minute - time.Minute)
	if err := os.Chtimes(seen, old, old); err != nil {
		t.Fatal(err)
	}
	return project
}

// Two runs of next from the lead's pane with no watcher for 16 minutes both print the line, and log one
// lead-woken event of kind no-wait between them; _step logs none. If next logged on each run, or its own
// event hid the line from the second, or _step logged, this goes red.
func TestNextNowaitLogsOncePerStop(t *testing.T) {
	project := nextNowaitTestStale(t)
	t.Setenv(nextEnvPane, "w:lead")
	log := filepath.Join(project, ".swarm", "events.tsv")
	nextNowaitTestRun(t, project, nextStepWork)
	if b, err := os.ReadFile(log); err == nil && strings.Contains(string(b), "lead-woken") {
		t.Errorf("_step logged %q; want no lead-woken line", b)
	}
	for i := range 2 {
		if out, errs := nextNowaitTestRun(t, project, nextCmd); !strings.Contains(out, "no-wait: ") || strings.Contains(errs, "no-wait") {
			t.Errorf("run %d of next = %q, stderr %q; want the no-wait: line and no warning of it", i+1, out, errs)
		}
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "\tlead-woken\t-\tw:lead\tok (no-wait)"); n != 1 || strings.Count(string(b), "lead-woken") != 1 {
		t.Errorf("events.tsv = %q; want one lead-woken line, of kind no-wait", b)
	}
}

// An events.tsv next may not write to (the checkout the tests run from) costs the event, never the line:
// stderr says it was not logged.
func TestNextNowaitPrintsUnlogged(t *testing.T) {
	project := nextNowaitTestStale(t)
	t.Setenv(nextEnvPane, "")
	t.Setenv("SWARM_FORBID_PROJECT", project)
	out, errs := nextNowaitTestRun(t, project, nextCmd)
	if !strings.Contains(out, "no-wait: ") || !strings.Contains(errs, "swarm: no-wait: the line was not logged: SWARM_FORBID_PROJECT") {
		t.Errorf("next = %q, stderr %q; want the line, and a warning that it was not logged", out, errs)
	}
	if b, err := os.ReadFile(filepath.Join(project, ".swarm", "events.tsv")); err == nil && strings.Contains(string(b), "lead-woken") {
		t.Errorf("events.tsv = %q; want no lead-woken line", b)
	}
}
