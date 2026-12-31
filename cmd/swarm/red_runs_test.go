package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// redRunsPass is the passing PR of story s1 in the tests below.
const redRunsPass = "https://github.com/o/svc/pull/10"

// redRunsOpen is gh pr list's answer: s1's own PR, its red runs from story/s1-red and story/s1-red2,
// another story's red run, story s1-red-team's own PR, a PR the body links as a red run, one it
// links on a line that is no red run's, s1-red-team's red run, which s1's red-run rule also fits, and
// two the body links as red runs: one of story s2, still on the board, and one of a story that left it.
const redRunsOpen = `[{"number":10,"url":"https://github.com/o/svc/pull/10","headRefName":"story/s1"},
{"number":11,"url":"https://github.com/o/svc/pull/11","headRefName":"story/s1-red"},
{"number":12,"url":"https://github.com/o/svc/pull/12","headRefName":"story/s2-red"},
{"number":13,"url":"https://github.com/o/svc/pull/13","headRefName":"story/s1-red2"},
{"number":14,"url":"https://github.com/o/svc/pull/14","headRefName":"story/s1-red-team"},
{"number":15,"url":"https://github.com/o/svc/pull/15","headRefName":"proof/s1"},
{"number":16,"url":"https://github.com/o/svc/pull/16","headRefName":"story/s3"},
{"number":17,"url":"https://github.com/o/svc/pull/17","headRefName":"story/s1-red-team-red"},
{"number":18,"url":"https://github.com/o/svc/pull/18","headRefName":"story/s2-red"},
{"number":19,"url":"https://github.com/o/svc/pull/19","headRefName":"story/gone-red"},
{"number":20,"url":"https://github.com/o/svc/pull/20","headRefName":"docs/tidy"}]`

// redRunsBody is s1's PR body: it links #15 as a red run, #16 as the PR to land first, a PR 20 of
// another repo as a red run, which is not this repo's #20, itself on a red-run line, and #18 and #19.
const redRunsBody = "Merge after https://github.com/o/svc/pull/16\n\nRed run: https://github.com/o/svc/pull/15 went red as it should.\n" +
	"The red-run of https://github.com/x/other/pull/20 is another repo's.\n" +
	"This PR, https://github.com/o/svc/pull/10, is no red run.\n" +
	"Red runs: https://github.com/o/svc/pull/18 and https://github.com/o/svc/pull/19\n"

// redRunsFakeGh is a gh that answers redRunsOpen and redRunsBody, logs each close, fails the close of
// each URL in fail with stderr, and fails the list when listFails. It answers a read of a PR's checks from
// checks, by its URL, and fails the read of one checks does not hold.
type redRunsFakeGh struct {
	closed    *[]string
	fail      map[string]bool
	listFails bool
	checks    map[string]string
}

func (h redRunsFakeGh) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	switch {
	case call == "pr list --repo github.com/o/svc --state open --limit 1000 --json number,url,headRefName":
		if h.listFails {
			return iface.GhResult{Exit: 4, Stderr: []byte("\nHTTP 502: Bad Gateway\n")}
		}
		return iface.GhResult{Stdout: []byte(redRunsOpen)}
	case call == "pr view "+redRunsPass+" --json body --jq .body":
		return iface.GhResult{Stdout: []byte(redRunsBody)}
	case len(args) == 5 && args[0] == "pr" && args[1] == "checks" && args[3] == "--json" && args[4] == "name,bucket":
		if h.checks[args[2]] == "" {
			return iface.GhResult{Exit: 1, Stderr: []byte("no checks reported on the branch\n")}
		}
		return iface.GhResult{Stdout: []byte(h.checks[args[2]])}
	case len(args) == 5 && args[0] == "pr" && args[1] == "close" && args[3] == "--comment":
		if h.fail[args[2]] {
			return iface.GhResult{Exit: 1, Stderr: []byte("GraphQL: Resource not accessible by integration (closePullRequest)\n")}
		}
		*h.closed = append(*h.closed, args[2]+" | "+args[4])
		return iface.GhResult{}
	}
	return iface.GhResult{Exit: 2, Stderr: []byte("unexpected gh call " + call)}
}

// redRunsProject gives project proj a board that holds stories s1, s1-red-team and s2 of epic r.
func redRunsProject(t *testing.T, proj string) {
	t.Helper()
	stories := filepath.Join(proj, "docs", "stories")
	if err := os.MkdirAll(stories, 0o755); err != nil {
		t.Fatal(err)
	}
	for slug, epic := range map[string]string{"s1": "r", "s1-red-team": "r", "s2": "r"} {
		text := "---\nstatus: review\nepic: " + epic + "\n---\n\n# " + slug + "\n"
		if err := os.WriteFile(filepath.Join(stories, slug+".md"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// redRunsRun runs `_red-runs <flags> s1 <redRunsPass>` in project proj through host, and gives its exit
// code, stdout and stderr.
func redRunsRun(proj string, host redRunsFakeGh, flags ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: append(flags, "s1", redRunsPass), stdout: &out, stderr: &errs,
		store: store.Files{}, frame: frame{project: proj, board: filepath.Join(proj, "docs")}}
	return redRuns(c, host), out.String(), errs.String()
}

// If _red-runs stops closing a passed story's open story/<slug>-red PR (or its -red2 one, or the PR
// its body links on a red-run line), stops naming the passing PR in the comment, or closes another
// story's red run (from its branch, or linked in the body while that story is on the board), another
// story's own PR whose slug starts <slug>-red or that story's red run, the passing PR itself, a PR
// the body links on a line that is no red run's, or this repo's PR whose number matches another
// repo's red-run link, a check goes red.
func TestRedRunsClosesOnlyTheStorysRedRuns(t *testing.T) {
	proj := filepath.Join(t.TempDir(), "proj")
	redRunsProject(t, proj)
	var closed []string
	code, out, errs := redRunsRun(proj, redRunsFakeGh{closed: &closed})
	comment := "swarm-dev closed this red run: the review of s1 passed on " + redRunsPass +
		", so this PR, opened only to show a test going red, has done its job."
	want := []string{
		"https://github.com/o/svc/pull/11 | " + comment,
		"https://github.com/o/svc/pull/13 | " + comment,
		"https://github.com/o/svc/pull/15 | " + comment,
		"https://github.com/o/svc/pull/19 | " + comment,
	}
	if strings.Join(closed, "\n") != strings.Join(want, "\n") {
		t.Errorf("closed:\n%s\nwant:\n%s", strings.Join(closed, "\n"), strings.Join(want, "\n"))
	}
	wantOut := "closed: https://github.com/o/svc/pull/11 (a red run of s1)\n" +
		"closed: https://github.com/o/svc/pull/13 (a red run of s1)\n" +
		"closed: https://github.com/o/svc/pull/15 (a red run of s1)\n" +
		"closed: https://github.com/o/svc/pull/19 (a red run of s1)\n"
	if code != 0 || out != wantOut || errs != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, %q, nothing", code, out, errs, wantOut)
	}
	if _, err := os.Stat(filepath.Join(proj, redRunsDir)); !os.IsNotExist(err) {
		t.Errorf("with every red run closed, %s exists (%v); want no record", redRunsDir, err)
	}
}

// If a red run whose close fails stops being recorded under its story's epic, stops being printed
// as not closed, stops the other red runs from closing, or the kept conductor's report stops listing
// it (or a story whose red runs could not be listed) under the For the lead section, the lead never
// hears of a PR left open: this goes red.
func TestRedRunsLeftOpenReachTheReport(t *testing.T) {
	now := time.Now()
	t.Setenv("SWARM_DASH_NOW", strconv.FormatInt(now.Add(-150*time.Minute).Unix(), 10))
	f := newDriveFixture(t, map[string]string{".swarm/conduct-r.report.md": "r merged s1\n"},
		driveRow(now.Add(-3*time.Hour), "conduct", "r", "-", "ok"), driveRow(now, "tidy", "-", "-", "ok"))
	redRunsProject(t, f.proj)
	var closed []string
	red := "https://github.com/o/svc/pull/11"
	code, out, _ := redRunsRun(f.proj, redRunsFakeGh{closed: &closed, fail: map[string]bool{red: true}})
	why := "gh pr close failed (exit 1): GraphQL: Resource not accessible by integration (closePullRequest)"
	wantOut := "not closed: " + red + ": " + why + "\n" +
		"closed: https://github.com/o/svc/pull/13 (a red run of s1)\n" +
		"closed: https://github.com/o/svc/pull/15 (a red run of s1)\n" +
		"closed: https://github.com/o/svc/pull/19 (a red run of s1)\n"
	if code != redRunsLeft || out != wantOut || len(closed) != 3 {
		t.Errorf("a close that fails: code %d, stdout %q, %d closed; want %d, %q, 3 closed", code, out, len(closed), redRunsLeft, wantOut)
	}
	code, out, _ = redRunsRun(f.proj, redRunsFakeGh{closed: &closed, listFails: true})
	listWhy := "gh pr list failed (exit 4): HTTP 502: Bad Gateway"
	if want := "not closed: the red runs of s1: " + listWhy + "\n"; code != redRunsLeft || out != want || len(closed) != 3 {
		t.Errorf("a list that fails: code %d, stdout %q, %d closed; want %d, %q, still 3 closed", code, out, len(closed), redRunsLeft, want)
	}
	at := now.Add(-150 * time.Minute).UTC().Format(review.UnreviewedTimeLayout)
	record := at + "\tr\t" + red + "\tit is still open after the review passed on " + redRunsPass + ": " + why + "\n" +
		at + "\tr\t-\t" + review.RedRunsUnlisted(redRunsPass, listWhy) + "\n"
	if b, err := os.ReadFile(filepath.Join(f.proj, redRunsDir, "s1")); err != nil || string(b) != record {
		t.Errorf("the record holds %q (%v); want %q", b, err, record)
	}
	f.tick()
	kept, err := filepath.Glob(filepath.Join(f.proj, ".swarm", "drive", "reports", "r-*.md"))
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept %q (%v); want one copy", kept, err)
	}
	b, err := os.ReadFile(kept[0])
	want := "r merged s1\n\n## For the lead: red-run PRs left open\n\nswarm.sh added this section. " +
		"Once each PR below is closed, delete its story's lines from .swarm/red-runs/<slug> (the whole file once none is left), so later reports stop naming it.\n" +
		"\nEach story below passed its review, but this red run of it (a do-not-merge PR that showed a test going red) is still open. " +
		"Close it by hand with `gh pr close <url>`.\n\n" +
		"- s1: " + red + " (it is still open after the review passed on " + redRunsPass + ": " + why + "; at " + at + ")\n" +
		"\nEach story below passed its review, but its red runs could not be looked for, so none was closed. " +
		"Close its open PRs from story/<slug>-red branches, and those its PR's body links as red runs. Never close the story's own PR, which passed.\n\n" +
		"- s1: its red runs were not looked for (its review passed on " + redRunsPass + ", but its red runs could not be looked for, so none was closed: " + listWhy + "; at " + at + ")\n"
	if err != nil || string(b) != want {
		t.Errorf("the kept report holds:\n%s\n(%v); want:\n%s", b, err, want)
	}
	f.unlocked()
}

// redRunsRed, redRunsRunning and redRunsGreen are gh pr checks' answers for a PR that has gone red, one
// that failed a check while another still runs, and one with every check green.
const (
	redRunsRed     = `[{"name":"test","bucket":"fail"},{"name":"lint","bucket":"pass"},{"name":"go-checks","bucket":"fail"}]`
	redRunsRunning = `[{"name":"test","bucket":"fail"},{"name":"lint","bucket":"pending"}]`
	redRunsGreen   = `[{"name":"test","bucket":"pass"}]`
)

// If the early pass stops closing a red run that has gone red, closes one still running, all green or
// unread, closes another story's red run that has gone red, says in the comment that the PR passed or no
// longer names the failed checks and the story's PR, or records one it left open, this goes red.
func TestRedRunsEarlyClosesOnlyWhatWentRed(t *testing.T) {
	proj := filepath.Join(t.TempDir(), "proj")
	redRunsProject(t, proj)
	const pulls = "https://github.com/o/svc/pull/"
	var closed []string
	host := redRunsFakeGh{closed: &closed, checks: map[string]string{
		pulls + "11": redRunsRed, pulls + "13": redRunsRunning, pulls + "15": redRunsGreen,
		// The story's own PR, other stories' PRs and red runs, and a PR no red-run line links, all red.
		pulls + "10": redRunsRed, pulls + "12": redRunsRed, pulls + "14": redRunsRed, pulls + "16": redRunsRed,
		pulls + "17": redRunsRed, pulls + "18": redRunsRed, pulls + "20": redRunsRed}}
	code, out, errs := redRunsRun(proj, host, redRunsEarlyFlag)
	want := pulls + "11 | swarm-dev closed this red run of s1: its red was seen, so it need not run again. " +
		"Failed checks: `go-checks`, `test`. The story's PR is " + redRunsPass + ", whose review is still going on."
	if strings.Join(closed, "\n") != want {
		t.Errorf("closed:\n%s\nwant:\n%s", strings.Join(closed, "\n"), want)
	}
	wantOut := "closed: " + pulls + "11 (a red run of s1)\n" +
		"left open: " + pulls + "13: its checks have not finished\n" +
		"left open: " + pulls + "15: none of its checks failed\n" +
		"left open: " + pulls + "19: its checks could not be read: gh pr checks failed (exit 1): no checks reported on the branch\n"
	if code != 0 || out != wantOut || errs != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, %q, nothing", code, out, errs, wantOut)
	}
	redRunsNoRecord(t, proj)
}

// If a close or a list that fails in the early pass is recorded, or printed as not closed, the lead is told
// that a story passed review while it is still under review: this goes red. The pass's run has it.
func TestRedRunsEarlyLeavesAFailureToThePass(t *testing.T) {
	proj := filepath.Join(t.TempDir(), "proj")
	redRunsProject(t, proj)
	red := "https://github.com/o/svc/pull/11"
	var closed []string
	code, out, errs := redRunsRun(proj, redRunsFakeGh{closed: &closed, fail: map[string]bool{red: true},
		checks: map[string]string{red: redRunsRed}}, redRunsEarlyFlag)
	want := "left open: " + red + ": gh pr close failed (exit 1): GraphQL: Resource not accessible by integration (closePullRequest)\n"
	if code != 0 || !strings.HasPrefix(out, want) || errs != "" || len(closed) != 0 {
		t.Errorf("a close that fails: code %d, stdout %q, stderr %q, closed %q; want 0, %q first, nothing closed", code, out, errs, closed, want)
	}
	code, out, errs = redRunsRun(proj, redRunsFakeGh{closed: &closed, listFails: true}, redRunsEarlyFlag)
	want = "left open: the red runs of s1: gh pr list failed (exit 4): HTTP 502: Bad Gateway\n"
	if code != 0 || out != want || errs != "" || len(closed) != 0 {
		t.Errorf("a list that fails: code %d, stdout %q, stderr %q, closed %q; want 0, %q, nothing closed", code, out, errs, closed, want)
	}
	redRunsNoRecord(t, proj)
}

// redRunsNoRecord fails t when proj holds a record of a red run left open.
func redRunsNoRecord(t *testing.T, proj string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(proj, redRunsDir)); !os.IsNotExist(err) {
		t.Errorf("the early pass left %s (%v); want no record", redRunsDir, err)
	}
}
