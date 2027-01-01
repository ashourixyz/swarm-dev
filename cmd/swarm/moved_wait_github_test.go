package main

// The tests of a command GitHub's GraphQL limit stops (wait_github.go): merge, _review-threads, _pr-ready and
// review as the real command over movedMergeGatesFix's gh, and the drive's review of a held pass.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/review"
)

// gh's own words: a command's and gh api graphql's for a spent budget, the secondary limit's, and another failure's.
const (
	movedWaitGithubSpent     = "GraphQL: API rate limit already exceeded for user ID 1."
	movedWaitGithubSpentAPI  = "gh: API rate limit already exceeded for user ID 1."
	movedWaitGithubSecondary = "HTTP 403: You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
	movedWaitGithubOther     = "GraphQL: Something went wrong while executing your query."
)

// movedWaitGithubNew is a project whose story s's review passed on the PR's head, and whose GraphQL budget,
// asked through GraphQL itself, resets at the time it gives.
func movedWaitGithubNew(t *testing.T) (*movedMergeGatesFix, time.Time) {
	t.Helper()
	f := movedMergeGatesNew(t)
	f.write("proj/.swarm/reviews/s.md", "head: "+movedMergeGatesHead+"\n## Findings\nnone\n")
	reset := time.Now().Add(20 * time.Minute).UTC().Truncate(time.Second)
	f.set("ratelimit", fmt.Sprintf(`{"data":{"rateLimit":{"remaining":0,"resetAt":%q}}}`, reset.Format(time.RFC3339)))
	return f, reset
}

// movedWaitGithubLine is the line a command refused until reset ends with.
func movedWaitGithubLine(reset time.Time) string {
	return "rate limited: GitHub's GraphQL budget resets at " + reset.Format(time.RFC3339) +
		"; run swarm.sh wait-github in the background, then run this command again\n"
}

// Each command ends as on any other failure of the same gh call, same exit and same lines, and then says when
// to run it again. If one stops noting its gh's refusals, its review agent takes a spent budget for a failed
// read and leaves the PR to the lead; if another failure, or the secondary limit, printed the line, the agent
// would wait for a reset that changes nothing.
func TestMovedWaitGithubLine(t *testing.T) {
	t.Parallel()
	head := movedMergeGatesHead
	for _, c := range []struct {
		name, call, spent string
		args              []string
		code              int
	}{
		{"merge's first read", "pr view 7 ", movedWaitGithubSpent, []string{"merge", movedMergeGatesURL}, 1},
		{"merge's read of the merge queue", "mergeQueue(branch", movedWaitGithubSpentAPI, []string{"merge", movedMergeGatesURL}, 1},
		{"merge's merge", "pr merge ", movedWaitGithubSpent, []string{"merge", movedMergeGatesURL}, 1},
		{"merge's read of a draft's threads", "reviewThreads", movedWaitGithubSpentAPI, []string{"merge", movedMergeGatesURL}, 1},
		{"_review-threads", "reviewThreads", movedWaitGithubSpentAPI, []string{reviewThreadsName, movedMergeGatesURL}, reviewThreadsFailed},
		{"_review-threads --resolve", "reviewThreads", movedWaitGithubSpentAPI, []string{reviewThreadsName, reviewThreadsResolve, movedMergeGatesURL, "T1", "note"}, reviewThreadsFailed},
		{"_pr-ready's read of the PR", "pr view ", movedWaitGithubSpent, []string{"_pr-ready", "s", movedMergeGatesURL}, prReadyFailed},
		{"_pr-ready's read of the threads", "reviewThreads", movedWaitGithubSpentAPI, []string{"_pr-ready", "s", movedMergeGatesURL}, prReadyNot},
		{"_pr-ready's mark", "pr ready ", movedWaitGithubSpent, []string{"_pr-ready", "s", movedMergeGatesURL}, prReadyFailed},
		{"review's read of the head", "pr view 7 ", movedWaitGithubSpent, []string{"review", "s", "--head", head, movedMergeGatesURL}, 1},
		{"review's read of the threads", "reviewThreads", movedWaitGithubSpentAPI, []string{"review", "s", "--head", head, movedMergeGatesURL}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f, reset := movedWaitGithubNew(t)
			f.write("proj/note", "declined\n")
			mark := filepath.Join(f.proj, waitGithubFile)
			run := func(why string) (int, string) {
				f.fresh()
				f.set("fails", c.call+"|"+why, "ratelimit", fmt.Sprintf(`{"data":{"rateLimit":{"remaining":0,"resetAt":%q}}}`, reset.Format(time.RFC3339)))
				if strings.HasPrefix(c.name, "_pr-ready") || strings.Contains(c.name, "draft") {
					f.set("draft", "true")
				}
				return f.run(c.args...)
			}
			code, other := run(movedWaitGithubOther)
			if code != c.code || strings.Contains(other, "rate limited:") {
				t.Errorf("another failure: exit %d, want %d and no rate limited: line:\n%s", code, c.code, other)
			}
			code, out := run(movedWaitGithubSecondary)
			if code != c.code || strings.Contains(out, "rate limited:") {
				t.Errorf("the secondary limit: exit %d, want %d and no rate limited: line:\n%s", code, c.code, out)
			}
			if _, err := os.Stat(mark); err == nil {
				t.Errorf("another failure or the secondary limit left a mark: %q", f.read("proj/"+waitGithubFile))
			}
			code, out = run(c.spent)
			if want := strings.ReplaceAll(other, movedWaitGithubOther, c.spent) + movedWaitGithubLine(reset); code != c.code || out != want {
				t.Errorf("a spent budget: exit %d, want %d; it printed\n%swant\n%s", code, c.code, out, want)
			}
			if got := strings.TrimSpace(f.read("proj/" + waitGithubFile)); got != strconv.FormatInt(reset.Unix(), 10) {
				t.Errorf("the mark holds %q, want %d", got, reset.Unix())
			}
		})
	}
}

// A merge refused midway has read the PR's head already. If its rerun kept that read, it would merge a head
// its checks never saw, so the second run starts over: it reads the head again and merges the one it finds.
func TestMovedWaitGithubMergeMidway(t *testing.T) {
	t.Parallel()
	f, reset := movedWaitGithubNew(t)
	const read = "pr view 7 --repo o/r --json state,headRefOid"
	f.set("fails", "pr merge |"+movedWaitGithubSpent)
	code, out := f.run("merge", movedMergeGatesURL)
	if code != 1 || !strings.HasSuffix(out, movedWaitGithubLine(reset)) || len(f.calls(read)) == 0 || len(f.calls("pr merge ")) != 1 {
		t.Errorf("a merge refused midway: exit %d, want 1 with the rate limited: line last; gh calls %q:\n%s", code, f.calls(), out)
	}
	before, pushed := len(f.calls(read)), strings.Repeat("2", 40)
	f.set("fails", "", "head", pushed, pushed+".checks", movedMergeGatesGreen, "workflows."+pushed, "[]")
	code, out = f.run("merge", movedMergeGatesURL)
	if code != 0 || strings.Contains(out, "rate limited:") || len(f.calls(read)) == before || len(f.calls("pr merge ", "--match-head-commit "+pushed)) != 1 {
		t.Errorf("its second run: exit %d, want 0, the head read again and %s merged; gh calls %q:\n%s", code, pushed[:7], f.calls("pr "), out)
	}
}

// The drive runs review --head in line. If the review waited for the reset, the drive's tick would hang an
// hour with its pid file held; if it dropped the held record, nobody would record the pass once GitHub
// answers again.
func TestMovedWaitGithubDrive(t *testing.T) {
	t.Parallel()
	f, _ := movedWaitGithubNew(t)
	f.story("s", "status: blocked", "depends_on: [parent]", "held_by: parent", "kind: code")
	held, err := review.Held("s", movedMergeGatesURL, movedMergeGatesHead, "parent")
	if err != nil {
		t.Fatal(err)
	}
	f.write("proj/.swarm/review-held/s", held)
	f.set("fails", "reviewThreads|"+movedWaitGithubSpentAPI)
	_, out := f.run("_drive", driveTickArg)
	if !strings.Contains(out, "drive: review s --head "+movedMergeGatesHead+" "+movedMergeGatesURL) || len(f.calls("reviewThreads")) == 0 {
		t.Errorf("the tick ran no review of the held pass; gh calls %q:\n%s", f.calls(), out)
	}
	if got := f.read("proj/.swarm/review-held/s"); got != held {
		t.Errorf("the held record is %q, want %q as it was:\n%s", got, held, out)
	}
	if _, err := os.Stat(f.proj + "/.swarm/drive/pid"); err == nil {
		t.Errorf("the tick ended and left the drive's pid file:\n%s", out)
	}
}

// A wait ends on TERM, before the mark, with TERM's exit and no GitHub call. If its sleep ignored the signal,
// closing the agent's pane would leave the wait behind for up to an hour.
func TestMovedWaitGithubTerm(t *testing.T) {
	t.Parallel()
	f, reset := movedWaitGithubNew(t)
	f.write("proj/"+waitGithubFile, strconv.FormatInt(reset.Unix(), 10)+"\n")
	cmd := exec.Command(os.Args[0], waitGithubName)
	cmd.Dir, cmd.Env, cmd.WaitDelay = f.proj, f.environ(), childWait
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
		t.Fatalf("wait-github ended before the mark with exit %d: %s", cmd.ProcessState.ExitCode(), out.String())
	case <-time.After(time.Second):
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(movedMergeGatesSoon):
		_ = cmd.Process.Kill()
		<-done
		t.Fatal("wait-github ran on after a TERM")
	}
	if code := cmd.ProcessState.ExitCode(); code != refsSignalBase+int(syscall.SIGTERM) || out.String() != "" || len(f.calls()) != 0 {
		t.Errorf("wait-github on a TERM: exit %d, %q, gh calls %q; want %d and neither", code, out.String(), f.calls(), refsSignalBase+int(syscall.SIGTERM))
	}
}
