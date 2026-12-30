package report

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The checks of the bash tests of model fit (now TestFlowModelFit, internal/sections) and of
// tests/log_finding_test.sh whose values no command prints, moved here with the strings they want as
// they were.

// movedChecksRows is what a findings read at width gives for lines, with codex the one reviewer
// log-finding takes.
func movedChecksRows(t *testing.T, width int, lines ...string) [][]string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "findings.tsv")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Findings{Store: store.Files{}, Getenv: func(string) string { return "codex" }}
	rows, err := r.FindingRows(path, nil, width)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// Beside TestFlowModelFit (internal/sections): "a mergedAt that does not parse, or has no offset, is
// skipped and counted on stderr". If ReworkOf took a mergedAt with no offset as UTC, #2 would fix #1 or
// be fixed by #3; if it dropped the bad ones unsaid, the line would go.
func TestMovedChecksBadMergedAt(t *testing.T) {
	got, line := ReworkOf([]MergedPR{
		{Key: "o/r#1", MergedAt: "garbage"},
		{Key: "o/r#2", MergedAt: "2026-10-02T00:00:00", Text: "Fix #1"},
		{Key: "o/r#3", MergedAt: "2026-10-03T00:00:00Z", Text: "Fix #2"},
	}, nil, Judge{Every: true})
	set := "set()" // Python's empty set
	if len(got) != 0 {
		set = fmt.Sprint(got)
	}
	if want := "rework: skipped 2 merged PRs whose mergedAt does not parse, as o/r#1\nset()"; line+"\n"+set != want {
		t.Errorf("the skipped line and the reworked PRs: %q, want %q", line+"\n"+set, want)
	}
}

// From log_finding_test.sh: "a row without --round and one with it both read, the first as round
// unknown". If a read stopped padding a short row, or dropped a column before the round, this goes red.
func TestMovedChecksRound(t *testing.T) {
	var got []string
	for _, f := range movedChecksRows(t, maxCols,
		"2026-10-01\tk\to/r#94\tt\tdeclined\tcodex\tnit",
		"2026-10-01\tk\to/r#94\tt\tfixed\tcodex",
		"2026-10-01\tk\to/r#94\tt\tfixed\tcodex\t\t2",
		"2026-10-01\tk\to/r#94\tt\tdeclined\tcodex\tnit\t1",
	) {
		if f[4] == "fixed" { // outcome-scan: ok findings.tsv's outcome, not events.tsv's
			got = append(got, "('"+f[4]+"', '"+f[7]+"')") // outcome-scan: ok findings.tsv's outcome, not events.tsv's
		}
	}
	if want := "('fixed', '')|('fixed', '2')"; strings.Join(got, "|") != want {
		t.Errorf("outcome and round of the fixed rows: %s, want %s", strings.Join(got, "|"), want)
	}
}

// From log_finding_test.sh: "finding_rows reads a 9-field row as its 8-field twin", at width 8 and at
// the default. If a read refused a ninth column, or let it move another, the two would differ.
func TestMovedChecksNinthField(t *testing.T) {
	eight := "2026-10-01\tk\to/r#96\tt\tdeclined\tcodex\tnit\t2"
	nine := eight + "\tthe builder says so"
	for _, width := range []int{maxCols, minWidth} {
		r8, r9 := movedChecksRows(t, width, eight), movedChecksRows(t, width, nine)
		if len(r9) != 1 {
			t.Fatalf("width %d: the 9-field row reads %q, want one row", width, r9)
		}
		same := map[bool]string{true: "True", false: "False"}[reflect.DeepEqual(r8, r9)]
		if got, want := same+"|('fixed', '"+r9[0][4]+"')", "True|('fixed', 'declined')"; got != want {
			t.Errorf("width %d: the 8-field row reads %q and the 9-field one %q: %s, want %s", width, r8, r9, got, want)
		}
	}
}
