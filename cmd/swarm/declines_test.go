package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// If _declines stops treating a missing findings.tsv as no declines, hides a file it cannot read
// behind an empty list, or runs with the wrong number of arguments, this goes red. The happy path is
// the differential run's (tests/diff_fixtures_codex.sh), against the Python it replaced.
func TestDeclinesEntryEdges(t *testing.T) {
	dir := t.TempDir()
	const pr = "https://github.com/o/r/pull/12"
	if got := runFixture(t, handoff("", ""), "", "_declines", filepath.Join(dir, "none"), pr); got.code != 0 ||
		got.stdout != "" || got.stderr != "" {
		t.Errorf("_declines of a missing file: code %d, stdout %q, stderr %q; want 0 and nothing", got.code, got.stdout, got.stderr)
	}
	if got := runFixture(t, handoff("", ""), "", "_declines", dir, pr); got.code != declinesFailed ||
		got.stdout != "" || got.stderr == "" {
		t.Errorf("_declines of a folder: code %d, stdout %q, stderr %q; want %d and a line", got.code, got.stdout,
			got.stderr, declinesFailed)
	}
	findings := filepath.Join(dir, "findings.tsv")
	if err := os.WriteFile(findings, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{}, {findings}, {findings, pr, "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_declines"}, args...)...)
		// Written out here, not taken from declines.go, so a change there goes red.
		line := "swarm: _declines takes <findings.tsv> <pr>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_declines %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, got.code, got.stdout,
				got.stderr, exitUsage, line)
		}
	}
}
