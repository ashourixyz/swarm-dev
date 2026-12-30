package merge

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The wants of these tests are python3 3.14's: the Python ci_gate's head arm and head_expected's loops over
// the same runs (the PR shows the harness and its output). Where Python raises a TypeError the Go
// gives its own words, and the test checks only that the error is not an Err.

var (
	hdChecks = []string{"api", "--paginate", "repos/o/r/commits/" + wfSHA + "/check-runs?per_page=100"}
	hdStatus = []string{"api", "--paginate", "repos/o/r/commits/" + wfSHA + "/status?per_page=100"}
	hdRuns   = []string{"api", "--paginate", "repos/o/r/actions/runs?head_sha=" + wfSHA + "&per_page=100"}
	hdGreen  = []recorded{
		{args: hdChecks, result: answered(`{"total_count": 1, "check_runs": [{"name": "test", "status": "completed", "conclusion": "success"}]}`)},
		{args: hdStatus, result: answered(`{"total_count": 0, "statuses": []}`)}}
)

// hdLoad reads a JSON list of runs, as shaRuns gives them.
func hdLoad(t *testing.T, list string) []*Object {
	t.Helper()
	v, err := Loads(list)
	if err != nil {
		t.Fatal(err)
	}
	var runs []*Object
	for _, r := range v.([]any) {
		runs = append(runs, r.(*Object))
	}
	return runs
}

// If newestPRRuns took the first run it met, or the lowest id, or let a tie keep the earlier run, a
// rerun's red would hide behind its older green, or the reverse; if it took a push run as the PR's,
// a push on the same commit would stand in for the pull_request run; if it compared ids as floats
// past 2**53, or failed on a bool or a missing id that Python counts, it would pick apart from
// Python. Each goes red: the want is the html_url of the run each workflow's newest is.
func TestNewestPRRunsIsTheHighestIDOfAPullRequestRun(t *testing.T) {
	const ci = exWF + "ci.yml"
	for _, c := range []struct {
		name, runs string
		want       string // the newest run's html_url, or "" for none
	}{
		{"a higher id later", `[{"id": 10, "html_url": "a"}, {"id": 11, "html_url": "b"}]`, "b"},
		{"a higher id first", `[{"id": 11, "html_url": "a"}, {"id": 10, "html_url": "b"}]`, "a"},
		{"a tie goes to the later", `[{"id": 10, "html_url": "a"}, {"id": 10, "html_url": "b"}]`, "b"},
		{"a push run is not the PR's", `[{"id": 10, "html_url": "a"}, {"id": 11, "event": "push", "html_url": "b"}]`, "a"},
		{"a missing id is 0, as is a later 0", `[{"html_url": "a"}, {"id": 0, "html_url": "b"}]`, "b"},
		{"a null id is 0, below a later 5", `[{"id": null, "html_url": "a"}, {"id": 5, "html_url": "b"}]`, "b"},
		{"an id below 0 is never at least 0", `[{"id": -1, "html_url": "a"}]`, ""},
		{"true is 1, tied with a later 1", `[{"id": true, "html_url": "a"}, {"id": 1, "html_url": "b"}]`, "b"},
		{"a float above the int", `[{"id": 2, "html_url": "a"}, {"id": 2.5, "html_url": "b"}]`, "b"},
		{"NaN is never at least another", `[{"id": 3, "html_url": "a"}, {"id": NaN, "html_url": "b"}]`, "a"},
		{"ints past 2**53 compare exactly", `[{"id": 9007199254740993, "html_url": "a"}, {"id": 9007199254740992, "html_url": "b"}]`, "a"},
		{"a reusable workflow's @ref is cut", `[{"id": 10, "html_url": "a"}, {"id": 11, "html_url": "b", "path": "` + ci + `@refs/heads/main"}]`, "b"},
	} {
		runs := hdLoad(t, c.runs)
		for _, r := range runs {
			if _, ok := r.Get("path"); !ok {
				r.Set("path", ci)
			}
			if _, ok := r.Get("event"); !ok {
				r.Set("event", prEvent)
			}
		}
		newest, err := newestPRRuns(runs)
		got := ""
		if r, ok := newest[ci]; ok {
			got = Str(pyGet(r, "html_url"))
		}
		if err != nil || got != c.want || len(newest) > 1 {
			t.Errorf("%s: newest is %q of %d, %v; want %q", c.name, got, len(newest), err, c.want)
		}
	}
}

// If newestPRRuns read a run's path only for a pull_request run, or took an id Python cannot compare,
// it would go on where Python's TypeError or AttributeError ends the run; if that error were an Err, a
// caller would read again. Each goes red.
func TestNewestPRRunsEndsWherePythonEnds(t *testing.T) {
	for _, c := range []struct{ name, runs string }{
		{"a push run's path is a number", `[{"id": 1, "event": "push", "path": 5}]`},
		{"a string id", `[{"id": "7", "event": "pull_request", "path": "a"}]`},
		{"a list id", `[{"id": [1], "event": "pull_request", "path": "a"}]`},
	} {
		if _, err := newestPRRuns(hdLoad(t, c.runs)); err == nil || isErr(err) {
			t.Errorf("%s: newestPRRuns gave %v; want an error that is not an Err", c.name, err)
		}
	}
}

// If intCmp compared digits as text, 9 would beat 10; if it ignored the sign, -12 would beat -3.
// Either goes red.
func TestIntCmpIsPythonsIntOrder(t *testing.T) {
	for _, c := range []struct {
		a, b Int
		want int
	}{
		{"9", "10", -1}, {"10", "9", 1}, {"12", "12", 0}, {"-12", "-3", -1}, {"-3", "-12", 1},
		{"-1", "0", -1}, {"0", "-1", 1}, {"123456789012345678901234567890", "123456789012345678901234567891", -1},
	} {
		if got := intCmp(c.a, c.b); got != c.want {
			t.Errorf("intCmp(%s, %s) = %d; want %d", c.a, c.b, got, c.want)
		}
	}
}

// If expectedRuns judged a workflow by a run of another path, or printed the run's own name, or
// lost the wait for a workflow with no run, or cut the sha by bytes, head's lines would differ from
// Python's. This goes red. The sha's é is one character, as in Python's sha[:7].
func TestExpectedRunsJudgesEachWorkflowByItsNewestRun(t *testing.T) {
	runs := hdLoad(t, `[{"id": 1, "path": ".github/workflows/ci.yml", "event": "pull_request", "name": "CI", "status": "completed", "conclusion": "failure", "html_url": "https://x/1"},
		{"id": 2, "path": ".github/workflows/lint.yml", "event": "pull_request", "name": "Lint", "status": "queued"},
		{"id": 3, "path": ".github/workflows/vet.yml", "event": "pull_request", "status": "completed", "conclusion": "neutral"},
		{"id": 4, "path": ".github/workflows/docs.yml", "event": "push", "status": "completed", "conclusion": "success"}]`)
	want := []string{exWF + "docs.yml", exWF + "lint.yml", exWF + "ci.yml", exWF + "vet.yml"}
	red, wait, err := expectedRuns(want, "abcdeé0123", runs)
	wantRed := []string{exWF + "ci.yml (failure) https://x/1"}
	wantWait := []string{exWF + "docs.yml (no run on abcdeé0)", exWF + "lint.yml (queued)"}
	if err != nil || !slices.Equal(red, wantRed) || !slices.Equal(wait, wantWait) {
		t.Errorf("expectedRuns gave %q, %q, %v; want %q, %q", red, wait, err, wantRed, wantWait)
	}
}

// hdRun runs CIGate's head on args with gh answering from answers, and gives what it printed.
func hdRun(t *testing.T, d Deps, answers []recorded, args ...string) (printed, *seqHost) {
	host := &seqHost{t: t, answers: answers}
	var stdout bytes.Buffer
	d.Host, d.Stdout = host, &stdout
	code := CIGate(d, append([]string{"head", "o/r", wfSHA}, args...))
	return printed{code: code, stdout: stdout.String()}, host
}

// If head read the expected workflows past a red check, a red head would spend reads and could wait
// on a workflow in place of failing; if it lost the not-waited or the not-run line, or exited 0 or 2 on
// a red expected run, a caller would miss a workflow it does not wait on or merge over a red. Each goes
// red.
func TestHeadModeReadsAndExitsAsPython(t *testing.T) {
	red := []recorded{
		{args: hdChecks, result: answered(`{"total_count": 1, "check_runs": [{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "u"}]}`)},
		hdGreen[1]}
	expectRed := slices.Concat(hdGreen, exPR(false),
		[]recorded{{args: hdRuns, result: answered(`{"total_count": 1, "workflow_runs": [{"id": 1, "path": ".github/workflows/ci.yml", ` +
			`"event": "pull_request", "head_sha": "abc1234def", "status": "completed", "conclusion": "failure", "html_url": "v"}]}`)}})
	t.Setenv(pollCacheVar, "") // the cache off, whatever the shell running the tests sets
	labeled, accent := exWF+"labeled.yml (no run on abc1234)", exWF+"é.yml (no run on abc1234)"
	for _, c := range []struct {
		name    string
		answers []recorded
		args    []string
		want    printed
		calls   int
	}{
		{"a red head with expected workflows", red, []string{"main", "12", "1"}, printed{code: headRed, stdout: "test (failure) u\n"}, 2},
		{"the bare form", hdGreen, nil, printed{stdout: "test (success)\n"}, 2},
		{"a red expected run", expectRed, []string{"main", "12", "1"}, printed{code: headRed,
			stdout: exWF + "ci.yml (failure) v; " + labeled + "; " + accent + "\n" + notWaited + exOdd + "\n" +
				"not run on abc1234: " + exWF + "opened.yml (its types skip synchronize)\n"}, 13},
	} {
		got, host := hdRun(t, Deps{}, c.answers, c.args...)
		if got != c.want || len(host.calls) != c.calls {
			t.Errorf("%s: head gave %+v after %d calls; want %+v after %d", c.name, got, len(host.calls), c.want, c.calls)
		}
	}
}

// If CIGate left head's pages reads off the poll cache that the call's environment sets up, every
// wait-pr on a head would read gh on every poll; if it cached a read that is not a pages read,
// whose answer Python never keeps, the Go would skip a read the Python makes; if it cached with the
// setting off, a call that never asked would share reads. Each goes red. The second run reads gh
// only for what is not a pages read: the merge ref, the workflows and the compare.
func TestCIGateReadsPagesThroughThePollCache(t *testing.T) {
	answers := slices.Concat(hdGreen, exPR(false), []recorded{{args: hdRuns, result: answered(`{"total_count": 0, "workflow_runs": []}`)}})
	notPages := func(h *seqHost) [][]string {
		return slices.DeleteFunc(slices.Clone(h.calls), func(a []string) bool { return slices.Equal(a[:2], []string{"api", "--paginate"}) })
	}
	for _, c := range []struct {
		name, secs string
		second     int // the second run's gh calls
	}{
		{"on", "60", 9},
		{"off", "0", 13},
	} {
		dir := t.TempDir()
		t.Setenv(pollCacheVar, filepath.Join(dir, "poll-cache"))
		t.Setenv(pollSecondsVar, c.secs)
		t.Setenv(pollAgeVar, filepath.Join(dir, "age"))
		d := Deps{Store: store.Files{}, Getenv: os.Getenv, Pid: os.Getpid(), Sleep: func(time.Duration) { t.Fatalf("%s: paused with no lock held", c.name) }}
		first, h1 := hdRun(t, d, answers, "main", "12", "1")
		second, h2 := hdRun(t, d, answers, "main", "12", "1")
		if first != second || first.code != headWaiting || len(h1.calls) != 13 || len(h2.calls) != c.second ||
			!slices.EqualFunc(notPages(h1), notPages(h2), slices.Equal) {
			t.Errorf("cache %s: head gave %+v after %q, then %+v after %q; want the same twice, %d calls, then %d, the same reads past the pages",
				c.name, first, h1.calls, second, h2.calls, 13, c.second)
		}
		// The age is whole seconds since the first run's read started, which a loaded machine may
		// make 1 or more: any age under the max age shows an entry was taken.
		age, err := os.ReadFile(filepath.Join(dir, "age"))
		n, numErr := strconv.Atoi(strings.TrimSpace(string(age)))
		if took := err == nil && numErr == nil && 0 <= n && n < 60; took != (c.secs != "0") {
			t.Errorf("cache %s: the age note holds %q, %v; want an age under 60 only with the cache on", c.name, age, err)
		}
	}
}

// If head counted a release-label check that failed before its label was added, a review would stop on a
// green head (issue 3089); if head took a push run's pass for the PR's, a red PR would merge; if it read
// the runs through the poll cache, an entry kept before the newer run began would keep the old red. Each
// goes red: the cache is on, and a first head leaves it a list without the newer run.
func TestHeadModeJudgesACheckByItsNewestRun(t *testing.T) {
	const label = "release-label / check"
	run := func(id int, event string) string {
		return strings.Replace(newestRun(id, "label.yml", event, "completed"), `"abc"`, `"`+wfSHA+`"`, 1)
	}
	red := "release-label / check (failure) https://github.com/o/r/actions/runs/1/job/1\n"
	for _, c := range []struct {
		event string
		want  printed
	}{
		{prEvent, printed{stdout: label + " (success)\n"}},
		{"push", printed{code: headRed, stdout: red}},
	} {
		dir := t.TempDir()
		t.Setenv(pollCacheVar, filepath.Join(dir, "poll-cache"))
		t.Setenv(pollSecondsVar, "60")
		t.Setenv(pollAgeVar, filepath.Join(dir, "age"))
		d := Deps{Store: store.Files{}, Getenv: os.Getenv, Pid: os.Getpid(), Sleep: func(time.Duration) {}}
		stale := recorded{args: hdRuns, result: answered(`{"total_count": 1, "workflow_runs": [` + run(1, prEvent) + `]}`)}
		if _, err := (hostCalls{pollHost{&seqHost{t: t, answers: []recorded{stale}}, newPollOn(d)}}).shaRuns(cigateContext(d), "o/r", wfSHA); err != nil {
			t.Fatal(err)
		}
		got, _ := hdRun(t, d, []recorded{
			{args: hdChecks, result: answered(`{"total_count": 2, "check_runs": [` + newestCheck(label, "success", 2) + ", " + newestCheck(label, "failure", 1) + `]}`)},
			hdGreen[1],
			{args: hdRuns, result: answered(`{"total_count": 2, "workflow_runs": [` + run(2, c.event) + ", " + run(1, prEvent) + `]}`)}})
		if got != c.want {
			t.Errorf("a newer %s run: head gave %+v; want %+v", c.event, got, c.want)
		}
	}
}
