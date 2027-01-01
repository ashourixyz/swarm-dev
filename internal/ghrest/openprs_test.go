package ghrest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// openprsTestFields is every field the open-PR lists ask for.
const openprsTestFields = "url,headRefName,headRefOid,isCrossRepository,mergeable,statusCheckRollup"

// openprsTestPR is one open PR: its head, and what GitHub says of it.
type openprsTestPR struct {
	n         int
	ref, head string
	login     string
	fork      bool
	mergeable any // true, false or nil
}

// openprsTestHub is GitHub's REST for o/r, its answers read by gh's own --jq filters. A head's check runs and
// statuses are those of checks, by its sha or its branch, as GitHub takes either. before runs ahead of the
// answer to each call, and may push.
type openprsTestHub struct {
	t      *testing.T
	prs    []openprsTestPR
	checks map[string][2][]map[string]any // check runs, then statuses
	before func(path string)
	fail   string // a path that fails, and with what
	why    string
	calls  []string
}

func openprsTestRun(status, conclusion string) map[string]any {
	run := map[string]any{"name": "test", "status": status, "conclusion": nil}
	if conclusion != "" {
		run["conclusion"] = conclusion
	}
	return run
}

// push moves PR n to head.
func (h *openprsTestHub) push(n int, head string) {
	i := slices.IndexFunc(h.prs, func(p openprsTestPR) bool { return p.n == n })
	h.prs[i].head = head
}

func (h *openprsTestHub) pull(p openprsTestPR) map[string]any {
	repo := "o/r"
	if p.fork {
		repo = "x/r"
	}
	return map[string]any{"number": p.n, "state": "open", "html_url": fmt.Sprint("https://github.com/o/r/pull/", p.n), "mergeable": p.mergeable,
		"user": map[string]any{"login": p.login}, "base": map[string]any{"ref": "main", "repo": map[string]any{"full_name": "o/r"}},
		"head": map[string]any{"sha": p.head, "ref": p.ref, "repo": map[string]any{"full_name": repo}}}
}

// answer is GitHub's for path, nil for no such thing. A page holds at most 100 of anything.
func (h *openprsTestHub) answer(path string) any {
	page := func(key string, all []map[string]any) any {
		return map[string]any{"total_count": len(all), key: append([]map[string]any{}, all[:min(len(all), 100)]...)}
	}
	if path == "user" {
		return map[string]any{"login": "me"}
	}
	path = strings.TrimPrefix(path, "repos/o/r/")
	if rest, ok := strings.CutPrefix(path, "pulls?state=open&per_page=100&page="); ok {
		var n int
		if _, err := fmt.Sscan(rest, &n); err != nil {
			h.t.Fatal(err)
		}
		rows := []map[string]any{}
		for _, p := range h.prs[min(len(h.prs), (n-1)*100):min(len(h.prs), n*100)] {
			row := h.pull(p)
			delete(row, "mergeable") // as GitHub's list leaves it out
			rows = append(rows, row)
		}
		return rows
	}
	for _, p := range h.prs {
		if path == fmt.Sprint("pulls/", p.n) {
			return h.pull(p)
		}
	}
	commit, _ := strings.CutPrefix(path, "commits/")
	for _, p := range h.prs {
		if ref, ok := strings.CutPrefix(commit, p.ref+"/"); ok { // a branch names its head
			commit = p.head + "/" + ref
		}
	}
	sha, what, _ := strings.Cut(commit, "/")
	switch what {
	case "check-runs?per_page=100":
		return page("check_runs", h.checks[sha][0])
	case "status?per_page=100":
		return page("statuses", h.checks[sha][1])
	}
	return nil
}

func (h *openprsTestHub) Run(_ context.Context, args ...string) iface.GhResult {
	h.t.Helper()
	h.calls = append(h.calls, strings.Join(args[:2], " "))
	if len(args) != 4 || args[0] != "api" || args[2] != "--jq" {
		h.t.Errorf("gh %q is not gh api <path> --jq <filter>, which the shim makes conditional", args)
		return iface.GhResult{Exit: 1}
	}
	if h.before != nil {
		h.before(args[1])
	}
	if h.fail != "" && strings.Contains(args[1], h.fail) {
		return iface.GhResult{Exit: 1, Stderr: []byte(h.why)}
	}
	doc := h.answer(args[1])
	if doc == nil {
		return iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")}
	}
	in, err := json.Marshal(doc)
	if err != nil {
		h.t.Fatal(err)
	}
	cmd := exec.Command("jq", "-rc", args[3])
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		return iface.GhResult{Exit: 1, Stderr: []byte("jq: " + err.Error() + "\n")}
	}
	return iface.GhResult{Stdout: out}
}

func openprsTestNew(t *testing.T, prs ...openprsTestPR) *openprsTestHub {
	red, green := openprsTestRun("completed", "failure"), openprsTestRun("completed", "success")
	return &openprsTestHub{t: t, prs: prs, checks: map[string][2][]map[string]any{"green": {{green}}, "red": {{red}}}}
}

// openprsTestList runs o's List over h and gives its rows.
func openprsTestList(t *testing.T, h *openprsTestHub, o OpenPRs) ([]map[string]any, iface.GhResult) {
	t.Helper()
	o.Host, o.Repo = h, "o/r"
	res := o.List(context.Background())
	var rows []map[string]any
	if res.Exit == 0 {
		if err := json.Unmarshal(res.Stdout, &rows); err != nil {
			t.Fatalf("List printed %q: %v", res.Stdout, err)
		}
	}
	return rows, res
}

// If List lost a status, a null conclusion or mergeable, or a fork, asked about a PR the prefix leaves out,
// or asked for more than Fields names, its rows would not be gh pr list's, or would cost calls nobody reads.
func TestOpenPRsReadsWhatIsAsked(t *testing.T) {
	h := openprsTestNew(t, openprsTestPR{n: 7, ref: "story/a", head: "green", mergeable: true},
		openprsTestPR{n: 6, ref: "story/f", head: "both", fork: true}, openprsTestPR{n: 5, ref: "fix/x", head: "red", mergeable: true},
		openprsTestPR{n: 4, ref: "story/c", head: "none", mergeable: false})
	h.checks["both"] = [2][]map[string]any{{openprsTestRun("in_progress", "")}, {{"context": "ci", "state": "failure"}}}
	rows, res := openprsTestList(t, h, OpenPRs{Fields: openprsTestFields, Prefix: "story/"})
	row := func(n int, ref, head, mergeable string, fork bool, checks ...any) map[string]any {
		return map[string]any{"url": fmt.Sprint("https://github.com/o/r/pull/", n), "headRefName": ref, "headRefOid": head, "isCrossRepository": fork,
			"mergeable": mergeable, "statusCheckRollup": append([]any{}, checks...)}
	}
	want := []map[string]any{
		row(7, "story/a", "green", "MERGEABLE", false, map[string]any{"__typename": "CheckRun", "name": "test", "status": "COMPLETED", "conclusion": "SUCCESS"}),
		row(6, "story/f", "both", "UNKNOWN", true, map[string]any{"__typename": "CheckRun", "name": "test", "status": "IN_PROGRESS", "conclusion": ""},
			map[string]any{"__typename": "StatusContext", "context": "ci", "state": "FAILURE"}),
		row(4, "story/c", "none", "CONFLICTING", false),
	}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Errorf("exit %d, %q; rows\n%v\nwant\n%v", res.Exit, res.Stderr, rows, want)
	}
	if len(h.calls) != 1+3*3 {
		t.Errorf("the calls are %q; want the list and three for each story PR", h.calls)
	}
	h.calls = nil
	if rows, _ := openprsTestList(t, h, OpenPRs{Fields: "url,headRefName"}); len(rows) != 4 || len(h.calls) != 1 {
		t.Errorf("a list of fields each row has gave %d rows by %q; want 4 by the one page", len(rows), h.calls)
	}
}

// A head's 101st check may be the red one, so a list that kept the first 100 would call the head green.
func TestOpenPRsFailsPastAPageOfChecks(t *testing.T) {
	for i, what := range []string{"check-runs", "status"} {
		h := openprsTestNew(t, openprsTestPR{n: 7, ref: "story/a", head: "many", mergeable: true})
		all := slices.Repeat([]map[string]any{openprsTestRun("completed", "success")}, 101)
		if i == 1 {
			all = slices.Repeat([]map[string]any{{"context": "ci", "state": "success"}}, 101)
		}
		checks := h.checks["green"]
		checks[i] = all
		h.checks["many"] = checks
		if rows, res := openprsTestList(t, h, OpenPRs{Fields: openprsTestFields}); res.Exit == 0 || !strings.Contains(string(res.Stderr), "/commits/many/"+what) {
			t.Errorf("101 of %s gave exit %d, rows %v, stderr %q; want a failure that names the read", what, res.Exit, rows, res.Stderr)
		}
		checks[i] = all[:100]
		h.checks["many"] = checks
		if rows, res := openprsTestList(t, h, OpenPRs{Fields: openprsTestFields}); res.Exit != 0 || len(rows) != 1 {
			t.Errorf("100 of %s gave exit %d, %q; want the PR", what, res.Exit, res.Stderr)
		}
	}
}

// A story's PR past the first page would read as no PR at all, and so would every PR of a page that failed.
func TestOpenPRsReadsEveryPage(t *testing.T) {
	prs := make([]openprsTestPR, 101)
	for i := range prs {
		prs[i] = openprsTestPR{n: 200 - i, ref: fmt.Sprint("fix/", i), head: "green", login: "other"}
	}
	prs[100] = openprsTestPR{n: 1, ref: "story/a", head: "green", login: "me"}
	h := openprsTestNew(t, prs...)
	for name, o := range map[string]OpenPRs{"by prefix": {Prefix: "story/"}, "by author": {Mine: true}} {
		o.Fields = "url"
		if rows, res := openprsTestList(t, h, o); len(rows) != 1 || rows[0]["url"] != "https://github.com/o/r/pull/1" {
			t.Errorf("%s: exit %d, %q, rows %v; want PR 1, on page two", name, res.Exit, res.Stderr, rows)
		}
	}
	h.fail, h.why = "page=2", "gh: HTTP 502\n"
	if rows, res := openprsTestList(t, h, OpenPRs{Fields: "url"}); res.Exit != 1 || string(res.Stderr) != h.why || len(res.Stdout) != 0 {
		t.Errorf("page two failed: exit %d, stderr %q, %d rows; want gh's own failure and no row", res.Exit, res.Stderr, len(rows))
	}
	// A PR opened between two pages moves the first page's last row onto the second.
	h.fail, h.before = "", func(path string) {
		if strings.HasSuffix(path, "page=2") {
			h.prs = append([]openprsTestPR{{n: 201, ref: "fix/new", head: "green"}}, h.prs...)
		}
	}
	if rows, _ := openprsTestList(t, h, OpenPRs{Fields: "url"}); len(rows) != 101 {
		t.Errorf("a PR opened between the pages: %d rows, want each of the first 101 PRs once", len(rows))
	}
}

// gh counts its --limit over the user's own PRs, so for those a list cut at 1,000 PRs may have lost one.
func TestOpenPRsEndsAtGhsLimit(t *testing.T) {
	h := openprsTestNew(t, slices.Repeat([]openprsTestPR{{ref: "fix/x", login: "me"}}, 1001)...)
	for i := range h.prs {
		h.prs[i].n = i + 1
	}
	if rows, res := openprsTestList(t, h, OpenPRs{Fields: "url"}); len(rows) != 1000 {
		t.Errorf("1001 open PRs: exit %d, %d rows; want gh's 1000", res.Exit, len(rows))
	}
	if _, res := openprsTestList(t, h, OpenPRs{Fields: "url", Mine: true}); res.Exit == 0 {
		t.Error("the user's own of 1001 open PRs gave a list, which may lack one; want a failure")
	}
}

// A push between two of a PR's calls must not give a row one commit's head and another's checks or
// mergeable state, for a red head would then merge as green. Each case pushes just ahead of one read.
func TestOpenPRsRowIsOneCommits(t *testing.T) {
	conclusion := map[string]string{"green": "SUCCESS", "red": "FAILURE"}
	for _, c := range []struct{ from, to, ahead, want string }{
		{"red", "green", "pulls/7", "green"}, {"green", "red", "pulls/7", "red"},
		{"red", "green", "/check-runs", "red"}, {"green", "red", "/check-runs", "green"},
	} {
		h := openprsTestNew(t, openprsTestPR{n: 7, ref: "story/a", head: c.from, mergeable: true})
		h.before = func(path string) {
			if strings.Contains(path, c.ahead) {
				h.push(7, c.to)
			}
		}
		rows, res := openprsTestList(t, h, OpenPRs{Fields: openprsTestFields})
		if len(rows) != 1 || rows[0]["headRefOid"] != c.want || rows[0]["statusCheckRollup"].([]any)[0].(map[string]any)["conclusion"] != conclusion[c.want] {
			t.Errorf("%s to %s ahead of %s: exit %d, %q, rows %v; want %s with its own checks", c.from, c.to, c.ahead, res.Exit, res.Stderr, rows, c.want)
		}
	}
	h, n := openprsTestNew(t, openprsTestPR{n: 7, ref: "story/a", head: "red", mergeable: true}), 0
	h.before = func(path string) {
		if strings.Contains(path, "pulls/7") {
			n++
			h.push(7, fmt.Sprint("h", n))
		}
	}
	if rows, res := openprsTestList(t, h, OpenPRs{Fields: openprsTestFields}); res.Exit == 0 || n != 2 {
		t.Errorf("a head that moved at each of %d reads gave exit %d, rows %v; want a failure after the second", n, res.Exit, rows)
	}
}

// Mergeable answers for the head it was asked about alone.
func TestOpenPRsMergeable(t *testing.T) {
	h := openprsTestNew(t, openprsTestPR{n: 7, head: "a", mergeable: true}, openprsTestPR{n: 8, head: "a", mergeable: false}, openprsTestPR{n: 9, head: "a"})
	for _, c := range []struct {
		n    int
		head string
		want string
	}{{7, "a", "MERGEABLE"}, {8, "a", "CONFLICTING"}, {9, "a", "UNKNOWN"}, {7, "old", ""}} {
		if got, res := (OpenPRs{Host: h, Repo: "o/r"}).Mergeable(context.Background(), c.n, c.head); got != c.want || res.Exit != 0 {
			t.Errorf("#%d at %s is %q, exit %d, %q; want %q", c.n, c.head, got, res.Exit, res.Stderr, c.want)
		}
	}
	if got, res := (OpenPRs{Host: h, Repo: "o/r"}).Mergeable(context.Background(), 1, "a"); got != "" || res.Exit == 0 {
		t.Errorf("a PR gh cannot read is %q, exit %d; want the failure", got, res.Exit)
	}
}

// ListOr leaves GraphQL for REST when told to or when the hourly limit refused it, and for no other failure:
// a secondary limit asks for fewer calls, and REST's form makes more.
func TestOpenPRsListOr(t *testing.T) {
	failed := func(stderr string) iface.GhResult { return iface.GhResult{Exit: 1, Stderr: []byte(stderr)} }
	for name, c := range map[string]struct {
		rest bool
		res  iface.GhResult
		want bool
	}{
		"GraphQL answers":      {false, iface.GhResult{Stdout: []byte("[]"), Stderr: []byte("rate limit")}, false},
		"the rule says REST":   {true, iface.GhResult{}, true},
		"GraphQL is spent":     {false, failed("GraphQL: API rate limit already exceeded for user ID 1.\n"), true},
		"a secondary limit":    {false, failed("You have exceeded a secondary rate limit.\n"), false},
		"another failure":      {false, failed("gh: HTTP 502\n"), false},
		"gh could not start":   {false, iface.GhResult{Exit: -1, NoStart: errors.New("no gh")}, false},
		"cut before it was up": {false, iface.GhResult{Exit: -1, CutShort: true}, false},
	} {
		asked := false
		o := OpenPRs{Host: openprsTestNew(t, openprsTestPR{n: 7, ref: "a", head: "green"}), Repo: "o/r", Fields: "url"}
		got, byREST := o.ListOr(context.Background(), c.rest, func() iface.GhResult { asked = true; return c.res })
		if byREST != c.want || asked == c.rest || strings.Contains(string(got.Stdout), "/pull/7") != c.want {
			t.Errorf("%s: by REST %v, GraphQL asked %v, answer %q; want by REST %v", name, byREST, asked, got.Stdout, c.want)
		}
	}
}

// openprsTestSlow is a gh that answers nothing before its context ends.
type openprsTestSlow struct{}

func (openprsTestSlow) Run(ctx context.Context, _ ...string) iface.GhResult {
	<-ctx.Done()
	return iface.GhResult{Exit: -1, CutShort: true}
}

// openprsTestNoLogin answers every call with an object that has no login.
type openprsTestNoLogin struct{}

func (openprsTestNoLogin) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Stdout: []byte(`{"Login":null}`)}
}

// A call that hangs is cut at Bound, and the list says it was cut; a repo that is not github.com's is no list.
// With no login no PR is the user's own, so that list would read as empty: it fails.
func TestOpenPRsFailures(t *testing.T) {
	if res := (OpenPRs{Host: openprsTestNoLogin{}, Repo: "o/r", Fields: "url", Mine: true}).List(context.Background()); !strings.Contains(string(res.Stderr), "names no login") {
		t.Errorf("a user with no login gave %+v, want a failure that says so", res)
	}
	if res := (OpenPRs{Host: openprsTestSlow{}, Repo: "o/r", Fields: "url", Bound: time.Millisecond}).List(context.Background()); !res.CutShort {
		t.Errorf("a hung read gave %+v, want it cut short", res)
	}
	for _, o := range []OpenPRs{{Repo: "https://ghe.io/o/r", Fields: "url"}, {Repo: "", Fields: "url"}, {Repo: "o/r", Fields: "reviews"}} {
		if res := o.List(context.Background()); res.Exit == 0 || len(res.Stderr) == 0 {
			t.Errorf("%+v gave %+v, want a failure that says why", o, res)
		}
	}
}
