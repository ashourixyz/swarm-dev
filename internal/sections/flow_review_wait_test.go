package sections

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/reviewwait"
)

// The releases the test's events.tsv lines are logged by: one that logs pane closes, one before.
const (
	flowReviewWaitTestNew = "0.47.3"
	flowReviewWaitTestOld = "0.29.0"
	flowReviewWaitTestDay = "2026-12-01"
	flowReviewWaitTestURL = "https://github.com/o/r/pull/"
)

// flowReviewWaitTestT0 is the start of every build in the test's rows.
var flowReviewWaitTestT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// flowReviewWaitTestLine is an events.tsv line m minutes after T0, logged by release ver.
func flowReviewWaitTestLine(m int, cmd, target, outcome, ver string) string {
	at := flowReviewWaitTestT0.Add(time.Duration(m) * time.Minute).Format(time.RFC3339)
	return fmt.Sprintf("%s\t%s\t%s\tw1:p1\t%s ~~ version=%s", at, cmd, target, outcome, ver)
}

// flowReviewWaitTestRows is outcomes' rows for the test, under a header of the columns the section
// reads. Each build starts at T0; a row is slug epic pr started-offset review_wait_min spans
// main_merges, with pr the PR's number.
func flowReviewWaitTestRows(rows ...[]string) string {
	cols := "date\tslug\tepic\tpr\tstarted\tbuilding_min\tci_min\treview_wait_min\tfixing_min\tmerge_wait_min" +
		"\theld_min\tready_wait_min\tgreen_to_review_min\treview_wait_spans\tmain_merges\tmerged_at"
	out := []string{cols}
	for _, r := range rows {
		off, _ := strconv.Atoi(r[3])
		start := flowReviewWaitTestT0.Add(time.Duration(off) * time.Minute).Format(time.RFC3339)
		merged := flowReviewWaitTestT0.Add(5 * time.Hour).Format(time.RFC3339)
		out = append(out, strings.Join([]string{flowReviewWaitTestDay, r[0], r[1], flowReviewWaitTestURL + r[2], start,
			"1", "1", r[4], "0", "0", "", "", "", r[5], r[6], merged}, "\t"))
	}
	return strings.Join(out, "\n") + "\n"
}

// flowReviewWaitTestHost answers gh from a table of its arguments joined by spaces, and logs each
// call. A call the table lacks fails as gh does when it cannot read the PR.
type flowReviewWaitTestHost struct {
	answers map[string]string
	calls   []string
}

func (h *flowReviewWaitTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls = append(h.calls, call)
	if a, ok := h.answers[call]; ok {
		return iface.GhResult{Stdout: []byte(a)}
	}
	return iface.GhResult{Stderr: []byte("HTTP 404: Not Found\n"), Exit: 1}
}

// flowReviewWaitTestPull is gh's answer for merged PR n, and flowReviewWaitTestCommits its commits:
// one plain commit and one merge of main, made at minute m after T0.
func flowReviewWaitTestPull(h *flowReviewWaitTestHost, n, slug string, m int) {
	h.answers["api repos/o/r/pulls/"+n] = `{"state": "closed", "merged_at": "2026-12-01T15:00:00Z", "updated_at": "2026-12-01T15:00:00Z", ` +
		`"head": {"ref": "story/` + slug + `"}, "base": {"ref": "main"}}`
	at := flowReviewWaitTestT0.Add(time.Duration(m) * time.Minute).Format(time.RFC3339)
	h.answers["api --paginate --slurp repos/o/r/pulls/"+n+"/commits?per_page=100"] = `[[` +
		`{"sha": "` + strings.Repeat("a", 40) + `", "commit": {"message": "c", "committer": {"date": "2026-12-01T09:00:00Z"}}}, ` +
		`{"sha": "` + strings.Repeat("b", 40) + `", "commit": {"message": "Merge branch 'main' into story/` + slug + `\n\nbody", ` +
		`"committer": {"name": "x", "date": "` + at + `"}}}]]`
}

// flowReviewWaitTestRun runs the section over rows and events, with gh's cache under cache, and gives
// its stdout and exit code. epic is --epic's value, or "".
func flowReviewWaitTestRun(t *testing.T, host iface.CodeHost, root, rows, events, epic string) (string, int) {
	t.Helper()
	t.Setenv("SWARM_GH_CACHE", filepath.Join(root, "gh-cache"))
	t.Setenv("SWARM_GH_FRESH", "")
	path := filepath.Join(root, "events.tsv")
	if err := os.WriteFile(path, []byte(events), 0o600); err != nil {
		t.Fatal(err)
	}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[2], args[4] = flowReviewWaitTestDay, flowReviewWaitTestDay, epic, path
	env := map[string]string{envRows: rows}
	var out, errOut bytes.Buffer
	code := flowReviewWait(Input{Name: flowReviewWaitName, Args: args, Getenv: func(k string) string { return env[k] },
		Stdout: &out, Stderr: &errOut, Host: host, Store: store.Files{}})
	if errOut.Len() > 0 {
		t.Errorf("stderr: %q", errOut.String())
	}
	return out.String(), code
}

// flowReviewWaitTestScene is the main test's rows and events: five PRs in three epics, one of them
// built twice.
//   - alpha #1 (e1): a round 40 to 70 inside review wait 30 to 90; the rest is the wait for a round.
//     Its retry, a later build on the same PR, has minutes of its own that must not count.
//   - beta #2 (e1): stacked on parent-x until 50, then a round 60 to 70 cut by its pane's close, so
//     stopped to the end of review wait at 80.
//   - gamma #3 (e2): a round 10 to 20, a merge of main at 30 to the next start at 45, then quiet.
//   - delta #4 (e2): a merge of main gh cannot give, and a round that never ends: unread.
//   - eps #5 (e3): logged by a release before pane closes were: a round, then quiet as not logged.
func flowReviewWaitTestScene() (string, string) {
	n, o := flowReviewWaitTestNew, flowReviewWaitTestOld
	rows := flowReviewWaitTestRows(
		[]string{"alpha", "e1", "1", "0", "60", "30-90", "0"},
		[]string{"alpha", "e1", "1", "200", "999", "0-999", "0"},
		[]string{"beta", "e1", "2", "0", "60", "20-80", "0"},
		[]string{"gamma", "e2", "3", "0", "40", "10-50", "1"},
		[]string{"delta", "e2", "4", "0", "30", "0-30", "1"},
		[]string{"eps", "e3", "5", "0", "30", "5-35", "0"},
	)
	events := strings.Join([]string{
		flowReviewWaitTestLine(0, "stacked", "beta", "ok (on parent-x)", n),
		flowReviewWaitTestLine(0, "review-agent", "delta", "ok", n),
		flowReviewWaitTestLine(5, "review-agent", "eps", "ok", o),
		flowReviewWaitTestLine(10, "review-agent", "gamma", "ok", n),
		flowReviewWaitTestLine(15, "review-finished", "eps", "ok", o),
		flowReviewWaitTestLine(20, "review-agent", "eps", "ok", o),
		flowReviewWaitTestLine(20, "tell:findings", "gamma", "ok", n),
		flowReviewWaitTestLine(40, "review-agent", "alpha", "ok", n),
		flowReviewWaitTestLine(45, "review-agent", "gamma", "ok", n),
		flowReviewWaitTestLine(50, "merge", "parent-x", "ok", n),
		flowReviewWaitTestLine(60, "review-agent", "beta", "ok", n),
		flowReviewWaitTestLine(70, "pane-closed", "review-beta", "ok ~~ pane=w1:p2 slug=beta role=review", n),
		flowReviewWaitTestLine(70, "review-finished", "alpha", "ok", n),
		flowReviewWaitTestLine(90, "review", "alpha", "ok ("+flowReviewWaitTestURL+"1)", n),
	}, "\n") + "\n"
	return rows, events
}

// flowReviewWaitTestMinutes is a cell's minutes: n from n/<share>%, and 0 from the words a zero says.
func flowReviewWaitTestMinutes(t *testing.T, cell string) int {
	t.Helper()
	if slices.Contains([]string{flowReviewWaitNoneLogged, flowReviewWaitNotMeasured, flowReviewWaitNone}, cell) {
		return 0
	}
	n, err := strconv.Atoi(strings.SplitN(cell, "/", 2)[0])
	if err != nil {
		t.Fatalf("cell %q is neither minutes nor a zero's words", cell)
	}
	return n
}

// If a part or remainder were left out of a row's cells or its sum (a column dropped, a cause's
// minutes sent nowhere), the row's cells would not sum to its review_wait_min and this goes red. If
// the all row counted a retried PR twice, or another population than time_in_state's, its total would
// not be the 220 minutes of the five PRs' first builds, which time_in_state's own read sums too.
func TestFlowReviewWaitRowsSumToReviewWait(t *testing.T) {
	h := &flowReviewWaitTestHost{answers: map[string]string{}}
	flowReviewWaitTestPull(h, "3", "gamma", 30)
	rows, events := flowReviewWaitTestScene()
	out, code := flowReviewWaitTestRun(t, h, t.TempDir(), rows, events, "")
	if code != 0 {
		t.Fatalf("exit %d, stdout:\n%s", code, out)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	header := strings.Split(lines[0], "\t")
	if want := 3 + len(flowReviewWaitParts) + len(flowReviewWaitRests); len(header) != want {
		t.Fatalf("header %q has %d columns, want %d", lines[0], len(header), want)
	}
	var names []string
	for _, l := range lines[1 : len(lines)-1] {
		cells := strings.Split(l, "\t")
		names = append(names, cells[0])
		total, _ := strconv.Atoi(cells[2])
		sum := 0
		for _, c := range cells[3:] {
			sum += flowReviewWaitTestMinutes(t, c)
		}
		if sum != total {
			t.Errorf("row %q: its parts and remainders sum to %d, want its review_wait_min %d", l, sum, total)
		}
	}
	if want := []string{"e1", "e2", "e3", "all"}; !slices.Equal(names, want) {
		t.Fatalf("rows %v, want %v", names, want)
	}
	pop := flowTimeInStateReport{since: flowReviewWaitTestDay, until: flowReviewWaitTestDay}
	if err := pop.read(readRows(rows)); err != nil {
		t.Fatal(err)
	}
	tis := 0
	for _, r := range pop.window {
		n, _ := r.num(flowTimeInStateReview)
		tis += n
	}
	all := strings.Split(lines[len(lines)-2], "\t")
	if all[2] != "220" || all[2] != strconv.Itoa(tis) {
		t.Errorf("all row's review_wait_min %s; want 220, time_in_state's review wait over the same rows %d", all[2], tis)
	}
	want := strings.Join([]string{
		"e1\t2\t120\t30/25%\tnone logged\t10/8%\t40/33%\tnone\tnone\tnone\t40/33%",
		"e2\t2\t70\tnone logged\t15/21%\tnone logged\t10/14%\t5/7%\tnone\t30/43%\t10/14%",
		"e3\t1\t30\tnone logged\tnone logged\tnot measured\t10/33%\tnone\t15/50%\tnone\t5/17%",
		"all\t5\t220\t30/14%\t15/7%\t10/5%\t60/27%\t5/2%\t15/7%\t30/14%\t55/25%",
		"largest part: rounds, 60 of 220 minutes of review wait (27%)",
	}, "\n")
	if got := strings.Join(lines[1:], "\n"); got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}

// If a minute two causes cover went to the cause later in the order, gamma's round (10 to 20) and
// beta's stop would lose minutes to the merge-in and the round they overlap, and this goes red. The
// order itself is pinned: stopped, rounds, stacked, merges, quiet.
func TestFlowReviewWaitOverlapGoesToTheFirstCause(t *testing.T) {
	want := []reviewwait.Cause{reviewwait.Stopped, reviewwait.Rounds, reviewwait.Stacked, reviewwait.Merges, reviewwait.Quiet}
	if got := reviewwait.Order(); !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
	// A round from 0 to 20 with a merge of main at 5 that runs to the next start at 30: minutes 5 to
	// 20 are both rounds and merges, and go to rounds; a stacked line from 0 to a parent's merge at 25
	// covers all of them too, and loses each to the cause before it.
	h := &flowReviewWaitTestHost{answers: map[string]string{}}
	flowReviewWaitTestPull(h, "7", "zeta", 5)
	n := flowReviewWaitTestNew
	rows := flowReviewWaitTestRows([]string{"zeta", "e1", "7", "0", "40", "0-40", "1"})
	events := strings.Join([]string{
		flowReviewWaitTestLine(0, "stacked", "zeta", "ok (on parent-y)", n),
		flowReviewWaitTestLine(0, "review-agent", "zeta", "ok", n),
		flowReviewWaitTestLine(15, "tell:nudge", "review-zeta", "ok", n),
		flowReviewWaitTestLine(20, "review-finished", "zeta", "ok", n),
		flowReviewWaitTestLine(25, "merge", "parent-y", "ok", n),
		flowReviewWaitTestLine(30, "review-agent", "zeta", "ok", n),
		flowReviewWaitTestLine(40, "review", "zeta", "ok", n),
	}, "\n") + "\n"
	out, _ := flowReviewWaitTestRun(t, h, t.TempDir(), rows, events, "e1")
	// rounds 0-15, stopped 15-20 (the nudge, first in the order, over the round and the merge-in),
	// stacked 20-25 (over the merge-in), merges 25-30, and quiet 30-40: a start the hand-off ends
	// with no round end.
	wantRow := "e1\t1\t40\t5/12%\t5/12%\t5/12%\t15/38%\t10/25%\tnone\tnone\tnone"
	if got := strings.Split(out, "\n")[1]; got != wantRow {
		t.Errorf("row %q, want %q", got, wantRow)
	}
}

// If the last line named a part with fewer minutes, or broke a tie other than in column order
// (stacked, merges, stopped, rounds), this goes red. With no part's minute it says so, not "0".
func TestFlowReviewWaitLargestPart(t *testing.T) {
	if want := []string{"stacked", "merges", "stopped", "rounds"}; !slices.Equal(flowReviewWaitParts, want) {
		t.Fatalf("parts %v, want %v", flowReviewWaitParts, want)
	}
	for _, c := range []struct {
		mins map[string]int
		want string
	}{
		{map[string]int{"rounds": 30, "stopped": 20, "other": 50}, "largest part: rounds, 30 of 100 minutes of review wait (30%)"},
		{map[string]int{"rounds": 20, "stopped": 20, "merges": 10, "other": 50}, "largest part: stopped, 20 of 100 minutes of review wait (20%)"},
		{map[string]int{"rounds": 25, "merges": 25, "stacked": 25, "other": 25}, "largest part: stacked, 25 of 100 minutes of review wait (25%)"},
		{map[string]int{"rounds": 25, "merges": 25, "other": 50}, "largest part: merges, 25 of 100 minutes of review wait (25%)"},
		{map[string]int{"other": 100}, flowReviewWaitNoPart},
	} {
		tally := flowReviewWaitTally{total: 100, mins: c.mins}
		if got := tally.largest(); got != c.want {
			t.Errorf("%v: %q, want %q", c.mins, got, c.want)
		}
	}
}

// If a zero printed as 0, or stopped showed none logged over PRs that are all from before v0.30.1
// (when a stopped agent cannot be told from a quiet one), this goes red. A window with one PR from
// v0.30.1 on shows stopped's zero as none logged, and its quiet minutes as quiet, not not_logged.
func TestFlowReviewWaitZerosSayWhatTheyMean(t *testing.T) {
	for _, c := range []struct {
		ver, want string
	}{
		{flowReviewWaitTestOld, "all\t1\t20\tnone logged\tnone logged\tnot measured\tnone logged\tnone\t10/50%\tnone\t10/50%"},
		{flowReviewWaitTestNew, "all\t1\t20\tnone logged\tnone logged\tnone logged\tnone logged\t10/50%\tnone\tnone\t10/50%"},
	} {
		rows := flowReviewWaitTestRows([]string{"eta", "e1", "8", "0", "20", "0-20", "0"})
		events := strings.Join([]string{
			flowReviewWaitTestLine(10, "review-agent", "eta", "ok", c.ver),
			flowReviewWaitTestLine(20, "review", "eta", "ok", c.ver),
		}, "\n") + "\n"
		out, _ := flowReviewWaitTestRun(t, &flowReviewWaitTestHost{}, t.TempDir(), rows, events, "")
		lines := strings.Split(out, "\n")
		if got := lines[2]; got != c.want {
			t.Errorf("release %s: all row %q, want %q", c.ver, got, c.want)
		}
	}
	// A share of some minutes that rounds to 0% would read as none: if it printed 0%, this goes red.
	small := flowReviewWaitTally{prs: 1, total: 1000, logged: true, mins: map[string]int{"rounds": 1, "other": 999}}
	if got, want := small.line("all"), "all\t1\t1000\tnone logged\tnone logged\tnone logged\t1/<1%\tnone\tnone\tnone\t999/100%"; got != want {
		t.Errorf("a share under half a percent: %q, want %q", got, want)
	}
	empty := flowReviewWaitTally{mins: map[string]int{}}.line("all")
	if want := "all\t0\t0\tnone logged\tnone logged\tnot measured\tnone logged\tnone\tnone\tnone\tnone"; empty != want {
		t.Errorf("a row with no PR: %q, want %q", empty, want)
	}
}

// If a PR from before v0.30.1 whose merge-ins gh cannot give put its quiet minutes in not_logged, the
// failed read would not show in its row, and this goes red: all its minutes are merge-ins unread.
func TestFlowReviewWaitUnreadOutranksNotLogged(t *testing.T) {
	rows := flowReviewWaitTestRows([]string{"theta", "e1", "8", "0", "20", "0-20", "1"})
	events := strings.Join([]string{
		flowReviewWaitTestLine(10, "review-agent", "theta", "ok", flowReviewWaitTestOld),
		flowReviewWaitTestLine(20, "review", "theta", "ok", flowReviewWaitTestOld),
	}, "\n") + "\n"
	out, _ := flowReviewWaitTestRun(t, &flowReviewWaitTestHost{}, t.TempDir(), rows, events, "")
	want := "all\t1\t20\tnone logged\tnone logged\tnot measured\tnone logged\tnone\tnone\t20/100%\tnone"
	if got := strings.Split(out, "\n")[2]; got != want {
		t.Errorf("all row %q, want %q", got, want)
	}
}

// If the section read a PR's merge-ins from gh while ghcache holds them, the warm run's gh log would
// not be empty, and this goes red. If a PR whose commits gh cannot give showed its minutes as quiet or
// other, the cold run's row goes red: they are merge-ins unread.
func TestFlowReviewWaitWarmCacheCallsNoGH(t *testing.T) {
	h := &flowReviewWaitTestHost{answers: map[string]string{}}
	flowReviewWaitTestPull(h, "3", "gamma", 30)
	rows, events := flowReviewWaitTestScene()
	root := t.TempDir()
	cold, _ := flowReviewWaitTestRun(t, h, root, rows, events, "e2")
	wantCalls := []string{
		"api repos/o/r/pulls/3", "api --paginate --slurp repos/o/r/pulls/3/commits?per_page=100", "api repos/o/r/pulls/4",
	}
	if !slices.Equal(h.calls, wantCalls) {
		t.Errorf("cold run's gh calls %q, want %q", h.calls, wantCalls)
	}
	if want := "e2\t2\t70\tnone logged\t15/21%\tnone logged\t10/14%\t5/7%\tnone\t30/43%\t10/14%"; strings.Split(cold, "\n")[1] != want {
		t.Errorf("cold run's row %q, want %q (delta's 30 minutes unread)", strings.Split(cold, "\n")[1], want)
	}
	flowReviewWaitTestPull(h, "4", "delta", 20)
	_, _ = flowReviewWaitTestRun(t, h, root, rows, events, "e2")
	h.calls = nil
	warm, _ := flowReviewWaitTestRun(t, h, root, rows, events, "e2")
	if len(h.calls) != 0 {
		t.Errorf("with every PR's commits cached, the section called gh: %q", h.calls)
	}
	if want := "e2\t2\t70\tnone logged\t25/36%\tnone logged\t10/14%\t25/36%\tnone\tnone\t10/14%"; strings.Split(warm, "\n")[1] != want {
		t.Errorf("warm run's row %q, want %q", strings.Split(warm, "\n")[1], want)
	}
}

// If keepCommits dropped the committer date again, a fresh read of a merged PR's commits (a cache
// miss) would give no merge-in time, and the fresh case goes red. A record cached before the date was
// kept has none: if it read as a merge-in at the zero time, or as no merge-in at all, in place of
// unknown, the old case goes red.
func TestFlowReviewWaitReadsMergeInTimesThroughGHCache(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SWARM_GH_CACHE", root)
	t.Setenv("SWARM_GH_FRESH", "")
	h := &flowReviewWaitTestHost{answers: map[string]string{}}
	flowReviewWaitTestPull(h, "3", "gamma", 30)
	r := flowReviewWaitRun{gh: &report.GH{Host: h, Store: store.Files{}}, cache: ghcache.Cache{Store: store.Files{}}}
	got, ok := r.mergeIns(flowReviewWaitTestURL+"3", 1)
	if want := flowReviewWaitTestT0.Add(30 * time.Minute); !ok || len(got) != 1 || !got[0].Equal(want) {
		t.Errorf("fresh read: %v, %v; want [%v], true", got, ok, want)
	}
	pr := `{"state": "closed", "merged_at": "2026-12-01T15:00:00Z", "updated_at": "2026-12-01T15:00:00Z", "head": {"ref": "story/old"}, "base": {"ref": "main"}}`
	old := `[[{"sha": "` + strings.Repeat("c", 40) + `", "commit": {"message": "Merge branch 'main' into story/old"}}]]`
	for name, body := range map[string]string{
		"pulls/9.json": pr, "commits/9-2026-12-01T15:00:00Z.json": old,
	} {
		p := filepath.Join(root, "o--r", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.calls = nil
	if got, ok := r.mergeIns(flowReviewWaitTestURL+"9", 1); ok || len(h.calls) != 0 {
		t.Errorf("a cached record with no date: %v, %v, gh calls %q; want unknown (false) and no call", got, ok, h.calls)
	}
}

// If the log's index left out a row Evidence reads for a PR (a pane close, which may name the slug
// only in its slug= field; a tell to the cut name a long slug's review agent runs under; a merge naming
// the PR by URL; a stacked parent's merge or rebuild; an ok story line elsewhere that makes a name
// shared), that PR's stretches from its own rows would differ from those from the whole log, and
// this goes red.
func TestFlowReviewWaitLogOfMatchesTheWholeLog(t *testing.T) {
	const long = "a-story-slug-that-runs-past-the-cut"
	n := flowReviewWaitTestNew
	_, scene := flowReviewWaitTestScene()
	events := scene + strings.Join([]string{
		flowReviewWaitTestLine(1, "story", "p-one", "ok", n),
		flowReviewWaitTestLine(2, "review-agent", long, "ok", n),
		flowReviewWaitTestLine(3, "stacked", "theta", "ok (on p-one p-two)", n),
		flowReviewWaitTestLine(4, "review-agent", "theta", "ok", n),
		flowReviewWaitTestLine(12, "tell:resume", report.AgentName("review-"+long), "ok", n),
		flowReviewWaitTestLine(15, "merge", "p-one", "ok", n),
		flowReviewWaitTestLine(16, "story", "p-two", "ok", n),
		flowReviewWaitTestLine(25, "merge", "p-two", "ok", n),
		flowReviewWaitTestLine(30, "review-finished", long, "ok", n),
		flowReviewWaitTestLine(35, "tell:nudge", "review-iota", "ok", n),
		flowReviewWaitTestLine(36, "review-agent", "iota", "ok", n),
		flowReviewWaitTestLine(38, "pane-closed", "pane-of-iota", "ok ~~ pane=w1:p5 slug=iota role=review", n),
		flowReviewWaitTestLine(40, "merge", flowReviewWaitTestURL+"9", "ok", n),
		flowReviewWaitTestLine(41, "story", "review-iota", "ok", n),
		"not a line", "2026-12-01T10:00:00Z\tshort",
	}, "\n") + "\n"
	log := flowReviewWaitIndex([]byte(events))
	for _, c := range []struct{ slug, pr string }{
		{"alpha", "1"}, {"beta", "2"}, {"gamma", "3"}, {"delta", "4"}, {"eps", "5"},
		{long, "6"}, {"theta", "7"}, {"iota", "9"},
	} {
		url := flowReviewWaitTestURL + c.pr
		whole := reviewwait.Evidence(reviewwait.Input{Events: []byte(events), Slug: c.slug, PR: url})
		own := reviewwait.Evidence(reviewwait.Input{Events: log.of(c.slug, url), Slug: c.slug, PR: url, Stories: log.stories})
		if !slices.Equal(own.Stretches, whole.Stretches) || own.StopsLogged != whole.StopsLogged {
			t.Errorf("%s: from its own rows %+v, from the whole log %+v", c.slug, own, whole)
		}
		if len(whole.Stretches) == 0 {
			t.Errorf("%s: no stretch from the whole log, so the case checks nothing", c.slug)
		}
	}
}

// If a rebuilt slug's PR read the lines of its earlier build, whose PR closed unmerged with its review
// pane closed mid-round, that open stop would run on into the new PR's wait as stopped, and the old
// build's release (before v0.30.1) would mark the new PR not logged: the first case goes red. A
// stacked build's own first line is its stacked line, before its story line, so if the boundary
// were the story line, its stacked stretch would be lost and the second case goes red.
func TestFlowReviewWaitRebuiltSlugReadsItsOwnBuild(t *testing.T) {
	n, o := flowReviewWaitTestNew, flowReviewWaitTestOld
	rows := flowReviewWaitTestRows([]string{"kappa", "e1", "11", "0", "20", "10-30", "0"})
	events := strings.Join([]string{
		flowReviewWaitTestLine(-100, "story", "kappa", "ok", o),
		flowReviewWaitTestLine(-60, "review-agent", "kappa", "ok", o),
		flowReviewWaitTestLine(-50, "pane-closed", "review-kappa", "ok ~~ pane=w1:p2 slug=kappa role=review", o),
		flowReviewWaitTestLine(-1, "story", "kappa", "ok", n),
		flowReviewWaitTestLine(20, "review-agent", "kappa", "ok", n),
		flowReviewWaitTestLine(25, "review-finished", "kappa", "ok", n),
		flowReviewWaitTestLine(30, "review", "kappa", "ok", n),
	}, "\n") + "\n"
	out, _ := flowReviewWaitTestRun(t, &flowReviewWaitTestHost{}, t.TempDir(), rows, events, "e1")
	if got, want := strings.Split(out, "\n")[1], "e1\t1\t20\tnone logged\tnone logged\tnone logged\t5/25%\tnone\tnone\tnone\t15/75%"; got != want {
		t.Errorf("rebuilt after a closed PR: %q, want %q", got, want)
	}
	stacked := strings.Join([]string{
		flowReviewWaitTestLine(-100, "story", "kappa", "ok", n),
		flowReviewWaitTestLine(-3, "stacked", "kappa", "ok (on parent-z)", n),
		flowReviewWaitTestLine(-1, "story", "kappa", "ok", n),
		flowReviewWaitTestLine(20, "merge", "parent-z", "ok", n),
		flowReviewWaitTestLine(30, "review", "kappa", "ok", n),
	}, "\n") + "\n"
	out, _ = flowReviewWaitTestRun(t, &flowReviewWaitTestHost{}, t.TempDir(), rows, stacked, "e1")
	if got, want := strings.Split(out, "\n")[1], "e1\t1\t20\t10/50%\tnone logged\tnone logged\tnone logged\tnone\tnone\tnone\t10/50%"; got != want {
		t.Errorf("a stacked rebuild: %q, want %q", got, want)
	}
}
