package work

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// prsHost answers each gh call in turn, and records each.
type prsHost struct {
	answers []iface.GhResult
	calls   []string
}

func (h *prsHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	if _, ok := ctx.Deadline(); !ok {
		return iface.GhResult{Exit: 1, Stderr: []byte("no deadline")}
	}
	if len(h.calls) > len(h.answers) {
		return iface.GhResult{Exit: 1, Stderr: []byte("no more answers")}
	}
	return h.answers[len(h.calls)-1]
}

// prsObj is a JSON object of the answer.
type prsObj = map[string]any

const prsURL = "https://github.com/o/r/pull/"

// prsAt is a time on the day the synthetic PRs moved, as GitHub writes it.
func prsAt(clock string) string { return "2026-12-30T" + clock + ":00Z" }

// prsTime is prsAt as the facts give it.
func prsTime(t *testing.T, clock string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, prsAt(clock))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// prsRun is a check run of the workflow run id, whose check's id is id too. A conclusion of "" is one
// still to finish, to which GitHub gives a null time.
func prsRun(name string, id int, event, conclusion, completed string) prsObj {
	o := prsObj{"__typename": "CheckRun", "databaseId": id, "name": name, "status": "COMPLETED", "conclusion": conclusion,
		"completedAt": completed, "checkSuite": prsObj{"status": "COMPLETED", "workflowRun": prsObj{"databaseId": id, "event": event, "workflow": prsObj{"databaseId": 7}}}}
	if conclusion == "" {
		o["status"], o["conclusion"] = "IN_PROGRESS", nil
	}
	if completed == "" {
		o["completedAt"] = nil
	}
	return o
}

// prsGoing is check o in a workflow run that is still going.
func prsGoing(o prsObj) prsObj {
	o["checkSuite"].(prsObj)["status"] = "IN_PROGRESS"
	return o
}

// prsStatus is a commit status.
func prsStatus(name, state, created string) prsObj {
	return prsObj{"__typename": "StatusContext", "context": name, "state": state, "createdAt": created}
}

// prsReview is one review, by a deleted account when login is "".
func prsReview(login, at string) prsObj {
	if login == "" {
		return prsObj{"submittedAt": at, "author": nil}
	}
	return prsObj{"submittedAt": at, "author": prsObj{"login": login}}
}

// prsOne is an open PR by "agent" on branch, opened at 08:00 with a head of 09:00, and with's fields over it.
func prsOne(n int, branch string, checks, reviews []prsObj, with prsObj) prsObj {
	head := fmt.Sprintf("head%d", n)
	var rollup any
	if checks != nil {
		rollup = prsObj{"contexts": prsObj{"totalCount": len(checks), "nodes": checks}}
	}
	o := prsObj{"url": fmt.Sprint(prsURL, n), "headRefName": branch, "headRefOid": head, "isCrossRepository": false,
		"isDraft": false, "isInMergeQueue": false, "createdAt": prsAt("08:00"), "author": prsObj{"login": "agent"},
		"commits": prsObj{"nodes": []prsObj{{"commit": prsObj{"oid": head, "committedDate": prsAt("09:00"), "statusCheckRollup": rollup}}}},
		"reviews": prsObj{"totalCount": len(reviews), "nodes": reviews}}
	for k, v := range with {
		o[k] = v
	}
	return o
}

// prsAnswer is gh's answer whose repository is repo.
func prsAnswer(t *testing.T, repo any) iface.GhResult {
	t.Helper()
	b, err := json.Marshal(prsObj{"data": prsObj{"repository": repo}})
	if err != nil {
		t.Fatal(err)
	}
	return iface.GhResult{Stdout: b}
}

// prsListed is one page of open PRs, with the next page's cursor when there is one.
func prsListed(t *testing.T, next string, prs ...prsObj) iface.GhResult {
	t.Helper()
	return prsAnswer(t, prsObj{"nameWithOwner": "o/r", "pullRequests": prsObj{
		"pageInfo": prsObj{"hasNextPage": next != "", "endCursor": next}, "nodes": append([]prsObj{}, prs...)}})
}

// TestPRs reads two pages and checks every field of every PR. Red if the second page is dropped (5 and
// 6 go), a pending check reads as finished (1's Checked becomes 23:00, or lint and vote leave Pending), a
// fork's PR is kept (3 and 9), a failed check a newer run replaced stays red (2's test), one whose newest
// run is still going reads as settled (2's deploy), or the queue, draft or cut-list facts are lost.
func TestPRs(t *testing.T) {
	other := prsRun("other-app", 9, "push", "FAILURE", prsAt("10:30"))
	other["checkSuite"] = prsObj{"workflowRun": nil}
	h := &prsHost{answers: []iface.GhResult{
		prsListed(t, "c1",
			prsOne(1, "story/a", []prsObj{
				prsRun("test", 1, "pull_request", "SUCCESS", prsAt("10:00")),
				prsRun("lint", 2, "pull_request", "", prsAt("23:00")),
				prsStatus("vote", "PENDING", prsAt("23:30")),
				prsStatus("bot", "FAILURE", prsAt("10:10")),
			}, []prsObj{prsReview("critic", prsAt("11:00")), prsReview("", prsAt("11:30")), prsReview("critic", prsAt("10:50"))},
				prsObj{"isDraft": true}),
			prsOne(2, "story/b", []prsObj{
				prsRun("test", 11, "pull_request", "CANCELLED", prsAt("10:00")),
				prsRun("test", 12, "pull_request", "SUCCESS", prsAt("10:20")),
				prsRun("build", 11, "pull_request", "FAILURE", prsAt("10:01")),
				prsRun("build", 12, "pull_request", "SKIPPED", prsAt("10:02")),
				prsRun("e2e", 11, "pull_request", "TIMED_OUT", prsAt("10:03")),
				prsRun("e2e", 12, "push", "SUCCESS", prsAt("10:04")),
				other,
				prsRun("deploy", 11, "pull_request", "FAILURE", prsAt("10:05")),
				prsGoing(prsRun("deploy", 12, "pull_request", "SUCCESS", prsAt("10:06"))),
				prsRun("docs", 11, "pull_request", "FAILURE", prsAt("10:07")),
				prsRun("docs", 13, "pull_request", "SUCCESS", prsAt("10:09")),
				prsGoing(prsRun("docs", 12, "pull_request", "SUCCESS", prsAt("10:08"))),
				prsRun("vet", 11, "pull_request", "FAILURE", prsAt("10:05")),
				prsGoing(prsRun("vet", 12, "pull_request", "", "")),
			}, nil, prsObj{"isInMergeQueue": true}),
			prsOne(3, "story/c", nil, nil, prsObj{"isCrossRepository": true}),
			prsOne(4, "fix/nobody", nil, nil, nil)),
		prsListed(t, "",
			prsOne(5, "fix/combined", nil, nil, nil),
			prsOne(6, "story/f", []prsObj{prsRun("test", 1, "pull_request", "NEUTRAL", prsAt("12:00"))}, []prsObj{prsReview("agent", prsAt("13:00"))},
				prsObj{"reviews": prsObj{"totalCount": 2, "nodes": []prsObj{prsReview("agent", prsAt("13:00"))}},
					"commits": prsObj{"nodes": []prsObj{{"commit": prsObj{"oid": "head6", "committedDate": prsAt("09:00"), "statusCheckRollup": prsObj{
						"contexts": prsObj{"totalCount": 101, "nodes": []prsObj{prsRun("test", 1, "pull_request", "NEUTRAL", prsAt("12:00"))}}}}}}}}),
			prsOne(9, "main", nil, nil, prsObj{"isCrossRepository": true})),
	}}
	got, err := PRsRead(context.Background(), h, "o/r", map[string][]string{
		prsURL + "5": {"e", "d"}, prsURL + "1": {"a"}, prsURL + "9": {"z"}, "https://github.com/o/else/pull/4": {"y"}})
	if err != nil {
		t.Fatal(err)
	}
	opened, committed := prsTime(t, "08:00"), prsTime(t, "09:00")
	want := []PRsFacts{
		{URL: prsURL + "1", Slugs: []string{"a"}, State: PRsOpen, Head: "head1", Draft: true, Checks: 4, Pending: []string{"lint", "vote"},
			Red: []string{"bot"}, Opened: opened, Committed: committed, Checked: prsTime(t, "10:10"), Reviewed: prsTime(t, "11:30")},
		{URL: prsURL + "2", Slugs: []string{"b"}, State: PRsOpen, Head: "head2", Queued: true, Checks: 14, Pending: []string{"deploy", "vet"}, Red: []string{"build", "e2e", "other-app"},
			Opened: opened, Committed: committed, Checked: prsTime(t, "10:30")},
		{URL: prsURL + "5", Slugs: []string{"d", "e"}, State: PRsOpen, Head: "head5", Opened: opened, Committed: committed},
		{URL: prsURL + "6", Slugs: []string{"f"}, State: PRsOpen, Head: "head6", Checks: 101, MoreChecks: true, MoreReviews: true,
			Opened: opened, Committed: committed, Checked: prsTime(t, "12:00")},
	}
	if len(got) != len(want) {
		t.Fatalf("PRsRead gave %d PRs, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("PR %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
	if len(h.calls) != 2 || strings.Contains(h.calls[0], "after=") || !strings.Contains(h.calls[1], "-f after=c1 ") {
		t.Errorf("calls %q: want two pages, the second after c1", h.calls)
	}
}

// Red if updatedAt, a comment or a review by the PR's own author moves any time of a PR.
func TestPRsIgnoresWhatMovesNothing(t *testing.T) {
	read := func(more prsObj, reviews ...prsObj) []PRsFacts {
		checks := []prsObj{prsRun("test", 1, "pull_request", "SUCCESS", prsAt("10:00"))}
		got, err := PRsRead(context.Background(), &prsHost{answers: []iface.GhResult{prsListed(t, "", prsOne(1, "story/a", checks, reviews, more))}}, "o/r", nil)
		if err != nil || len(got) != 1 {
			t.Fatalf("PRsRead = %+v, %v; want one PR", got, err)
		}
		return got
	}
	critic := prsReview("critic", prsAt("11:00"))
	still := read(prsObj{"updatedAt": prsAt("11:00")}, critic)
	moved := read(prsObj{"updatedAt": prsAt("20:00"), "comments": prsObj{"nodes": []prsObj{{"createdAt": prsAt("20:00")}}}},
		critic, prsReview("agent", prsAt("20:00")))
	if !reflect.DeepEqual(still, moved) {
		t.Errorf("the PR moved:\n before %+v\n after  %+v", still, moved)
	}
	if strings.Contains(prsOpenQuery, "updatedAt") || strings.Contains(prsOpenQuery, "comments") {
		t.Errorf("the query asks for updatedAt or comments: %s", prsOpenQuery)
	}
}

// Red if a read of the open PRs that cannot be trusted gives no error, one without the repo or the
// reason, or an empty list that reads as a repo with no PR.
func TestPRsFailsOnAReadItCannotTrust(t *testing.T) {
	more := make([]iface.GhResult, prsPages)
	for i := range more {
		more[i] = prsListed(t, "next")
	}
	stopped, stop := context.WithCancelCause(context.Background())
	stop(errors.New("the command's own deadline"))
	for name, c := range map[string]struct {
		ctx     context.Context
		answers []iface.GhResult
		why     string
	}{
		"gh fails":             {answers: []iface.GhResult{{Exit: 1, Stderr: []byte("HTTP 502\n")}}, why: "HTTP 502"},
		"half an answer":       {answers: []iface.GhResult{{Exit: 1, Stdout: prsListed(t, "").Stdout, Stderr: []byte("rate limit")}}, why: "rate limit"},
		"the second page":      {answers: []iface.GhResult{prsListed(t, "c1", prsOne(1, "story/a", nil, nil, nil)), {Exit: 1, Stderr: []byte("HTTP 503")}}, why: "HTTP 503"},
		"past the bound":       {answers: []iface.GhResult{{Exit: -1, CutShort: true}}, why: "gh ran past 30s"},
		"cut by the caller":    {ctx: stopped, answers: []iface.GhResult{{Exit: -1, CutShort: true}}, why: "the command's own deadline"},
		"killed":               {answers: []iface.GhResult{{Exit: -1, Signal: 9}}, why: "signal 9"},
		"no gh":                {answers: []iface.GhResult{{Exit: -1, NoStart: errors.New("no gh on PATH")}}, why: "no gh on PATH"},
		"not JSON":             {answers: []iface.GhResult{{Stdout: []byte("oops")}}, why: "unreadable answer"},
		"no repository":        {answers: []iface.GhResult{prsAnswer(t, nil)}, why: "no repository"},
		"a repository of none": {answers: []iface.GhResult{prsAnswer(t, prsObj{})}, why: "no list of PRs"},
		"a PR of no URL":       {answers: []iface.GhResult{prsListed(t, "", prsObj{})}, why: "a PR whose URL is"},
		"past the page cap":    {answers: more, why: "more than 500 open PRs"},
	} {
		if c.ctx == nil {
			c.ctx = context.Background()
		}
		got, err := PRsRead(c.ctx, &prsHost{answers: c.answers}, "o/r", map[string][]string{prsURL + "1": {"a"}})
		if err == nil || got != nil || !strings.HasPrefix(err.Error(), "o/r: ") || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: PRsRead = %+v, %v; want no facts and an error that names o/r and says %q", name, got, err, c.why)
		}
	}
	if got, err := PRsRead(context.Background(), &prsHost{}, "nowhere", nil); err == nil || got != nil {
		t.Errorf("a repo with no owner: PRsRead = %+v, %v; want an error", got, err)
	}
}

// Red if a PR whose last commit is not the head GitHub gives shows that commit's checks as the head's.
func TestPRsSaysWhenTheCommitIsNotTheHead(t *testing.T) {
	pr := prsOne(1, "story/a", []prsObj{prsRun("test", 1, "pull_request", "SUCCESS", prsAt("10:00"))}, nil, prsObj{"headRefOid": "newer"})
	got, err := PRsRead(context.Background(), &prsHost{answers: []iface.GhResult{prsListed(t, "", pr)}}, "o/r", nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("PRsRead = %+v, %v; want one PR", got, err)
	}
	if f := got[0]; f.Err == nil || !strings.Contains(f.Err.Error(), "newer") || f.Checks != 0 || !f.Checked.IsZero() || !f.Committed.IsZero() ||
		f.Head != "newer" || f.Opened.IsZero() {
		t.Errorf("facts %+v: want the head and the opening, no commit time or checks, and an Err that names the head", f)
	}
}

// Red if a PR merged by hand gives no merge time, if one failed field or query fails more than its own
// PRs or passes as closed, if a PR under the repo's old name is not found, or if more than one query reads them.
func TestPRsReadsTheNamedPRsThatAreNotOpen(t *testing.T) {
	open := prsListed(t, "", prsOne(1, "story/a", nil, nil, nil))
	named := map[string][]string{prsURL + "1": {"a"}, prsURL + "2": {"b"}, prsURL + "3": {"c", "c2"}, prsURL + "4": {"d"},
		"https://github.com/Old/Name/pull/5": {"e"}, prsURL + "6": {"f"}, prsURL + "7": {"g"}}
	ended := prsAnswer(t, prsObj{
		"p2": prsObj{"state": PRsMerged, "mergedAt": prsAt("14:00"), "isCrossRepository": false},
		"p3": prsObj{"state": PRsClosed, "mergedAt": nil, "isCrossRepository": false},
		"p4": nil,
		"p5": prsObj{"state": PRsMerged, "mergedAt": prsAt("15:00"), "isCrossRepository": false},
		"p6": prsObj{"state": PRsOpen, "mergedAt": nil, "isCrossRepository": false},
		"p7": prsObj{"state": PRsMerged, "mergedAt": prsAt("15:00"), "isCrossRepository": true},
	})
	ended.Exit, ended.Stderr = 1, []byte("could not resolve #4")
	// each row is a PR's stories, state, merge time and the word its Err must hold.
	type row struct {
		slugs, state string
		merged       time.Time
		why          string
	}
	for name, c := range map[string]struct {
		second iface.GhResult
		want   []row
	}{
		"one field fails": {ended, []row{{slugs: "a", state: PRsOpen}, {slugs: "b", state: PRsMerged, merged: prsTime(t, "14:00")},
			{slugs: "c c2", state: PRsClosed}, {slugs: "d", why: "could not resolve #4"},
			{slugs: "e", state: PRsMerged, merged: prsTime(t, "15:00")}, {slugs: "f", why: "it is open"}}},
		"the query fails": {iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502")}, []row{{slugs: "a", state: PRsOpen}, {slugs: "b", why: "HTTP 502"},
			{slugs: "c c2", why: "HTTP 502"}, {slugs: "d", why: "HTTP 502"}, {slugs: "e", why: "HTTP 502"}, {slugs: "f", why: "HTTP 502"}, {slugs: "g", why: "HTTP 502"}}},
	} {
		h := &prsHost{answers: []iface.GhResult{open, c.second}}
		got, err := PRsRead(context.Background(), h, "Old/Name", named)
		if err != nil || len(got) != len(c.want) {
			t.Errorf("%s: PRsRead gave %d PRs, %v; want %d and no error: %+v", name, len(got), err, len(c.want), got)
			continue
		}
		for i, w := range c.want {
			f := got[i]
			if strings.Join(f.Slugs, " ") != w.slugs || f.State != w.state || !f.Merged.Equal(w.merged) || (f.Err == nil) != (w.why == "") {
				t.Errorf("%s: PR %d = %+v, want %+v", name, i, f, w)
			} else if f.Err != nil && (!strings.Contains(f.Err.Error(), w.why) || !strings.HasPrefix(f.Err.Error(), "Old/Name: ")) {
				t.Errorf("%s: PR %d's Err %q does not name the repo and say %q", name, i, f.Err, w.why)
			}
		}
		if len(h.calls) != 2 || strings.Contains(h.calls[1], "number: 1)") {
			t.Errorf("%s: calls %q: want the open PRs, then one query without #1", name, h.calls)
		}
	}
}
