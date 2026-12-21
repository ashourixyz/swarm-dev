package reviewagent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// failLinesPR is the PR the FAIL-line tests read.
const failLinesPR = "https://github.com/o/r/pull/7"

// failLinesDiff adds one Go test, TestFoo.
const failLinesDiff = "diff --git a/foo_test.go b/foo_test.go\n--- a/foo_test.go\n+++ b/foo_test.go\n" +
	"@@ -1,1 +1,3 @@\n package foo\n+func TestFoo(t *testing.T) {\n+}\n"

// failLinesLine is Unchecked's line for TestFoo on failLinesPR.
const failLinesLine = "  rules-unchecked: TestFoo has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked " + failLinesPR + " …)"

// failLinesHost answers gh by its first words: each key is the args joined with spaces, cut to the
// key's length; a missing answer is gh failing with exit 1.
type failLinesHost map[string]iface.GhResult

func (h failLinesHost) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	for k, r := range h {
		if strings.HasPrefix(call, k) {
			return r
		}
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")}
}

// failLinesBody is the PR's view as gh gives it for body.
func failLinesBody(t *testing.T, body string) iface.GhResult {
	t.Helper()
	b, err := json.Marshal(map[string]string{"body": body})
	if err != nil {
		t.Fatal(err)
	}
	return iface.GhResult{Stdout: b}
}

func TestFailLines(t *testing.T) {
	view, diff := "pr view "+failLinesPR, "pr diff "+failLinesPR
	tests := []struct {
		name string
		host failLinesHost
		want string
	}{
		{"a new test with no FAIL line is listed under the head",
			failLinesHost{view: failLinesBody(t, "no proof"), diff: {Stdout: []byte(failLinesDiff)}},
			failLinesHead + "\n" + failLinesLine + "\n"},
		{"a new test whose FAIL line the body has gives nothing",
			failLinesHost{view: failLinesBody(t, "--- FAIL: TestFoo (0.00s)"), diff: {Stdout: []byte(failLinesDiff)}}, ""},
		{"a PR that adds no test gives nothing",
			failLinesHost{view: failLinesBody(t, ""), diff: {Stdout: []byte("diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n@@ -1 +1 @@\n-a\n+b\n")}}, ""},
		{"a diff read that fails says the check could not run",
			failLinesHost{view: failLinesBody(t, "")},
			failLinesNoRun + "gh pr diff failed (exit 1: gh: Not Found (HTTP 404))" + failLinesNoRunEnd + "\n"},
		{"a body read that fails says the check could not run",
			failLinesHost{diff: {Stdout: []byte(failLinesDiff)}},
			failLinesNoRun + "gh pr view failed (exit 1: gh: Not Found (HTTP 404))" + failLinesNoRunEnd + "\n"},
		{"a body that is no JSON says the check could not run",
			failLinesHost{view: {Stdout: []byte("abc\n")}, diff: {Stdout: []byte(failLinesDiff)}},
			failLinesNoRun + "gh pr view gave no JSON body" + failLinesNoRunEnd + "\n"},
		{"a cut read says so",
			failLinesHost{view: {CutShort: true, Exit: -1}},
			failLinesNoRun + "gh pr view ran past 1m0s" + failLinesNoRunEnd + "\n"},
		{"a gh that does not start says so",
			failLinesHost{view: {NoStart: errors.New("no gh"), Exit: -1}},
			failLinesNoRun + "gh pr view did not start (no gh)" + failLinesNoRunEnd + "\n"},
		{"a stacked parent that cannot be read is named, and its tests count as this PR's",
			failLinesHost{view: failLinesBody(t, "Merge after https://github.com/o/r/pull/6"), diff: {Stdout: []byte(failLinesDiff)}},
			failLinesHead + "\n  FAIL lines: stacked parent https://github.com/o/r/pull/6 not read (gh pr view failed), so its new tests count as this PR's\n" +
				failLinesLine + "\n"},
		{"a test a stacked parent adds is the parent's",
			failLinesHost{view: failLinesBody(t, "Merge after https://github.com/o/r/pull/6"), diff: {Stdout: []byte(failLinesDiff)},
				"pr view https://github.com/o/r/pull/6":                                  {Stdout: []byte(`{"baseRefName":"main","headRefOid":"p6"}`)},
				"api --jq .merge_base_commit.sha repos/o/r/compare/p6...h1":              {Stdout: []byte("mb\n")},
				"api -H Accept: application/vnd.github.diff repos/o/r/compare/main...mb": {Stdout: []byte(failLinesDiff)}},
			""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FailLines(tc.host, failLinesPR, "h1"); got != tc.want {
				t.Errorf("FailLines:\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestFailLinesInto(t *testing.T) {
	brief := "HEAD\n\n" + failLinesGreen + " Run it.\n"
	for _, tc := range []struct{ name, brief, para, want string }{
		{"no paragraph leaves the brief as it is", brief, "", brief},
		{"the paragraph goes before the green step", brief, "PARA\n", "HEAD\n\nPARA\n\n" + failLinesGreen + " Run it.\n"},
		{"a brief with no green step gets it at its end", "NO STEP\n", "PARA\n", "NO STEP\n\nPARA\n"},
	} {
		if got := FailLinesInto(tc.brief, tc.para); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// TestFailLinesGreenStep holds failLinesGreen to the green step's first words, so the paragraph keeps
// its place before the step and never falls to the brief's end.
func TestFailLinesGreenStep(t *testing.T) {
	green := brief.ReviewGreen(brief.ReviewGreenInput{Project: "/p", Slug: "s1", PR: failLinesPR, Findings: "/p/.swarm/reviews/s1.md", Head: "h1"}, "", "")
	if !strings.HasPrefix(green, failLinesGreen) {
		t.Errorf("the green step starts %q, not %q", green[:min(len(green), 80)], failLinesGreen)
	}
}
