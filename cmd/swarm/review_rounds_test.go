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

// reviewRoundsRun runs _review-round with args over a project whose events.tsv is reviewRoundsEvents and
// whose s.head holds aaa, and gives its exit code, stdout and stderr.
func reviewRoundsRun(t *testing.T, args ...string) (int, string, string) {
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
	if err := os.WriteFile(filepath.Join(reviews, "s.head"), []byte("aaa\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: p, eventsLog: log}}
	return reviewRoundsRound(c), out.String(), errs.String()
}

// _review-round prints its read on its own line and exits 0. A wrong number of arguments stops it in one
// line with exitUsage.
func TestReviewRoundsRound(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		code        int
		out, stderr string
	}{
		{"_review-round", []string{"s"}, 0, "2\n", ""},
		{"_review-round, another slug", []string{"t"}, 0, "1\n", ""},
		// Written out here, not taken from review_rounds.go, so a change there goes red.
		{"_review-round usage", nil, exitUsage, "",
			"swarm: _review-round takes <slug>, and was given 0 argument(s)\n"},
	} {
		code, out, errs := reviewRoundsRun(t, tc.args...)
		if code != tc.code || out != tc.out || errs != tc.stderr {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, code, out, errs, tc.code, tc.out, tc.stderr)
		}
	}
}
