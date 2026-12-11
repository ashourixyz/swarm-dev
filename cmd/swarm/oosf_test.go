package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// If _out-of-scope-findings stops handing its day to the rules, prints a line without its newline,
// stops dying with bash's line on a bad day, or runs with the wrong number of arguments, this goes
// red. The rows themselves are internal/findingsopen's test, and the differential run's
// (tests/diff_fixtures_oosf_body.sh), against the bash function.
func TestOosfEntry(t *testing.T) {
	findings := filepath.Join(t.TempDir(), "findings.tsv")
	if err := os.WriteFile(findings, []byte("2026-11-12\tk\to/r#1\tlater\tdeclined\tcodex\tdeferred\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		day, want string
	}{
		{"2026-11-12", "deferred\t2026-11-12 k o/r#1: later\n"},
		{"2026-11-13", ""},
	} {
		got := runFixture(t, handoff("", ""), "", "_out-of-scope-findings", findings, c.day)
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_out-of-scope-findings from %s: code %d, stdout %q, stderr %q, writes %q; want 0, %q and nothing else",
				c.day, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
	got := runFixture(t, handoff("", ""), "", "_out-of-scope-findings", findings, "Nov 12")
	if line := "swarm: out_of_scope_findings: not a YYYY-MM-DD day: Nov 12\n"; got.code != 1 || got.stdout != "" || got.stderr != line {
		t.Errorf("_out-of-scope-findings from a bad day: code %d, stdout %q, stderr %q; want 1 and %q", got.code, got.stdout, got.stderr, line)
	}
	for _, args := range [][]string{{}, {findings, "2026-11-12", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_out-of-scope-findings"}, args...)...)
		// Written out here, not taken from oosf.go, so a change there goes red.
		line := "swarm: _out-of-scope-findings takes <findings> [<day>], and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_out-of-scope-findings %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, got.code,
				got.stdout, got.stderr, exitUsage, line)
		}
	}
}
