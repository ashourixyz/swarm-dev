package merge

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// basemovedTestHead is the head every case compares, basemovedTestFix the merge-in text a refusal on a
// head the builder has ends with, and basemovedTestPullFix the one on GitHub's merge.
const (
	basemovedTestHead    = "1111111111111111111111111111111111111111"
	basemovedTestFix     = "merge cannot go ahead until the head has main in it, and then nothing is left to check: merge origin/main in, push, and merge the new head"
	basemovedTestPullFix = "merge cannot go ahead until the head has main in it, and then nothing is left to check: " +
		"pull the branch first (it holds GitHub's merge 1111111), then merge origin/main in, push, and merge the new head"
	basemovedTestWhy   = "cannot tell whether main moved past 1111111's CI"
	basemovedTestBoard = basemovedTestWhy + ": its 1 commits change only board paths, and"
)

// basemovedTestHost answers the compare with compare and gh repo view with repo, and logs each call's
// first two words. A result whose Exit is -2 blocks until ctx ends and gives the cut, as the gh
// adapter does when the wait passes.
type basemovedTestHost struct {
	compare, repo iface.GhResult
	calls         []string
}

func (h *basemovedTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args[:2], " "))
	run := h.compare
	if args[0] == "repo" {
		run = h.repo
	}
	if run.Exit == -2 {
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return run
}

// basemovedTestOK is gh exiting 0 with stdout.
func basemovedTestOK(stdout string) iface.GhResult { return iface.GhResult{Stdout: []byte(stdout)} }

// basemovedTestHang is gh that never answers.
var basemovedTestHang = iface.GhResult{Exit: -2}

// basemovedTestBoardOnly is a compare whose one commit changes only a board path.
var basemovedTestBoardOnly = basemovedTestOK(`{"ahead_by":1,"files":[{"filename":"docs/stories/t.md","status":"modified"}]}`)

// basemovedTestRun runs BaseMoved on repo's PR over a project whose origin is url ("" for none), gh
// answering as host does, the compare's wait wait. It gives the count, the refusal and the project.
func basemovedTestRun(t *testing.T, repo, url string, merged bool, host *basemovedTestHost, wait time.Duration) (string, string, string) {
	t.Helper()
	dir := originTestRepo(t, url)
	c := BaseMovedCall{Repo: repo, Head: basemovedTestHead, Base: "main", Board: "docs/stories/\ndocs/epics/", Wait: wait,
		Limit: "2", ReadWait: "0", Project: dir, Merged: merged}
	gate := Deps{Host: host, Getenv: func(string) string { return "" }, Sleep: func(time.Duration) {}}
	count, refusal := BaseMoved(c, BaseMovedReads{Gate: gate, Origin: OriginReads{Repo: git.Repo{Group: true}, Host: host}})
	return count, refusal, dir
}

// TestBaseMovedAsBashGaveIt pins BaseMoved to base_moved's answers: nothing to merge in, the count, or
// the refusal merge_fail gave, word for word, the board repo's causes among them.
func TestBaseMovedAsBashGaveIt(t *testing.T) {
	cases := []struct {
		name, repo, url string
		compare, own    iface.GhResult
		merged          bool
		wantCount       string
		wantRefusal     string // a project path in it is written {dir}
		wantCalls       string
	}{
		{name: "up to date", repo: "o/r", compare: basemovedTestOK(`{"ahead_by":0,"files":[]}`), wantCalls: "api repos/o/r/compare/" + basemovedTestHead + "...main"},
		{name: "code gained", repo: "o/r", compare: basemovedTestOK(`{"ahead_by":2,"files":[{"filename":"bin/x.sh","status":"modified"}]}`), wantCount: "2"},
		{name: "a board README is code", repo: "o/r", compare: basemovedTestOK(`{"ahead_by":1,"files":[{"filename":"docs/stories/README.md","status":"modified"}]}`), wantCount: "1"},
		{name: "board only, the board's own repo", repo: "o/r", url: originTestURL, compare: basemovedTestBoardOnly,
			own: basemovedTestOK(`{"nameWithOwner":"o/r"}`), wantCalls: "api repos/o/r/compare/" + basemovedTestHead + "...main,repo view"},
		{name: "board only, the own repo named in upper case by gh", repo: "o/r", url: originTestURL, compare: basemovedTestBoardOnly,
			own: basemovedTestOK(`{"nameWithOwner":"O/R"}`)},
		{name: "board only, the own repo named in upper case by the PR", repo: "O/R", url: originTestURL, compare: basemovedTestBoardOnly,
			own: basemovedTestOK(`{"nameWithOwner":"o/r"}`)},
		{name: "board only, another repo", repo: "o/other", url: originTestURL, compare: basemovedTestBoardOnly,
			own: basemovedTestOK(`{"nameWithOwner":"o/r"}`), wantCount: "1"},
		{name: "board only, gh fails", repo: "o/r", url: originTestURL, compare: basemovedTestBoardOnly,
			own:         iface.GhResult{Exit: 1, Stderr: []byte("GraphQL: Could not resolve to a Repository\n")},
			wantRefusal: basemovedTestBoard + " gh repo view failed (GraphQL: Could not resolve to a Repository): " + basemovedTestFix},
		{name: "board only, gh names no repo", repo: "o/r", url: originTestURL, compare: basemovedTestBoardOnly, own: basemovedTestOK("not json"),
			wantRefusal: basemovedTestBoard + " gh repo view named no GitHub repo: " + basemovedTestFix},
		{name: "board only, no origin", repo: "o/r", compare: basemovedTestBoardOnly,
			wantRefusal: basemovedTestBoard + " {dir}, the board's repo, has no origin: " + basemovedTestFix, wantCalls: "api repos/o/r/compare/" + basemovedTestHead + "...main"},
		{name: "board only, gh past the wait", repo: "o/r", url: originTestURL, compare: basemovedTestBoardOnly, own: basemovedTestHang,
			wantRefusal: basemovedTestBoard + " gh did not say within 2s which GitHub repo the board's origin is: " + basemovedTestFix},
		{name: "board only, gh fails, on GitHub's merge", repo: "o/r", url: originTestURL, compare: basemovedTestBoardOnly, merged: true,
			own:         iface.GhResult{Exit: 1, Stderr: []byte("gh: HTTP 502\n")},
			wantRefusal: basemovedTestBoard + " gh repo view failed (gh: HTTP 502): " + basemovedTestPullFix},
		{name: "a compare that fails", repo: "o/r", compare: iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")},
			wantRefusal: basemovedTestWhy + ": gh api repos/o/r/compare/" + basemovedTestHead + "...main: gh: Not Found (HTTP 404)"},
		{name: "a compare that fails, on GitHub's merge", repo: "o/r", merged: true, compare: iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")},
			wantRefusal: basemovedTestWhy + ": gh api repos/o/r/compare/" + basemovedTestHead + "...main: gh: Not Found (HTTP 404); " + PullFirst},
		{name: "a compare that lists no file", repo: "o/r", compare: basemovedTestOK(`{"ahead_by":1,"files":[]}`),
			wantRefusal: basemovedTestWhy + ": the compare of 1111111 with main lists no file for 1 commit(s): " + basemovedTestFix},
		{name: "a compare that lists no file, on GitHub's merge", repo: "o/r", merged: true, compare: basemovedTestOK(`{"ahead_by":1,"files":[]}`),
			wantRefusal: basemovedTestWhy + ": the compare of 1111111 with main lists no file for 1 commit(s): " + basemovedTestPullFix},
		{name: "a count that is no whole number", repo: "o/r", compare: basemovedTestOK(`{"ahead_by":true,"files":[{"filename":"bin/x.sh"}]}`),
			wantRefusal: basemovedTestWhy + ": True\nbin/x.sh"},
		{name: "a compare past the wait", repo: "o/r", compare: basemovedTestHang, wantRefusal: basemovedTestWhy + ": the compare took over 2s"},
		{name: "a compare past the wait, on GitHub's merge", repo: "o/r", merged: true, compare: basemovedTestHang,
			wantRefusal: basemovedTestWhy + ": the compare took over 2s; " + PullFirst},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host := &basemovedTestHost{compare: tc.compare, repo: tc.own}
			count, refusal, dir := basemovedTestRun(t, tc.repo, tc.url, tc.merged, host, 200*time.Millisecond)
			want := strings.ReplaceAll(tc.wantRefusal, "{dir}", dir)
			if count != tc.wantCount || refusal != want {
				t.Errorf("count %q, refusal %q; want count %q, refusal %q", count, refusal, tc.wantCount, want)
			}
			if got := strings.Join(host.calls, ","); tc.wantCalls != "" && got != tc.wantCalls {
				t.Errorf("gh ran %q, want %q", got, tc.wantCalls)
			}
		})
	}
}
