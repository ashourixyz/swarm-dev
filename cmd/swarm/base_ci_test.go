package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The heads every case names: the PR's head before GitHub merged main in, and the head that merge made,
// which the stub gh serves as the PR's.
const (
	baseCITestOld = "1111111111111111111111111111111111111111"
	baseCITestNew = "3333333333333333333333333333333333333333"
	baseCITestWho = "https://github.com/o/r/pull/7's head 3333333 (1111111 with main merged in)"
)

// baseCITestChecksEnv says what the stub gh's check-runs read answers: green, pending or none.
const baseCITestChecksEnv = "BASE_CI_TEST_CHECKS"

// baseCITestPREnv holds the answer the stub gh gives _base-pr-now's read; fail fails it.
const baseCITestPREnv = "BASE_CI_TEST_PR"

// baseCITestGh is the stub gh: it logs each call to gh.log beside it; GraphQL fails, so the wait reads
// by REST; pr view's head read answers the new head, mergeable, with no changed file count, and its
// state read the answer in baseCITestPREnv; a check-runs read answers as baseCITestChecksEnv says; no
// status.
const baseCITestGh = `#!/bin/sh
echo "$*" >> "${0%/*}/gh.log"
case "$*" in
  "api graphql"*) echo "stub gh: GraphQL is off" >&2; exit 1 ;;
  *"--json state,headRefOid") [ "$` + baseCITestPREnv + `" != fail ] || exit 1; echo "$` + baseCITestPREnv + `" ;;
  "pr view"*) echo "` + baseCITestNew + ` MERGEABLE main OPEN - feature" ;;
  *check-runs*)
    case "$` + baseCITestChecksEnv + `" in
      green) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success"}]}' ;;
      none) echo '{"total_count":0,"check_runs":[]}' ;;
      *) echo '{"total_count":1,"check_runs":[{"name":"test","status":"in_progress","conclusion":null}]}' ;;
    esac ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`

// baseCITestWorld is a project at <root>/proj with a .swarm, the stub gh first on PATH, TMPDIR at
// <root>/tmp and polls a second apart.
type baseCITestWorld struct{ root, proj string }

func baseCITestSetup(t *testing.T) baseCITestWorld {
	t.Helper()
	root := t.TempDir()
	w := baseCITestWorld{root: root, proj: filepath.Join(root, "proj")}
	for _, d := range []string{filepath.Join(w.proj, ".swarm"), filepath.Join(root, "stub"), filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(root, "stub", "gh"), baseCITestGh)
	t.Setenv("PATH", filepath.Join(root, "stub")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMPDIR", filepath.Join(root, "tmp"))
	t.Setenv("SWARM_MERGE_POLL", "1")
	t.Setenv("SWARM_WAIT_PR_RETRY", "1")
	return w
}

// baseCITestRun runs _base-ci in-process over w's project with getenv, the check reads answering checks,
// MERGE_CI_GRACE grace and MERGE_LEFT left, its refusal to <root>/why. It gives the exit, stdout, stderr
// and the refusal file's text, "" when there is none.
func baseCITestRun(t *testing.T, w baseCITestWorld, getenv func(string) string, checks, grace, left string) (int, string, string, string) {
	t.Helper()
	t.Setenv(baseCITestChecksEnv, checks)
	why := filepath.Join(w.root, "why")
	var out, errs bytes.Buffer
	c := &call{args: []string{"o/r", "7", baseCITestOld, baseCITestNew, "main", grace, left, why},
		stdout: &out, stderr: &errs, frame: frame{project: w.proj}, store: store.Files{}}
	code := baseCIEntry(c, getenv, signalsReportCatch, func(code int) { t.Errorf("the catch exited %d", code) })
	data, err := os.ReadFile(why)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return code, out.String(), errs.String(), string(data)
}

// TestBaseCIEntryWaitsOnTheNewHead pins the entry's three exits and what bash reads from each: green
// exits 0 with wait-pr's lines on stdout and no refusal; a wait that never goes green, cut at MERGE_LEFT,
// exits 1 with wait-pr's own line on stdout too (its stderr, as base_ci's 2>&1 had it) and the timed-out
// refusal in the file; and no check runs past merge's grace, not wait-pr's 5 minutes, exits 1 naming
// that grace. Merge's wait keeps nothing in the poll cache, though polls 3 s apart would turn it on.
func TestBaseCIEntryWaitsOnTheNewHead(t *testing.T) {
	w := baseCITestSetup(t)
	t.Setenv("SWARM_MERGE_POLL", "3")
	t.Setenv("SWARM_WAIT_PR_RETRY", "3")
	code, out, errs, why := baseCITestRun(t, w, os.Getenv, "green", "60", "-")
	if code != 0 || !strings.Contains(out, "green:") || why != "" || errs != "" {
		t.Errorf("green: exit %d, stdout %q, stderr %q, refusal %q; want exit 0, a green: line, nothing else", code, out, errs, why)
	}
	if _, err := os.Stat(filepath.Join(w.proj, ".swarm", "poll-cache")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("merge's wait made the poll cache (%v); want none, as WAIT_PR_FRESH keeps it off", err)
	}

	w = baseCITestSetup(t)
	code, out, _, why = baseCITestRun(t, w, os.Getenv, "pending", "60", "1")
	if code != 1 || !strings.Contains(out, "swarm: wait-pr: timed out after 1s") ||
		!strings.HasPrefix(why, "base merged, timed out: "+baseCITestWho+": timed out after 1s") || !strings.HasSuffix(why, merge.PullFirst+"\n") {
		t.Errorf("pending past MERGE_LEFT: exit %d, stdout %q, refusal %q; want exit 1, wait-pr's timed-out line, the timed-out refusal", code, out, why)
	}

	w = baseCITestSetup(t)
	// MERGE_LEFT cuts the wait at 5 s, so a grace left at wait-pr's 5 minutes fails here as timed out.
	code, _, _, why = baseCITestRun(t, w, os.Getenv, "none", "1", "5")
	if code != 1 || !strings.HasPrefix(why, "base merged, no check runs: "+baseCITestWho+": no check runs on 3333333 after 1s") {
		t.Errorf("no check runs: exit %d, refusal %q; want exit 1, the no-check-runs refusal after merge's grace of 1s", code, why)
	}
}

// TestBaseCIEntryTakesItsArguments pins the usage failure (exit 1, its line on stderr, no gh run) and
// an empty <why-file>, bash's mktemp failing: no wait, and the unread refusal on stdout, exit 1.
func TestBaseCIEntryTakesItsArguments(t *testing.T) {
	w := baseCITestSetup(t)
	var out, errs bytes.Buffer
	c := &call{args: []string{"o/r"}, stdout: &out, stderr: &errs, frame: frame{project: w.proj}, store: store.Files{}}
	if code := baseCIEntry(c, os.Getenv, signalsReportCatch, func(int) {}); code != 1 || out.Len() != 0 ||
		!strings.Contains(errs.String(), "and was given 1 argument(s)") {
		t.Errorf("one argument: exit %d, stdout %q, stderr %q; want exit 1, the usage line on stderr alone", code, out.String(), errs.String())
	}
	out.Reset()
	c.args = []string{"o/r", "7", baseCITestOld, baseCITestNew, "main", "-", "-", ""}
	want := "base merged, unread: mktemp failed, so CI on " + baseCITestWho + " was not read: wait-pr --head " + baseCITestNew
	if code := baseCIEntry(c, os.Getenv, signalsReportCatch, func(int) {}); code != 1 || !strings.HasPrefix(out.String(), want) {
		t.Errorf("no why-file: exit %d, stdout %q; want exit 1, stdout from %q", code, out.String(), want)
	}
	if data, _ := os.ReadFile(filepath.Join(w.root, "stub", "gh.log")); len(data) != 0 {
		t.Errorf("gh ran %q; want no gh run", data)
	}
}

// TestBaseCIWaitArgsCutsAtTheWaitLeft pins base_ci's ci_cut: --timeout <left> only when <left> is whole
// seconds under wait-pr's limit (SWARM_MERGE_CI_SECONDS, else its default), never for -, a limit wait-pr
// refuses or a <left> past it.
func TestBaseCIWaitArgsCutsAtTheWaitLeft(t *testing.T) {
	w := merge.BaseCIWait{Repo: "o/r", N: "7", New: baseCITestNew}
	wait := []string{"--head", baseCITestNew, "https://github.com/o/r/pull/7"}
	env := func(limit string) func(string) string {
		return func(key string) string {
			if key == "SWARM_MERGE_CI_SECONDS" {
				return limit
			}
			return ""
		}
	}
	cases := []struct {
		left, limit string
		cut         bool
	}{
		{left: "-"}, {left: "5", cut: true}, {left: "1799", cut: true}, {left: "1800"}, {left: "99999999999999999999"},
		{left: "5", limit: "10", cut: true}, {left: "10", limit: "10"}, {left: "5", limit: "x"}, {left: "5s"},
	}
	for _, tc := range cases {
		want := wait
		if tc.cut {
			want = append([]string{"--timeout", tc.left}, wait...)
		}
		if got := baseCIWaitArgs(w, tc.left, env(tc.limit)); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("left %q, limit %q: %q; want %q", tc.left, tc.limit, got, want)
		}
	}
}

// TestBaseCIPRNowEntryExits pins _base-pr-now's exits and lines to what bash's base_pr_now reads: 0 at
// the head and on a read that fails, 3 when the PR merged elsewhere, 1 with the refusal on stdout when it
// closed or moved, and the usage failure on stderr.
func TestBaseCIPRNowEntryExits(t *testing.T) {
	baseCITestSetup(t)
	pr := func(state, head string) string { return `{"state":"` + state + `","headRefOid":"` + head + `"}` }
	cases := []struct {
		name, answer string
		args         []string
		wantCode     int
		wantOut      string
	}{
		{name: "open at the head", answer: pr("OPEN", baseCITestNew)},
		{name: "a read that fails", answer: "fail"},
		{name: "merged elsewhere", answer: pr("MERGED", baseCITestNew), wantCode: baseCIPRNowLanded},
		{name: "closed", answer: pr("CLOSED", baseCITestNew), wantCode: 1,
			wantOut: "https://github.com/o/r/pull/7 is CLOSED, not open: it closed while merge waited on 3333333\n"},
		{name: "a push", answer: pr("OPEN", baseCITestOld), wantCode: 1,
			wantOut: "base merged, head moved: https://github.com/o/r/pull/7's head moved from 3333333, GitHub's merge of main, to 1111111 while merge waited on its CI: review the new head as for any new head; " + merge.PullFirst + "\n"},
		{name: "one argument", args: []string{"o/r"}, wantCode: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(baseCITestPREnv, tc.answer)
			args := tc.args
			if args == nil {
				args = []string{"o/r", "7", baseCITestNew, "main", "https://github.com/o/r/pull/7", "60"}
			}
			var out, errs bytes.Buffer
			code := baseCIPRNowEntry(&call{args: args, stdout: &out, stderr: &errs, store: store.Files{}}, baseCIPRNowHost)
			usage := tc.args != nil
			if code != tc.wantCode || out.String() != tc.wantOut || usage != strings.Contains(errs.String(), "and was given 1 argument(s)") {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit %d, stdout %q", code, out.String(), errs.String(), tc.wantCode, tc.wantOut)
			}
		})
	}
}
