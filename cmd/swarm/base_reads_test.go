package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// baseReadsEvents is an events.tsv with one line for each entry: s's base merge of aaa from bbb, its
// base-accepted ccc from ddd, and base_union's base-resolved eee, each with a tail.
const baseReadsEvents = "2026-12-01T00:00:00Z\tmerge\ts\tw:me\tbase-merged aaa from bbb ~~ version=0.48.1\n" +
	"2026-12-01T00:01:00Z\tbase-accepted\ts\tw:me\tccc from ddd ~~ version=0.48.1\n" +
	"2026-12-01T00:02:00Z\tmerge\ts\tw:me\tbase-resolved eee ~~ version=0.48.1\n"

// baseReadsRun runs entry run with args over events (no file when it is ""), and gives its exit code,
// stdout and stderr.
func baseReadsRun(t *testing.T, run func(*call) int, events string, args ...string) (int, string, string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "events.tsv")
	if events != "" {
		if err := os.WriteFile(log, []byte(events), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{eventsLog: log}}
	return run(c), out.String(), errs.String()
}

// Each entry reads the frame's events.tsv: a from-reader prints the head on its own line, or nothing,
// and exits 0; _base-resolved prints nothing and exits 0 or 1. With no events.tsv the from-readers
// print nothing and exit 0, and _base-resolved exits 2, as bash's awk did, with nothing on stderr.
func TestBaseReadsEntries(t *testing.T) {
	for _, tc := range []struct {
		name, events string
		run          func(*call) int
		args         []string
		code         int
		out          string
	}{
		{"merged from", baseReadsEvents, baseReadsMergedFrom, []string{"s", "aaa"}, 0, "bbb\n"},
		{"merged from, another sha", baseReadsEvents, baseReadsMergedFrom, []string{"s", "ccc"}, 0, ""},
		{"merged from, no events.tsv", "", baseReadsMergedFrom, []string{"s", "aaa"}, 0, ""},
		{"accepted from", baseReadsEvents, baseReadsAcceptedFrom, []string{"s", "ccc"}, 0, "ddd\n"},
		{"accepted from, another slug", baseReadsEvents, baseReadsAcceptedFrom, []string{"t", "ccc"}, 0, ""},
		{"accepted from, no events.tsv", "", baseReadsAcceptedFrom, []string{"s", "ccc"}, 0, ""},
		{"resolved", baseReadsEvents, baseReadsResolved, []string{"eee"}, 0, ""},
		{"resolved, a base merge", baseReadsEvents, baseReadsResolved, []string{"aaa"}, 1, ""},
		{"resolved, no events.tsv", "", baseReadsResolved, []string{"eee"}, 2, ""},
	} {
		code, out, errs := baseReadsRun(t, tc.run, tc.events, tc.args...)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// With a wrong number of arguments each entry stops in one line with exitUsage and prints nothing.
func TestBaseReadsArgumentCount(t *testing.T) {
	for _, tc := range []struct {
		name, usage string
		run         func(*call) int
		args        []string
	}{
		{"_base-merged-from", "<slug> <sha>", baseReadsMergedFrom, []string{"s"}},
		{"_base-accepted-from", "<slug> <sha>", baseReadsAcceptedFrom, []string{"s", "aaa", "x"}},
		{"_base-resolved", "<sha>", baseReadsResolved, nil},
	} {
		code, out, errs := baseReadsRun(t, tc.run, baseReadsEvents, tc.args...)
		// Written out here, not taken from base_reads.go, so a change there goes red.
		want := "swarm: " + tc.name + " takes " + tc.usage + ", and was given " + strconv.Itoa(len(tc.args)) + " argument(s)\n"
		if code != exitUsage || out != "" || errs != want {
			t.Errorf("%s %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, tc.args, code, out, errs, exitUsage, want)
		}
	}
}
