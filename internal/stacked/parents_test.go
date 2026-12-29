package stacked

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// parentsTestdata is where the events log and what the bash printed for it live.
const parentsTestdata = "testdata/parents"

// parentsModes are the three modes, by the word recorded.tsv names each with.
var parentsModes = map[string]ParentsMode{"none": ParentsNone, "on": ParentsOn, "left": ParentsLeft}

// parentsReadRows is events.tsv's rows, as the wiring reads them: each line split on tabs.
func parentsReadRows(t *testing.T) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(parentsTestdata, "events.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

// parentsRecorded is what the bash printed, keyed by child, then by mode word. testdata/parents/
// record.sh recorded each want in base64, newline and all.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/stacked/testdata/parents/record.sh
func parentsRecorded(t *testing.T) map[string]map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(parentsTestdata, "recorded.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) != 3 {
			t.Fatalf("recorded.tsv: %q is not child, mode and want", line)
		}
		want, err := base64.StdEncoding.DecodeString(cols[2])
		if err != nil {
			t.Fatalf("recorded.tsv: %q: %v", line, err)
		}
		if out[cols[0]] == nil {
			out[cols[0]] = map[string]string{}
		}
		out[cols[0]][cols[1]] = string(want)
	}
	return out
}

// TestParentsMatchesTheBash catches a Parents that reads a stacked event differently from
// stacked_parents: if a close stops dropping the event, or the key=value tail stays in the outcome,
// or a mode gives the wrong parents, this goes red on the case that names it. Every child in the
// log, in each mode, is compared with what the bash printed.
func TestParentsMatchesTheBash(t *testing.T) {
	rows, recorded := parentsReadRows(t), parentsRecorded(t)
	children := map[string]bool{"nobody": true}
	for _, row := range rows {
		children[row[parentsTargetCol]] = true
	}
	names := make([]string, 0, len(children))
	for child := range children {
		names = append(names, child)
	}
	sort.Strings(names)
	for _, child := range names {
		for word, mode := range parentsModes {
			want, ok := recorded[child][word]
			if !ok {
				t.Errorf("recorded.tsv has no line for %s, %s", child, word)
				continue
			}
			if got := Parents(rows, child, mode) + "\n"; got != want {
				t.Errorf("Parents(%s, %s) = %q, the bash printed %q", child, word, got, want)
			}
		}
	}
	if len(recorded) != len(children) {
		t.Errorf("recorded.tsv names %d children, the log %d", len(recorded), len(children))
	}
}

// TestParentsWants catches a recording that no longer shows what a case is named for: each want
// below is what the Done when names, so a re-record that changed one fails here and not unseen.
func TestParentsWants(t *testing.T) {
	rows := parentsReadRows(t)
	for _, tc := range []struct {
		name, child string
		mode        ParentsMode
		want        string
	}{
		{"every parent, one left out", "p-one", ParentsNone, "r3 r1 r2"},
		{"on, one left out", "p-one", ParentsOn, "r3 r1"},
		{"left, one left out", "p-one", ParentsLeft, "r2"},
		{"every parent, two left out", "p-two", ParentsNone, "a b c"},
		{"on, two left out", "p-two", ParentsOn, "a"},
		{"left, two left out", "p-two", ParentsLeft, "b c"},
		{"every parent, none left out", "p-none", ParentsNone, "r1 r2"},
		{"left, none left out", "p-none", ParentsLeft, ""},
		{"a stacked event with no story after it", "p-nostory", ParentsOn, "r1"},
		{"a failed story drops the event", "p-failed", ParentsNone, ""},
		{"a close drops the event", "p-close", ParentsNone, ""},
		{"a close: drops the event", "p-closecolon", ParentsNone, ""},
		{"a reset drops the event", "p-reset", ParentsNone, ""},
		{"a close leaves the last ok build's parents", "p-close-after-ok", ParentsNone, "r1"},
		{"a later ok build with no stacked event", "p-rebuilt", ParentsNone, ""},
		{"another child's rows between this child's", "p-mixed", ParentsOn, "r1"},
		{"an outcome with a key=value tail", "p-tail", ParentsNone, "r1 r2"},
		{"an outcome with a key=value tail, left", "p-tail", ParentsLeft, "r2"},
	} {
		if got := Parents(rows, tc.child, tc.mode); got != tc.want {
			t.Errorf("%s: Parents(%s, %q) = %q, want %q", tc.name, tc.child, tc.mode, got, tc.want)
		}
	}
}
