package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// If optimise starts taking an argument it does not know, or --file a number list it cannot use, so
// a typo files the wrong stories, this goes red. A bad call fails before any read, writing nothing.
func TestOptimiseArguments(t *testing.T) {
	picks, err := optPicks([]string{"--file", "3,1"})
	if err != nil || !slices.Equal(picks, []int{3, 1}) {
		t.Errorf("--file 3,1: %v %v, want [3 1]", picks, err)
	}
	if picks, err := optPicks(nil); err != nil || picks != nil {
		t.Errorf("no arguments: %v %v, want none", picks, err)
	}
	for _, args := range [][]string{{"--file"}, {"--file", "0"}, {"--file", "1,x"}, {"--file", ""}, {"--since", "2026-12-01"}, {"--file", "1", "2"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"optimise"}, args...)...)
		if got.code != exitUsage || got.stdout != "" || len(got.writes) != 0 {
			t.Errorf("optimise %q: code %d, stdout %q, writes %v; want %d and nothing", args, got.code, got.stdout, got.writes, exitUsage)
		}
	}
}

// If a branch with a slash stops being one URL path segment, the rules and protection reads ask
// GitHub for the wrong path and every required-check finding goes, so this goes red.
func TestOptSegment(t *testing.T) {
	if got := optSegment("release/v1.2_x~#"); got != "release%2Fv1.2_x~%23" {
		t.Errorf("optSegment: %q", got)
	}
}

// optTidyStub is a bin/swarm.sh whose tidy prints the file tidy-list beside it, after it records its
// arguments in the file tidy-args; any other command fails.
const optTidyStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
[[ "$1" == tidy ]] || exit 9
printf '%s\n' "$*" > "$d/tidy-args"
cat "$d/tidy-list"
`

// optTidyRun runs the public optimise over a fixture project whose last tidy --yes was ago, with
// tidy_minutes = 60 and a stub tidy whose list is list. It returns optimise's stdout and the stub's
// arguments ("" when tidy never ran).
func optTidyRun(t *testing.T, ago time.Duration, list string) (string, string) {
	t.Helper()
	home, project := t.TempDir(), t.TempDir()
	t.Setenv(envUserHome, home)                                // no test cap of the machine's
	t.Setenv(reportBudgetEnv, reportBudgetOff)                 // the budget check has its own tests (report_budget_test.go)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(project)) // no repo above it, so no gh read
	for path, body := range map[string]string{
		filepath.Join(home, "bin", "swarm.sh"):         optTidyStub,
		filepath.Join(home, "bin", "tidy-list"):        list,
		filepath.Join(project, ".swarm", "events.tsv"): time.Now().Add(-ago).UTC().Format(time.RFC3339) + "\ttidy\t-\tp\tok ~~ version=1\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := append(withHome(home), "SWARMDEV_PROJECT="+project, "SWARMDEV_BOARD="+filepath.Join(project, "docs"),
		"SWARMDEV_CFG_tidy_minutes=60", "SWARMDEV_SRC_tidy_minutes=default")
	r := runFixture(t, env, "", "optimise")
	if r.code != 0 {
		t.Fatalf("optimise: code %d, stderr %q", r.code, r.stderr)
	}
	args, _ := os.ReadFile(filepath.Join(home, "bin", "tidy-args"))
	return r.stdout, string(args)
}

// If optimise stops flagging an overdue tidy that tidy's list says has a pane to close, counts a
// worktree tidy keeps (one with uncommitted work), runs tidy with --yes, or runs it when the last tidy
// is recent, this goes red.
func TestOptimiseOverdueTidy(t *testing.T) {
	item := "1. tidy: the last swarm.sh tidy --yes was 180 min ago, more than 2 times tidy_minutes (60 min), " +
		"and swarm.sh tidy lists 1 pane or worktree it would tidy. Fix: swarm.sh tidy --yes.\n"
	pane := "  review-a-done  retired  [tabs-1 w1:p2]\n(swarm.sh tidy --yes closes them)\nworktrees: none under /p-wt\n"
	out, args := optTidyRun(t, 3*time.Hour, pane)
	if !strings.HasPrefix(out, item) || args != "tidy\n" {
		t.Errorf("an overdue tidy with a closable pane: stdout %q, tidy ran with %q; want it to start %q, and tidy alone", out, args, item)
	}
	kept := "no pane to close\nworktrees under /p-wt:\n  keep    wip  it has uncommitted work\nno worktree to remove\n"
	out, args = optTidyRun(t, 3*time.Hour, kept)
	if strings.Contains(out, "tidy --yes") || args != "tidy\n" {
		t.Errorf("an overdue tidy whose only worktree has uncommitted work: stdout %q, tidy ran with %q; want no tidy item, tidy alone", out, args)
	}
	out, args = optTidyRun(t, 30*time.Minute, pane)
	if strings.Contains(out, "tidy --yes") || args != "" {
		t.Errorf("a recent tidy: stdout %q, tidy ran with %q; want no tidy item, and no tidy run", out, args)
	}
}

// If optimise reads a cap file that is no regular file, such as a FIFO, whose read blocks until a
// writer comes, optimise hangs before it prints a line; if it keeps the newline test.sh's $(cat) drops,
// a cap of 6 reads as one test.sh refuses. Either way this goes red.
func TestOptTestCap(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envUserHome, home)
	path := filepath.Join(home, ".swarm", "test-cap")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &call{store: &recordingStore{}}
	if tc, skipped := optTestCap(c, nil); tc.Value != "6" || tc.Unread || tc.Changed.IsZero() || len(skipped) != 0 {
		t.Errorf("a cap file holding 6: %+v, skipped %q; want 6, its time, and nothing skipped", tc, skipped)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	type got struct {
		unread  bool
		skipped []string
	}
	done := make(chan got, 1)
	go func() {
		tc, skipped := optTestCap(c, nil)
		done <- got{tc.Unread, skipped}
	}()
	select {
	case g := <-done:
		if !g.unread || len(g.skipped) != 1 || !strings.HasPrefix(g.skipped[0], "test cap: "+path+" is no regular file") {
			t.Errorf("a cap file that is a FIFO: unread %v, skipped %q; want it unread and one test cap: line naming it", g.unread, g.skipped)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a cap file that is a FIFO: optTestCap still reading after 5 s")
	}
}
