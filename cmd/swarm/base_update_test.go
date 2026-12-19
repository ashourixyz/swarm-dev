package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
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

// baseUpdateTestRun runs the entry in-process over proj, repos_dir root, with stdin and gh answering
// answers, and gives its exit, stdout, stderr and gh's calls.
func baseUpdateTestRun(t *testing.T, root, proj, stdin string, answers map[string]iface.GhResult, args ...string) (int, string, string, []string) {
	t.Helper()
	var out, errs bytes.Buffer
	var calls []string
	c := &call{args: args, stdin: strings.NewReader(stdin), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: proj, settings: []setting{{key: reposDirKey, value: root}}}}
	code := baseUpdateEntry(c, prFetchRepo, baseUpdateTestHost{answers: answers, calls: &calls})
	return code, out.String(), errs.String(), calls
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

// GitHub merges main in: the entry prints the base merged line, then the new head alone on its last
// line, logs base-merged under the slug and exits 0.
func TestBaseUpdateEntryGitHubMerge(t *testing.T) {
	proj := t.TempDir()
	code, out, errs, _ := baseUpdateTestRun(t, proj, proj, "", baseUpdateTestGitHub(), baseUpdateTestArgs(baseUpdateTestOld, "story/s")...)
	want := "base merged: " + baseUpdateTestURL + " is now 3333333 (1111111 with main merged in); waiting up to 90s for its CI\n" + baseUpdateTestNew + "\n"
	if code != 0 || out != want || errs != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 0 and stdout %q", code, out, errs, want)
	}
	if got, want := strings.Join(baseUpdateTestEvents(t, proj), "|"), "merge s base-merged "+baseUpdateTestNew+" from "+baseUpdateTestOld; got != want {
		t.Errorf("events.tsv %q, want %q", got, want)
	}
}

// A request GitHub fails is a refusal: its line alone on stdout, exit 1, nothing logged.
func TestBaseUpdateEntryRefuses(t *testing.T) {
	proj := t.TempDir()
	answers := baseUpdateTestGitHub()
	answers[baseUpdateTestPut(baseUpdateTestOld)] = iface.GhResult{Exit: 1, Stderr: []byte("gh: Bad Gateway (HTTP 502)\n")}
	code, out, errs, calls := baseUpdateTestRun(t, proj, proj, "", answers, baseUpdateTestArgs(baseUpdateTestOld, "story/s")...)
	want := "the base main moved past 1111111's CI (2 commits it lacks), and asking GitHub to merge it in failed (Bad Gateway (HTTP 502)): " +
		"merge brings main in itself, with no merge-in from the builder: run merge --head " + baseUpdateTestOld + " " + baseUpdateTestURL + " again\n"
	if code != 1 || out != want || errs != "" || len(calls) != 1 {
		t.Errorf("exit %d, stdout %q, stderr %q, calls %q; want exit 1, stdout %q and one gh call", code, out, errs, calls, want)
	}
	if got := baseUpdateTestEvents(t, proj); got != nil {
		t.Errorf("events.tsv %q, want none", got)
	}
}

// A 422 at the old head is a conflict. Only docs/port/x.tsv conflicts, both sides adding a row, so merge
// pushes its own signed merge, the brief's trailers from stdin at its message's end: the resolved and
// base merged lines, then `<new> resolved`, base-resolved logged before base-merged. A fork's PR it does
// not resolve: the not resolved line, then the conflict's refusal with <merged>'s pull-first wording.
func TestBaseUpdateEntryConflict(t *testing.T) {
	w := baseUnionTestSetup(t)
	trailer := "Co-Authored-By: Test Bot <bot@example.com>"
	answers := func(cross string) map[string]iface.GhResult {
		return map[string]iface.GhResult{
			baseUpdateTestPut(w.head):                       {Exit: 1, Stderr: []byte("gh: Merge conflict between base and head (HTTP 422)\n")},
			baseUpdateTestView:                              baseUpdateTestOK(`{"headRefOid":"` + w.head + `"}`),
			"pr view 7 --repo o/r --json isCrossRepository": baseUpdateTestOK(`{"isCrossRepository": ` + cross + `}`),
		}
	}
	h7 := w.head[:7]

	code, out, errs, _ := baseUpdateTestRun(t, w.root, w.proj, trailer+"\n", answers("true"), append(baseUpdateTestArgs(w.head, "story/s"), "1")...)
	want := "not resolved: " + baseUpdateTestURL + "'s conflict with main: the PR's branch is in a fork, not o/r, so merge does not push to it\n" +
		"the base main moved past " + h7 + "'s CI (2 commits it lacks), and GitHub cannot merge it in, a conflict (HTTP 422: Merge conflict between base and head), " +
		"which only the builder can resolve: pull the branch first (it holds GitHub's merge " + h7 + "), then merge origin/main in, push, and merge the new head\n"
	if code != 1 || out != want || errs != "" {
		t.Errorf("a fork's PR: exit %d, stdout %q, stderr %q; want exit 1 and stdout %q", code, out, errs, want)
	}
	if got := baseUpdateTestEvents(t, w.proj); got != nil {
		t.Errorf("a fork's PR: events.tsv %q, want none", got)
	}

	code, out, errs, _ = baseUpdateTestRun(t, w.root, w.proj, trailer+"\n", answers("false"), baseUpdateTestArgs(w.head, "story/s")...)
	at := refsGit(t, w.origin, "rev-parse", "story/s")
	want = "resolved: " + baseUpdateTestURL + "'s conflict with main was only in docs/port/x.tsv, where both sides only added lines: " +
		"merge kept both sides (ours, then theirs) in " + at[:7] + ", a signed commit it pushed to story/s\n" +
		"base merged: " + baseUpdateTestURL + " is now " + at[:7] + " (" + h7 + " with main merged in); waiting up to 90s for its CI\n" +
		at + " resolved\n"
	if code != 0 || out != want || errs != "" || at == w.head {
		t.Errorf("a list-file conflict: exit %d, stdout %q, stderr %q; want exit 0, stdout %q and a new head", code, out, errs, want)
	}
	if got, want := strings.Join(baseUpdateTestEvents(t, w.proj), "|"), "merge s base-resolved "+at+"|merge s base-merged "+at+" from "+w.head; got != want {
		t.Errorf("a list-file conflict: events.tsv %q, want %q", got, want)
	}
	if msg := refsGit(t, w.origin, "log", "-1", "--format=%B", at); !strings.HasSuffix(msg, "\n\n"+trailer) {
		t.Errorf("a list-file conflict: message %q does not end with the trailer from stdin", msg)
	}
}

// Arguments the entry cannot read exit 1 with one line on stderr, nothing on stdout and no gh call.
func TestBaseUpdateEntryUsage(t *testing.T) {
	proj := t.TempDir()
	args := func(i int, v string) []string {
		a := baseUpdateTestArgs(baseUpdateTestOld, "story/s")
		a[i] = v
		return a
	}
	for name, a := range map[string][]string{
		"ten arguments":           baseUpdateTestArgs(baseUpdateTestOld, "story/s")[:10],
		"thirteen arguments":      append(baseUpdateTestArgs(baseUpdateTestOld, "story/s"), "1", "x"),
		"a pr of no digits":       args(1, "7x"),
		"a count of no digits":    args(4, "two"),
		"a compare wait 1.5":      args(8, "1.5"),
		"a read wait of no digit": args(9, "soon"),
		"a negative read wait":    args(9, "-1"),
		"a fetch deadline":        args(10, "@9999999999"),
	} {
		code, out, errs, calls := baseUpdateTestRun(t, proj, proj, "", baseUpdateTestGitHub(), a...)
		if code != 1 || out != "" || !strings.HasPrefix(errs, "swarm: _base-update") || strings.Count(errs, "\n") != 1 || len(calls) != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q; want exit 1 and one line on stderr", name, code, out, errs, calls)
		}
	}
}
