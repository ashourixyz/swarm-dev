package main

import (
	"strings"
	"testing"
)

// ghAPITestREST is a config with gh_api = rest.
const ghAPITestREST = "gh_api = rest"

// ghAPITestFull is .swarm/gh-rate with both budgets full until 2100.
const ghAPITestFull = "5000 5000 4102444800\ngraphql 5000 5000 4102444800\n"

// ghAPITestLoop is wait-pr's fixture with gh_api = rest, a .swarm/gh-rate of rate, and a gh that answers
// GraphQL: the PR's one check in progress twice, then green.
func ghAPITestLoop(t *testing.T, rate string, files map[string]string) movedWaitFx {
	t.Helper()
	reply := func(check string) string { return movedWaitPrReply(movedWaitHead, 4000, 1, check, "") }
	f := movedWaitPrFx(t, movedWaitStubFile(t), map[string]string{"proj/.claude/swarm/config": ghAPITestREST + "\n", "proj/.swarm/gh-rate": rate,
		"graphql.err": "-", "graphql.1": reply("test in_progress"), "graphql.2": reply("test in_progress"), "graphql": reply("test success")})
	f.write(t, files)
	movedWaitPrGit(t, f)
	return f
}

// With gh_api = rest and both budgets full, watch, wait-pr and merge's check of its head each read by
// REST: no api graphql call, though gh answers one. If one of them did not hand its loop the setting, its
// case goes red.
func TestGhAPIRestReadsByREST(t *testing.T) {
	t.Parallel()
	t.Run("watch", func(t *testing.T) {
		t.Parallel()
		f := ghAPITestLoop(t, ghAPITestFull, map[string]string{"on/sleep": movedWaitPrStop})
		_, out, errs := f.run(t, nil, "watch")
		f.movedWaitPrReads(t, map[string]int{"graphql": 0, "prs": 1})
		if t.Failed() {
			t.Logf("output %q", out+errs)
		}
	})
	t.Run("wait-pr", func(t *testing.T) {
		t.Parallel()
		f := ghAPITestLoop(t, ghAPITestFull, nil)
		code, out, errs := f.run(t, []string{"SWARM_MERGE_POLL=7", "SWARM_WAIT_PR_RETRY=1"}, "wait-pr", movedWaitPrURL)
		if code != 0 || errs != "" {
			t.Errorf("exit %d, stdout %q, stderr %q; want 0 and nothing on stderr", code, out, errs)
		}
		f.movedWaitPrReads(t, map[string]int{"graphql": 0, "view": 0, "pull": 1, "checks1": 1})
	})
	t.Run("merge", func(t *testing.T) {
		t.Parallel()
		f := movedMergeGatesNew(t, ghAPITestREST)
		f.set("gq", movedMergeGatesBudget())
		f.write("proj/.swarm/gh-rate", ghAPITestFull)
		f.merged(movedMergeGatesURL)
		if g, r := len(f.calls("api graphql", "statusCheckRollup")), len(f.calls("commits/"+movedMergeGatesHead+"/check-runs")); g != 0 || r == 0 {
			t.Errorf("%d GraphQL reads of the head's checks and %d by REST, want none and some", g, r)
		}
	})
}

// wait-pr under gh_api = rest with REST spent polls by GraphQL, says so once over three polls and once more as
// it ends (mainNotice), and pauses its own poll between them, not until REST's reset in 2100.
func TestGhAPIRestSpentPollsByGraphQL(t *testing.T) {
	t.Parallel()
	f := ghAPITestLoop(t, "50 5000 4102444800\n", nil)
	code, out, errs := f.run(t, []string{"SWARM_MERGE_POLL=7", "SWARM_WAIT_PR_RETRY=1"}, "wait-pr", movedWaitPrURL)
	const said = "swarm: wait-pr: GitHub's REST budget is nearly spent (50 of 5000 calls left), so polls read by GraphQL until it resets at 2100-01-01T00:00:00Z\n" +
		"GitHub's REST budget is spent until 2100-01-01T00:00:00Z, so reads go by GraphQL until then\n"
	if code != 0 || errs != said {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q, each line once", code, out, errs, said)
	}
	f.movedWaitPrReads(t, map[string]int{"graphql": 3, "checks1": 0})
	if got := f.read("sleeps"); got != "7\n7\n" {
		t.Errorf("it paused %q, want two polls of 7", got)
	}
}

// A REST read that GitHub refuses for a spent budget, in a wait that had no word of it, sends the next poll
// to GraphQL after the retry pause. If the wait asked when REST resets, it would sleep until 2100.
func TestGhAPIRestRefusedMovesToGraphQL(t *testing.T) {
	t.Parallel()
	refused := `case "$*" in *check-runs*)
printf 'HTTP/2.0 403 Forbidden\r\nX-Ratelimit-Limit: 5000\r\nX-Ratelimit-Remaining: 0\r\nX-Ratelimit-Reset: 4102444800\r\nX-Ratelimit-Resource: core\r\n\r\n{}'
echo x >> "$R/reads.refused"; echo "gh: API rate limit exceeded for user ID 1. (HTTP 403)" >&2; exit 1 ;;
esac
`
	f := ghAPITestLoop(t, "", map[string]string{"on/gh": refused + movedWaitPrGh, "budget": "4102444800 2100-01-01T00:00:00Z\n"})
	code, out, errs := f.run(t, []string{"SWARM_MERGE_POLL=7", "SWARM_WAIT_PR_RETRY=1"}, "wait-pr", movedWaitPrURL)
	if code != 0 || strings.Contains(out, "rate limited:") {
		t.Errorf("exit %d, stdout %q, stderr %q; want green with no wait for REST's reset", code, out, errs)
	}
	f.movedWaitPrReads(t, map[string]int{"refused": 1, "graphql": 3, "budget": 0})
	if got := f.read("sleeps"); got != "1\n7\n7\n" {
		t.Errorf("it paused %q, want the retry's 1 and two polls of 7", got)
	}
}
