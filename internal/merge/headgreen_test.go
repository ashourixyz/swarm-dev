package merge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// headGreenSHA is the head every case reads.
const headGreenSHA = "1111111111111111111111111111111111111111"

// The paths the cases' gh calls end with, as the recording's stub keyed its fixtures.
const (
	headGreenRuns    = "repos/o/r/commits/" + headGreenSHA + "/check-runs?per_page=100"
	headGreenStatus  = "repos/o/r/commits/" + headGreenSHA + "/status?per_page=100"
	headGreenMerge   = "repos/o/r/commits/refs/pull/7/merge"
	headGreenListing = "repos/o/r/contents/.github/workflows?ref=" + headGreenSHA
	headGreenOdd     = "repos/o/r/contents/.github/workflows/odd.yml?ref=" + headGreenSHA
	headGreenActive  = "repos/o/r/actions/workflows?per_page=100"
	headGreenCompare = "repos/o/r/compare/main..." + headGreenSHA
	headGreenGQL     = "graphql"
	headGreenNet     = "gh: Get https://api.github.com/x: dial tcp: i/o timeout"
)

// The gh calls the cases make, as the recording's gh.log has them, the query cut.
const (
	headGreenCallGQL     = "api graphql -f o=o -f r=r -F n=7 -f h=" + headGreenSHA + " -f query=..."
	headGreenCallRuns    = "api --paginate " + headGreenRuns
	headGreenCallStatus  = "api --paginate " + headGreenStatus
	headGreenCallMerge   = "api " + headGreenMerge
	headGreenCallListing = "api " + headGreenListing
)

// headGreenRESTCalls are ci_green's calls on a green head with no workflows.
var headGreenRESTCalls = []string{headGreenCallRuns, headGreenCallStatus, headGreenCallMerge, headGreenCallListing}

// headGreenHost answers each gh call by its last argument ("graphql" for the query), the nth call of a
// key with its nth answer and every later call with its last, and a key with none as the recording's
// stub did, with a 404. With block set, the query waits for its context to end, and is cut.
type headGreenHost struct {
	answers map[string][]iface.GhResult
	block   bool
	seen    map[string]int
	calls   []string
}

func (h *headGreenHost) Run(ctx context.Context, args ...string) iface.GhResult {
	key, line := args[len(args)-1], strings.Join(args, " ")
	if len(args) > 1 && args[1] == headGreenGQL {
		key, line = headGreenGQL, strings.Join(args[:len(args)-1], " ")+" query=..."
	}
	h.calls = append(h.calls, line)
	if key == headGreenGQL && h.block {
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	got := h.answers[key]
	if len(got) == 0 {
		return failed(1, "gh: Not Found (HTTP 404)\n")
	}
	n := min(h.seen[key], len(got)-1)
	h.seen[key]++
	return got[n]
}

// headGreenAnswer is the query's answer at headGreenSHA with node, one check run, as its context.
func headGreenAnswer(node string) iface.GhResult {
	return answered(`{"data":{"rateLimit":{"remaining":4990,"limit":5000,"resetAt":"2026-12-08T03:00:00Z"},` +
		`"repository":{"pullRequest":{"headRefOid":"` + headGreenSHA + `","mergeable":"MERGEABLE","baseRefName":"main",` +
		`"state":"OPEN","changedFiles":3,"headRefName":"story/s"},"object":{"oid":"` + headGreenSHA + `",` +
		`"statusCheckRollup":{"contexts":{"totalCount":1,"nodes":[` + node + `]}},"checkSuites":{"totalCount":0,"nodes":[]}}}}}`)
}

// headGreenRun is check run test of the query's answer, in state status with conclusion.
func headGreenRun(status, conclusion string) string {
	return `{"__typename":"CheckRun","databaseId":1,"name":"test","status":"` + status + `","conclusion":` + conclusion +
		`,"permalink":"https://github.com/o/r/runs/1"}`
}

var (
	headGreenGQLGreen = headGreenAnswer(headGreenRun("COMPLETED", `"SUCCESS"`))
	headGreenRESTRuns = answered(`{"total_count":1,"check_runs":[{"id":1,"name":"test","status":"completed","conclusion":"success","html_url":"https://github.com/o/r/runs/1"}]}`)
	headGreenRESTSts  = answered(`{"total_count":0,"statuses":[]}`)
	headGreenNetErr   = failed(1, headGreenNet+"\n")
)

// headGreenRESTGreen is ci_green's answers on a green head, the check runs read after each of before.
func headGreenRESTGreen(before ...iface.GhResult) map[string][]iface.GhResult {
	return map[string][]iface.GhResult{headGreenRuns: append(before, headGreenRESTRuns), headGreenStatus: {headGreenRESTSts}}
}

// The stderr lines the fallbacks say, as bash said them.
const (
	headGreenSaidFailed = "swarm: merge: the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds\n"
	headGreenSaidSpent  = "swarm: merge: GitHub's GraphQL budget is nearly spent (50 of 5000 points left), so polls read by REST until it resets at 2100-01-01T00:00:00Z\n"
	headGreenKept       = "graphql 4990 5000 1796698800\n"
)

// Each case's want is bash's: head_green on o/r 1111111 main 7 3 as merge_pr runs it, then merge_pr's
// lines after it, over a gh stub serving the same answers (the PR has the harness). If the Go took a
// GraphQL network error as the verdict, dropped a fallback's stderr line, read a red head again,
// read a REST network error once, judged the expected workflows without a memo, lost the kept
// budget or left its memo, a case goes red.
func TestHeadGreenAsBashReadsIt(t *testing.T) {
	for _, c := range []struct {
		name            string
		answers         map[string][]iface.GhResult
		block           bool
		rate            string // .swarm/gh-rate before, "" for none
		refusal, stdout string
		stderr          string
		calls           []string
		rateAfter       string
		naps            int
		napFails        bool
	}{
		{name: "green by GraphQL", answers: map[string][]iface.GhResult{headGreenGQL: {headGreenGQLGreen}},
			calls: []string{headGreenCallGQL, headGreenCallMerge, headGreenCallListing}, rateAfter: headGreenKept},
		{name: "red by GraphQL, never read again",
			answers: map[string][]iface.GhResult{headGreenGQL: {headGreenAnswer(headGreenRun("COMPLETED", `"FAILURE"`))}},
			refusal: "the head 1111111 is not green: test (failure) https://github.com/o/r/runs/1",
			calls:   []string{headGreenCallGQL}, rateAfter: headGreenKept},
		{name: "pending by GraphQL", answers: map[string][]iface.GhResult{headGreenGQL: {headGreenAnswer(headGreenRun("IN_PROGRESS", "null"))}},
			refusal: "the head 1111111 is not green: test (in_progress)",
			calls:   []string{headGreenCallGQL, headGreenCallMerge, headGreenCallListing}, rateAfter: headGreenKept},
		{name: "a spent budget falls back to REST", answers: headGreenRESTGreen(), rate: "graphql 50 5000 4102444800\n",
			stderr: headGreenSaidSpent, calls: headGreenRESTCalls, rateAfter: "graphql 50 5000 4102444800\n"},
		{name: "a failed query falls back to REST", answers: headGreenRESTGreen(), stderr: headGreenSaidFailed,
			calls: append([]string{headGreenCallGQL}, headGreenRESTCalls...)},
		{name: "a cut query falls back to REST", answers: headGreenRESTGreen(), block: true,
			calls: append([]string{headGreenCallGQL}, headGreenRESTCalls...)},
		{name: "a REST network error is read again, then green", answers: headGreenRESTGreen(headGreenNetErr),
			stderr: headGreenSaidFailed, naps: 1,
			calls: []string{headGreenCallGQL, headGreenCallRuns, headGreenCallRuns, headGreenCallStatus, headGreenCallMerge, headGreenCallListing}},
		{name: "every try on the network", answers: map[string][]iface.GhResult{headGreenRuns: {headGreenNetErr}},
			refusal: "cannot tell whether the head 1111111 is green: the read failed on the network after 3 tries: error gh api --paginate " +
				headGreenRuns + ": " + headGreenNet + "; run swarm.sh merge again",
			stderr: headGreenSaidFailed, naps: 2,
			calls: []string{headGreenCallGQL, headGreenCallRuns, headGreenCallRuns, headGreenCallRuns}},
		{name: "a nap that fails ends the read, asking for another run", answers: map[string][]iface.GhResult{headGreenRuns: {headGreenNetErr}},
			napFails: true, naps: 1, stderr: headGreenSaidFailed,
			refusal: "cannot tell whether the head 1111111 is green: the read stopped between tries: no nap; run swarm.sh merge again",
			calls:   []string{headGreenCallGQL, headGreenCallRuns}},
		{name: "a green head prints its not-waited-on line", answers: map[string][]iface.GhResult{
			headGreenGQL:     {headGreenGQLGreen},
			headGreenListing: {answered(`[{"type":"file","name":"odd.yml","path":".github/workflows/odd.yml"}]`)},
			headGreenOdd:     {answered("name: odd\n")},
			headGreenActive:  {answered(`{"total_count":1,"workflows":[{"path":".github/workflows/odd.yml","state":"active"}]}`)},
			headGreenCompare: {answered(`{"files":[{"filename":"src/a.go","status":"modified"}]}`)}},
			stdout: "not waited on: .github/workflows/odd.yml (triggers not read: no on: key)\n",
			calls: []string{headGreenCallGQL, headGreenCallMerge, headGreenCallListing,
				"api -H Accept: application/vnd.github.raw " + headGreenOdd, "api --paginate " + headGreenActive, "api " + headGreenCompare},
			rateAfter: headGreenKept},
		{name: "a network error inside the GraphQL read goes to REST", answers: map[string][]iface.GhResult{
			headGreenGQL: {headGreenGQLGreen}, headGreenListing: {headGreenNetErr, failed(1, "gh: Not Found (HTTP 404)\n")},
			headGreenRuns: {headGreenRESTRuns}, headGreenStatus: {headGreenRESTSts}},
			calls: append([]string{headGreenCallGQL, headGreenCallMerge, headGreenCallListing}, headGreenRESTCalls...), rateAfter: headGreenKept},
		{name: "an HTTP error inside the GraphQL read stands", answers: map[string][]iface.GhResult{
			headGreenGQL: {headGreenGQLGreen}, headGreenListing: {failed(1, "gh: HTTP 502\n")}},
			refusal: "the head 1111111 is not green: error gh api " + headGreenListing + ": gh: HTTP 502",
			calls:   []string{headGreenCallGQL, headGreenCallMerge, headGreenCallListing}, rateAfter: headGreenKept},
		{name: "the reply's budget is kept after REST's line", answers: map[string][]iface.GhResult{headGreenGQL: {headGreenGQLGreen}},
			rate: "4000 5000 99\n", calls: []string{headGreenCallGQL, headGreenCallMerge, headGreenCallListing},
			rateAfter: "4000 5000 99\n" + headGreenKept},
	} {
		t.Run(c.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			ratePath := filepath.Join(t.TempDir(), "gh-rate")
			if c.rate != "" {
				if err := os.WriteFile(ratePath, []byte(c.rate), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			file := ghrate.File{Store: store.Files{}, Path: ratePath}
			loop := &ghrate.Loop{Name: "merge", File: file, Stderr: &stderr}
			host := &headGreenHost{answers: c.answers, block: c.block, seen: map[string]int{}}
			naps := 0
			call := HeadGreenCall{Repo: "o/r", Head: headGreenSHA, Base: "main", N: "7", Changed: "3",
				Gate:     Deps{Host: host, Store: store.Files{}, Getenv: func(string) string { return "" }, Stdout: &stdout, Stderr: &stderr},
				PollHost: host, Due: loop.GraphQLDue, Keep: file.KeepGraphQL,
				Nap: func(float64) error {
					naps++
					if c.napFails {
						return errors.New("no nap")
					}
					return nil
				},
				Wait: 50 * time.Millisecond}
			if got := HeadGreen(call); got != c.refusal {
				t.Errorf("refusal %q; want %q", got, c.refusal)
			}
			if stdout.String() != c.stdout || stderr.String() != c.stderr {
				t.Errorf("stdout %q, stderr %q; want %q, %q", stdout.String(), stderr.String(), c.stdout, c.stderr)
			}
			if !slices.Equal(host.calls, c.calls) {
				t.Errorf("gh calls\n%s\nwant\n%s", strings.Join(host.calls, "\n"), strings.Join(c.calls, "\n"))
			}
			if rate, _ := os.ReadFile(ratePath); string(rate) != c.rateAfter {
				t.Errorf(".swarm/gh-rate %q; want %q", rate, c.rateAfter)
			}
			if naps != c.naps {
				t.Errorf("%d naps between tries; want %d", naps, c.naps)
			}
			if left, _ := os.ReadDir(tmp); len(left) != 0 {
				t.Errorf("the memo's folder is left in the temp folder: %v", left)
			}
		})
	}
}
