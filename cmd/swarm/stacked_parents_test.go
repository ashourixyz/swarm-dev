package main

// These tests check the wiring of _stacked-parents: the frame's events.tsv is the log it reads, each mode
// word reaches stacked.Parents, its line ends in a newline, a missing log reads as no parents, and a log
// it cannot read or arguments it does not take fail. The rule itself is internal/stacked's Parents,
// whose tests replay what the bash printed; tests/stacked_test.sh and tests/events_tail_merge_test.sh
// drive the entry through stacked_parents.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// stackedParentsTestLog is an events.tsv where child stacked on p and left q out, then its build was
// done; gone stacked on p and was closed; and other stacked on r, its build still starting. child's
// stacked row carries a key=value tail, which Parents reads past.
const stackedParentsTestLog = "2026-12-01T00:00:00Z\tstacked\tchild\tw:p\tok (on p; left q: conflicts with p in f.txt)" +
	eventsoutcome.Sep + "round=1\n" +
	"2026-12-01T00:00:01Z\tstory\tchild\tw:p\tok\n" +
	"2026-12-01T00:00:02Z\tstacked\tgone\tw:p\tok (on p)\n" +
	"2026-12-01T00:00:03Z\tclose\tgone\tw:p\tok\n" +
	"2026-12-01T00:00:04Z\tstacked\tother\tw:p\tok (on r)\n"

// stackedParentsTestCall is a call of the entry with args, its frame naming log as events.tsv.
func stackedParentsTestCall(log string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	var out, errs bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: filepath.Dir(log), eventsLog: log}}
	return c, &out, &errs
}

// stackedParentsTestWrite writes the test log into a new folder, and gives its path.
func stackedParentsTestWrite(t *testing.T) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "events.tsv")
	if err := os.WriteFile(log, []byte(stackedParentsTestLog), 0o644); err != nil {
		t.Fatal(err)
	}
	return log
}

// If the entry read a log other than the frame's, passed a mode word wrongly, or dropped the newline
// bash's awk printed, a handover would name the wrong Merge after and a review brief the wrong stack:
// this goes red.
func TestStackedParentsModes(t *testing.T) {
	log := stackedParentsTestWrite(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"child"}, "p q\n"},
		{[]string{"child", ""}, "p q\n"},
		{[]string{"child", "on"}, "p\n"},
		{[]string{"child", "left"}, "q\n"},
		{[]string{"gone"}, "\n"},
		{[]string{"other", "on"}, "r\n"},
		{[]string{"nobody"}, "\n"},
	} {
		c, out, errs := stackedParentsTestCall(log, tc.args...)
		if code := stackedParentsCmd(c); code != 0 || out.String() != tc.want || errs.String() != "" {
			t.Errorf("%q: exit %d, printed %q, said %q; want 0, %q and nothing", tc.args, code, out.String(), errs.String(), tc.want)
		}
	}
}

// If a log that is not there, or a frame that names none, failed the read, every story on a project
// that has logged no event yet would fail its review brief: this goes red.
func TestStackedParentsNoLog(t *testing.T) {
	for _, log := range []string{filepath.Join(t.TempDir(), "events.tsv"), ""} {
		c, out, errs := stackedParentsTestCall(log, "child", "on")
		if code := stackedParentsCmd(c); code != 0 || out.String() != "\n" || errs.String() != "" {
			t.Errorf("log %q: exit %d, printed %q, said %q; want 0, an empty line and nothing", log, code, out.String(), errs.String())
		}
	}
}

// If a log that is there but cannot be read gave an empty line, a caller would read a failed read as a
// build with no parents: this goes red.
func TestStackedParentsUnreadable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "events.tsv")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	c, out, errs := stackedParentsTestCall(dir, "child")
	if code := stackedParentsCmd(c); code != exitStackedParentsRead || out.String() != "" || !strings.Contains(errs.String(), dir) {
		t.Errorf("a log that is a folder: exit %d, printed %q, said %q; want %d, nothing, and the log named",
			code, out.String(), errs.String(), exitStackedParentsRead)
	}
}

// If the entry took no child, a third word, or a mode it does not know, a caller's typo would read as
// every parent: this goes red.
func TestStackedParentsUsage(t *testing.T) {
	log := stackedParentsTestWrite(t)
	for _, args := range [][]string{nil, {"child", "on", "x"}, {"child", "all"}} {
		c, out, _ := stackedParentsTestCall(log, args...)
		if code := stackedParentsCmd(c); code != exitUsage || out.String() != "" {
			t.Errorf("%q: exit %d, printed %q; want %d and nothing", args, code, out.String(), exitUsage)
		}
	}
}

// If the entry were not in the table, or main did not hand it the frame's SWARMDEV_EVENTS_LOG, bash's
// stacked_parents would fail or read no log: this goes red.
func TestStackedParentsThroughMain(t *testing.T) {
	log := stackedParentsTestWrite(t)
	env := []string{"SWARMDEV_PROJECT=" + filepath.Dir(log), "SWARMDEV_EVENTS_LOG=" + log}
	code, out, errs := runMain(t, env, "", stackedParentsEntry, "child", "left")
	if code != 0 || out != "q\n" || errs != "" {
		t.Errorf("main() %s child left: exit %d, printed %q, said %q; want 0, %q and nothing", stackedParentsEntry, code, out, errs, "q\n")
	}
}
