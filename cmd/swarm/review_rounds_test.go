package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// reviewRoundsEvents is s's build start, review start and one findings tell: round 2, started on 1.
const reviewRoundsEvents = "2026-12-01T09:00:00Z\tstory\ts\tw:1\tok\n" +
	"2026-12-01T09:01:00Z\treview-agent\ts\tw:1\tok ~~ round=1\n" +
	"2026-12-01T09:02:00Z\ttell:findings\ts\tw:1\tok\n"

// reviewRoundsRun runs entry run with args over a project whose events.tsv is reviewRoundsEvents and
// whose s.head holds head (a folder in its place when head is "/"), and gives its exit code, stdout and
// stderr.
func reviewRoundsRun(t *testing.T, run func(*call) int, head string, args ...string) (int, string, string) {
	t.Helper()
	p := t.TempDir()
	reviews := filepath.Join(p, ".swarm", "reviews")
	if err := os.MkdirAll(reviews, 0o700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(p, ".swarm", "events.tsv")
	if err := os.WriteFile(log, []byte(reviewRoundsEvents), 0o600); err != nil {
		t.Fatal(err)
	}
	headFile := filepath.Join(reviews, "s.head")
	write := func() error { return os.WriteFile(headFile, []byte(head+"\n"), 0o600) }
	if head == "/" {
		write = func() error { return os.Mkdir(headFile, 0o700) }
	}
	if err := write(); err != nil {
		t.Fatal(err)
	}
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: p, eventsLog: log}}
	return run(c), out.String(), errs.String()
}

// Each entry prints its read on its own line and exits 0; _decline-only-round prints nothing for a moved
// head and exits reviewRoundsUnread, printing nothing, for a .head it cannot read (a folder). A wrong
// number of arguments stops each in one line with exitUsage.
func TestReviewRoundsEntries(t *testing.T) {
	for _, tc := range []struct {
		name, head  string
		run         func(*call) int
		args        []string
		code        int
		out, stderr string
	}{
		{"_review-round", "aaa", reviewRoundsRound, []string{"s"}, 0, "2\n", ""},
		{"_review-round, another slug", "aaa", reviewRoundsRound, []string{"t"}, 0, "1\n", ""},
		{"_review-rounds", "aaa", reviewRoundsBoth, []string{"s"}, 0, "2 1\n", ""},
		{"_decline-only-round", "aaa", reviewRoundsDeclineOnly, []string{"s", "aaa"}, 0, "1\n", ""},
		{"_decline-only-round, a moved head", "bbb", reviewRoundsDeclineOnly, []string{"s", "aaa"}, 0, "", ""},
		{"_decline-only-round, an unreadable head", "/", reviewRoundsDeclineOnly, []string{"s", "aaa"}, reviewRoundsUnread, "", ""},
		// Written out here, not taken from review_rounds.go, so a change there goes red.
		{"_review-round usage", "aaa", reviewRoundsRound, nil, exitUsage, "",
			"swarm: _review-round takes <slug>, and was given 0 argument(s)\n"},
		{"_review-rounds usage", "aaa", reviewRoundsBoth, []string{"s", "t"}, exitUsage, "",
			"swarm: _review-rounds takes <slug>, and was given 2 argument(s)\n"},
		{"_decline-only-round usage", "aaa", reviewRoundsDeclineOnly, []string{"s"}, exitUsage, "",
			"swarm: _decline-only-round takes <slug> <sha>, and was given 1 argument(s)\n"},
	} {
		code, out, errs := reviewRoundsRun(t, tc.run, tc.head, tc.args...)
		if code != tc.code || out != tc.out || errs != tc.stderr {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, code, out, errs, tc.code, tc.out, tc.stderr)
		}
	}
}
