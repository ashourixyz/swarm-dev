package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The _base-update entry in-process. internal/merge's baseupdate_test.go and basecheck_test.go hold the
// rules; these hold what the entry reads, prints, logs and exits: GitHub's merge taken, a refusal, a
// conflict merge resolves with its own merge (over base_union_test.go's origin and clone), and one it
// does not.

// baseUpdateTestOld is PR 7's head in the cases GitHub merges, and baseUpdateTestNew GitHub's merge of
// main's head baseUpdateTestTip into it.
const (
	baseUpdateTestOld = "1111111111111111111111111111111111111111"
	baseUpdateTestNew = "3333333333333333333333333333333333333333"
	baseUpdateTestTip = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// baseUpdateTestURL is PR 7's URL, as the entry's lines name it.
const baseUpdateTestURL = "https://github.com/o/r/pull/7"

// baseUpdateTestHost is a gh double that answers each call by its arguments, joined by spaces, and
// logs it; a call it has no answer for fails.
type baseUpdateTestHost struct {
	answers map[string]iface.GhResult
	calls   *[]string
}

func (h baseUpdateTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	k := strings.Join(args, " ")
	*h.calls = append(*h.calls, k)
	if r, ok := h.answers[k]; ok {
		return r
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("gh: no answer for " + k + "\n")}
}

// baseUpdateTestOK is a gh answer of out, exit 0.
func baseUpdateTestOK(out string) iface.GhResult { return iface.GhResult{Stdout: []byte(out)} }

// baseUpdateTestPut is the request to merge main into head.
func baseUpdateTestPut(head string) string {
	return "api -X PUT -f expected_head_sha=" + head + " repos/o/r/pulls/7/update-branch"
}

// baseUpdateTestView is the read of PR 7's head.
const baseUpdateTestView = "pr view 7 --repo o/r --json headRefOid"

// baseUpdateTestGitHub is GitHub taking the request, its merge baseUpdateTestNew of the old head and
// main's head, web-flow's and verified, and compares that list no file, so the new head passes.
func baseUpdateTestGitHub() map[string]iface.GhResult {
	return map[string]iface.GhResult{
		baseUpdateTestPut(baseUpdateTestOld): baseUpdateTestOK(`{"message":"Updating pull request branch."}`),
		baseUpdateTestView:                   baseUpdateTestOK(`{"headRefOid":"` + baseUpdateTestNew + `"}`),
		"api repos/o/r/commits/" + baseUpdateTestNew: baseUpdateTestOK(`{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},` +
			`"parents":[{"sha":"` + baseUpdateTestOld + `"},{"sha":"` + baseUpdateTestTip + `"}]}`),
		"api repos/o/r/branches/main":                                            baseUpdateTestOK(`{"commit":{"sha":"` + baseUpdateTestTip + `"}}`),
		"api repos/o/r/compare/" + baseUpdateTestOld + "..." + baseUpdateTestNew: baseUpdateTestOK(`{"files":[]}`),
		"api repos/o/r/compare/" + baseUpdateTestOld + "..." + baseUpdateTestTip: baseUpdateTestOK(`{"files":[]}`),
		"api repos/o/r/compare/" + baseUpdateTestTip + "..." + baseUpdateTestOld: baseUpdateTestOK(`{"files":[]}`),
	}
}

// baseUpdateTestArgs is the entry's arguments for PR 7 at head on branch, waits of 60 s, reads 0 s apart.
func baseUpdateTestArgs(head, branch string) []string {
	return []string{"o/r", "7", head, "main", "2", "s", branch, "90", "60", "0", "60"}
}

// baseUpdateTestEvents is each line of proj's events.tsv as `<command> <target> <outcome>`.
func baseUpdateTestEvents(t *testing.T, proj string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(proj, ".swarm", "events.tsv"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 5 {
			t.Fatalf("events.tsv line %q has %d columns, want 5", l, len(f))
		}
		got = append(got, f[1]+" "+f[2]+" "+f[4]) // outcome-scan: ok no tail is written here, and the test reads it whole
	}
	return got
}
