package merge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The heads every case names: the PR's head before GitHub merged main in, the head that merge made, and
// a push after it.
const (
	baseciTestOld  = "1111111111111111111111111111111111111111"
	baseciTestNew  = "3333333333333333333333333333333333333333"
	baseciTestPush = "5555555555555555555555555555555555555555"
	baseciTestURL  = "https://github.com/o/r/pull/7"
	baseciTestWho  = baseciTestURL + "'s head 3333333 (1111111 with main merged in)"
	baseciTestNext = "wait-pr --head " + baseciTestNew + " " + baseciTestURL + ", then merge --head " + baseciTestNew + " " + baseciTestURL + "; " + PullFirst
)

// baseciTestWait is the wait on the new head of o/r's PR 7, ended with exit and out.
func baseciTestWait(exit int, out string) BaseCIWait {
	return BaseCIWait{Repo: "o/r", N: "7", Old: baseciTestOld, New: baseciTestNew, Base: "main", Exit: exit, Out: out}
}

// TestBaseCIReadsHowTheWaitEnded pins each cause base_ci read from wait-pr's exit and its last red: or
// wait_pr_fail line, and each refusal word for word: a red line counts only on exit 1 and only when it
// says something, the last line of each kind wins, and a wait that said nothing names its exit.
func TestBaseCIReadsHowTheWaitEnded(t *testing.T) {
	noRun := ".github/workflows/ci.yml: a pull_request into main runs it, but it has no run on 3333333 after 60s"
	cases := []struct {
		name, out, wantCause, wantRefusal string
		exit                              int
	}{
		{name: "green", exit: 0, out: "green: 3333333\n"},
		{name: "red", exit: 1, out: "red: an old one\nred: test (failure) https://github.com/o/r/runs/test\n", wantCause: "red",
			wantRefusal: "base merged, red: " + baseciTestWho + " is red: test (failure) https://github.com/o/r/runs/test; " + PullFirst + ", then fixes it and pushes"},
		{name: "a red line on exit 2 is no red", exit: 2, out: "red: x\nswarm: wait-pr: timed out after 6s, still pending: test (in_progress)\n", wantCause: "timed out",
			wantRefusal: "base merged, timed out: " + baseciTestWho + ": timed out after 6s, still pending: test (in_progress): " + baseciTestNext},
		{name: "an empty red line is read past", exit: 1, out: "red: \n", wantCause: "unread",
			wantRefusal: "base merged, unread: " + baseciTestWho + ": wait-pr exited 1: " + baseciTestNext},
		{name: "rate limited", exit: 2, out: "swarm: wait-pr: rate limited until soon\n", wantCause: "timed out",
			wantRefusal: "base merged, timed out: " + baseciTestWho + ": rate limited until soon: " + baseciTestNext},
		{name: "no check runs", exit: 2, out: "swarm: wait-pr: no check runs on 3333333 after 60s\n", wantCause: "no check runs",
			wantRefusal: "base merged, no check runs: " + baseciTestWho + ": no check runs on 3333333 after 60s: " + baseciTestNext},
		{name: "conflict", exit: 2, out: "swarm: wait-pr: conflicts with main\n", wantCause: "conflict",
			wantRefusal: "base merged, conflict: " + baseciTestWho + " conflicts with main: pull the branch first (it holds GitHub's merge 3333333), then merge origin/main in, push, and merge the new head"},
		{name: "head moved", exit: 2, out: "swarm: wait-pr: the PR's head is 5555555, not 3333333\n", wantCause: "head moved",
			wantRefusal: "base merged, head moved: " + baseciTestWho + ": the PR's head is 5555555, not 3333333: review the new head as for any new head; " + PullFirst},
		{name: "no workflow run", exit: 2, out: "swarm: wait-pr: " + noRun + "\n", wantCause: BaseCINoRun,
			wantRefusal: "base merged, no workflow run: " + baseciTestWho + ": " + noRun + ": " + baseciTestNext},
		{name: "unread, the last line kept", exit: 2, out: "swarm: wait-pr: no check runs on x\nswarm: wait-pr: error gh: Bad credentials", wantCause: "unread",
			wantRefusal: "base merged, unread: " + baseciTestWho + ": error gh: Bad credentials: " + baseciTestNext},
		{name: "said nothing", exit: 143, wantCause: "unread",
			wantRefusal: "base merged, unread: " + baseciTestWho + ": wait-pr exited 143: " + baseciTestNext},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cause, refusal := BaseCI(baseciTestWait(tc.exit, tc.out))
			if cause != tc.wantCause || refusal != tc.wantRefusal {
				t.Errorf("BaseCI = %q, %q; want %q, %q", cause, refusal, tc.wantCause, tc.wantRefusal)
			}
		})
	}
	want := "base merged, unread: mktemp failed, so CI on " + baseciTestWho + " was not read: " + baseciTestNext
	if got := BaseCIUnkept(baseciTestWait(0, "")); got != want {
		t.Errorf("BaseCIUnkept = %q; want %q", got, want)
	}
}

// baseciTestHost answers every call with run and keeps the last call's words. A result whose Exit is -2
// blocks until ctx ends and gives the cut, as the gh adapter does when the wait passes.
type baseciTestHost struct {
	run  iface.GhResult
	args string
}

func (h *baseciTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.args = strings.Join(args, " ")
	if h.run.Exit == -2 {
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return h.run
}

// baseciTestPR is gh pr view's answer for a PR in state at head.
func baseciTestPR(state, head string) iface.GhResult {
	return iface.GhResult{Stdout: []byte(`{"state":"` + state + `","headRefOid":"` + head + `"}`)}
}

// TestBasePRNowReadsThePR pins base_pr_now's read and each of its answers: open at the head goes on,
// MERGED landed, closed and a moved head refuse word for word, and every read that fails or gives no
// state and full head goes on, as merge's later guards still hold.
func TestBasePRNowReadsThePR(t *testing.T) {
	moved := "base merged, head moved: " + baseciTestURL + "'s head moved from 3333333, GitHub's merge of main, to 5555555 " +
		"while merge waited on its CI: review the new head as for any new head; " + PullFirst
	cases := []struct {
		name        string
		run         iface.GhResult
		wantLanded  bool
		wantRefusal string
	}{
		{name: "open at the head", run: baseciTestPR("OPEN", baseciTestNew)},
		{name: "merged elsewhere", run: baseciTestPR("MERGED", baseciTestNew), wantLanded: true},
		{name: "merged at another head", run: baseciTestPR("MERGED", baseciTestPush), wantLanded: true},
		{name: "closed", run: baseciTestPR("CLOSED", baseciTestNew), wantRefusal: baseciTestURL + " is CLOSED, not open: it closed while merge waited on 3333333"},
		{name: "a push during the wait", run: baseciTestPR("OPEN", baseciTestPush), wantRefusal: moved},
		{name: "gh fails", run: iface.GhResult{Exit: 1, Stdout: baseciTestPR("CLOSED", baseciTestNew).Stdout}},
		{name: "gh does not start", run: iface.GhResult{Exit: -1, NoStart: errors.New("no gh")}},
		{name: "gh killed", run: iface.GhResult{Exit: -1, Signal: 9}},
		{name: "the read past its wait", run: iface.GhResult{Exit: -2}},
		{name: "not JSON", run: iface.GhResult{Stdout: []byte("oops")}},
		{name: "no state", run: iface.GhResult{Stdout: []byte(`{"headRefOid":"` + baseciTestNew + `"}`)}},
		{name: "a null state", run: iface.GhResult{Stdout: []byte(`{"state":null,"headRefOid":"` + baseciTestNew + `"}`)}},
		{name: "a key of another case", run: iface.GhResult{Stdout: []byte(`{"State":"CLOSED","headRefOid":"` + baseciTestNew + `"}`)}},
		{name: "a state that is no string", run: iface.GhResult{Stdout: []byte(`{"state":1,"headRefOid":"` + baseciTestNew + `"}`)}},
		{name: "a short head", run: baseciTestPR("CLOSED", "3333333")},
		{name: "an empty state", run: baseciTestPR("", baseciTestNew)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &baseciTestHost{run: tc.run}
			c := BasePRNowCall{Repo: "o/r", N: "7", Head: baseciTestNew, Base: "main", URL: baseciTestURL, Wait: 50 * time.Millisecond}
			landed, refusal := BasePRNow(context.Background(), h, c)
			if landed != tc.wantLanded || refusal != tc.wantRefusal {
				t.Errorf("BasePRNow = %v, %q; want %v, %q", landed, refusal, tc.wantLanded, tc.wantRefusal)
			}
			if want := "pr view 7 --repo o/r --json state,headRefOid"; h.args != want {
				t.Errorf("gh %q; want gh %q", h.args, want)
			}
		})
	}
}
