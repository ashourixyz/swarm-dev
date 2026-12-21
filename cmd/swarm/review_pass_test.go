package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The heads the entry cases read: the PR's head, the one a base merge made it from, and another.
const (
	reviewPassTestSha   = "1111111111111111111111111111111111111111"
	reviewPassTestFrom  = "2222222222222222222222222222222222222222"
	reviewPassTestOther = "3333333333333333333333333333333333333333"
)

// reviewPassTestRun runs entry run with args in a project whose files are the map's (each path under
// the project, with its text), and gives its exit code, stdout and stderr.
func reviewPassTestRun(t *testing.T, run func(*call) int, files map[string]string, args ...string) (int, string, string) {
	t.Helper()
	p := t.TempDir()
	for name, text := range files {
		f := filepath.Join(p, name)
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i, a := range args {
		args[i] = strings.ReplaceAll(a, "<p>", p)
	}
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: p, eventsLog: filepath.Join(p, ".swarm/events.tsv")}}
	return run(c), out.String(), errs.String()
}

// reviewPassTestPass is a findings file that passes head.
func reviewPassTestPass(head string) string { return "head: " + head + "\n\n## Findings\n\nnone\n" }

// Each entry reads the frame's project: the story's findings file (or _review-pass's file argument),
// and events.tsv for a head made by merging the base in. It prints nothing and exits 0 for a review,
// 1 for none, as bash's review_pass and review_on_head answered over the same files.
func TestReviewPassEntries(t *testing.T) {
	findings := ".swarm/reviews/s.md"
	merged := map[string]string{
		findings:            reviewPassTestPass(reviewPassTestFrom),
		".swarm/events.tsv": "2026-12-01T00:00:00Z\tmerge\ts\tw:me\tbase-merged " + reviewPassTestSha + " from " + reviewPassTestFrom + " ~~ version=0.48.1\n",
	}
	accepted := map[string]string{
		findings:            reviewPassTestPass(reviewPassTestFrom),
		".swarm/events.tsv": "2026-12-01T00:00:00Z\tbase-accepted\ts\tw:me\t" + reviewPassTestSha + " from " + reviewPassTestFrom + "\n",
	}
	round := map[string]string{".swarm/reviews/s.round.md": reviewPassTestPass(reviewPassTestSha)}
	for _, tc := range []struct {
		name  string
		run   func(*call) int
		files map[string]string
		args  []string
		code  int
	}{
		{"_review-pass, a pass", reviewPassCmd, map[string]string{findings: reviewPassTestPass(reviewPassTestSha)}, []string{"s", reviewPassTestSha}, 0},
		{"_review-pass, no findings file", reviewPassCmd, nil, []string{"s", reviewPassTestSha}, 1},
		{"_review-pass, another story's pass", reviewPassCmd, map[string]string{".swarm/reviews/t.md": reviewPassTestPass(reviewPassTestSha)}, []string{"s", reviewPassTestSha}, 1},
		{"_review-pass, a base-merged head", reviewPassCmd, merged, []string{"s", reviewPassTestSha}, 0},
		{"_review-pass, a base-merged head, another story", reviewPassCmd, merged, []string{"t", reviewPassTestSha}, 1},
		{"_review-pass, a base-accepted head", reviewPassCmd, accepted, []string{"s", reviewPassTestSha}, 0},
		{"_review-pass, no events.tsv", reviewPassCmd, map[string]string{findings: reviewPassTestPass(reviewPassTestFrom)}, []string{"s", reviewPassTestSha}, 1},
		{"_review-pass, the round file", reviewPassCmd, round, []string{"s", reviewPassTestSha, "<p>/.swarm/reviews/s.round.md"}, 0},
		{"_review-pass, an empty file argument reads the findings file", reviewPassCmd, round, []string{"s", reviewPassTestSha, ""}, 1},
		{"_review-on-head, a pass", reviewPassOnHeadCmd, map[string]string{findings: reviewPassTestPass(reviewPassTestSha)}, []string{"s", reviewPassTestSha}, 0},
		{"_review-on-head, a base-merged head", reviewPassOnHeadCmd, merged, []string{"s", reviewPassTestSha}, 0},
		{"_review-on-head, a base-accepted head", reviewPassOnHeadCmd, accepted, []string{"s", reviewPassTestSha}, 0},
		{"_review-on-head, a file naming the head that is no pass", reviewPassOnHeadCmd,
			map[string]string{findings: "head: " + reviewPassTestSha + "\n\nstopped: x\n", ".swarm/reviews/s.head": reviewPassTestSha + "\n"}, []string{"s", reviewPassTestSha}, 1},
		{"_review-on-head, a review started on another head", reviewPassOnHeadCmd,
			map[string]string{".swarm/reviews/s.head": reviewPassTestOther + "\n"}, []string{"s", reviewPassTestSha}, 1},
	} {
		code, out, errs := reviewPassTestRun(t, tc.run, tc.files, tc.args...)
		if code != tc.code || out != "" || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, nothing", tc.name, code, out, errs, tc.code)
		}
	}
}

// With a wrong number of arguments each entry stops in one line with exitUsage and prints nothing.
func TestReviewPassArgumentCount(t *testing.T) {
	for _, tc := range []struct {
		name, usage string
		run         func(*call) int
		args        []string
	}{
		{"_review-pass", "<slug> <sha> [file]", reviewPassCmd, []string{"s"}},
		{"_review-pass", "<slug> <sha> [file]", reviewPassCmd, []string{"s", "a", "f", "x"}},
		{"_review-on-head", "<slug> <sha>", reviewPassOnHeadCmd, []string{"s"}},
		{"_review-on-head", "<slug> <sha>", reviewPassOnHeadCmd, []string{"s", "a", "f"}},
	} {
		code, out, errs := reviewPassTestRun(t, tc.run, nil, tc.args...)
		// Written out here, not taken from review_pass.go, so a change there goes red.
		want := "swarm: " + tc.name + " takes " + tc.usage + ", and was given " + strconv.Itoa(len(tc.args)) + " argument(s)\n"
		if code != exitUsage || out != "" || errs != want {
			t.Errorf("%s %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, tc.args, code, out, errs, exitUsage, want)
		}
	}
}
