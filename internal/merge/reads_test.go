package merge

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// scriptHost answers each gh call it has a recorded answer for, and fails the test on any other call,
// which it answers as a gh that exited 1.
type scriptHost struct {
	t       *testing.T
	answers []recorded
	calls   [][]string
}

// recorded is the answer gh gives to one call.
type recorded struct {
	args   []string
	result iface.GhResult
}

func (h *scriptHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	for _, a := range h.answers {
		if slices.Equal(a.args, args) {
			return a.result
		}
	}
	h.t.Errorf("gh ran %q, which has no recorded answer", args)
	return failed(1, "no recorded answer")
}

// page is the answer to gh api --paginate path: it exits 0 and writes out.
func page(path, out string) recorded {
	return recorded{args: []string{"api", "--paginate", path}, result: answered(out)}
}

// The answers' path, and what the Python ci_gate printed for one, on python3: the wants below are its lines.
const (
	readsPath  = "repos/o/r/x"
	unreadable = "Err 'unreadable answer for repos/o/r/x'"
)

// pySpaces is every character python3 3.14's str.isspace is true of, in order.
const pySpaces = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680" +
	"\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
	"\u2028\u2029\u202f\u205f\u3000"

// shown is a read's result as the PR's python3 harness prints one: the value's repr, or "Err" and the
// Err's text in repr. An error that is not an Err is "not an Err: " and the Go's own text, where the
// harness prints Python's exception; a want of "not an Err" matches any of them.
func shown(v any, err error) string {
	switch {
	case err == nil:
		return Repr(v)
	case isErr(err):
		return "Err " + Repr(err.Error())
	}
	return "not an Err: " + err.Error()
}

func matches(got, want string) bool {
	return got == want || (want == "not an Err" && strings.HasPrefix(got, want+": "))
}

// asList is items as a value Repr writes.
func asList(items []*Object) []any {
	out := make([]any, len(items))
	for i, o := range items {
		out[i] = o
	}
	return out
}

// Each want is python3's: the Python ci_gate's docs on the same answer (the PR shows the run). If docs skips
// only JSON's whitespace between documents, or skips a character Python does not call space, or takes
// an unreadable page or an empty answer as one, this goes red.
func TestDocsSplitsPagesAsPython(t *testing.T) {
	cases := []struct{ name, out, want string }{
		{"two pages, a newline and 0x1c between", `{"a": 1}` + "\n\x1c" + `[2]`, "[{'a': 1}, [2]]"},
		{"every space Python skips", pySpaces + `{"a": 1}` + pySpaces + `[2]` + pySpaces, "[{'a': 1}, [2]]"},
		{"U+200B is not a space", `{"a": 1}` + "\u200b" + `[2]`, unreadable},
		{"an unreadable page", `{"a": 1}` + "\n" + `{"b": `, unreadable},
		{"an empty answer", "", "Err 'no answer for repos/o/r/x'"},
		{"an answer of spaces only", " \n\x1c\u3000", "Err 'no answer for repos/o/r/x'"},
		{"NaN and a big int", `[NaN, 123456789012345678901234567890]`, "[[nan, 123456789012345678901234567890]]"},
	}
	for _, c := range cases {
		host := &scriptHost{t: t, answers: []recorded{page(readsPath, c.out)}}
		if got := shown(hostCalls{host}.docs(context.Background(), readsPath)); got != c.want {
			t.Errorf("docs on %s = %s, want python3's %s", c.name, got, c.want)
		}
	}
}

// gh's own Err passes through docs and pages untouched, so a caller's TRANSIENT match reads gh's words.
// If either words it over, or reads on after it, this goes red.
func TestReadsPassGhsErrOn(t *testing.T) {
	gone := recorded{args: []string{"api", "--paginate", readsPath}, result: failed(1, "HTTP 502: Bad Gateway\n")}
	want := "Err 'gh api --paginate repos/o/r/x: HTTP 502: Bad Gateway'"
	h := hostCalls{&scriptHost{t: t, answers: []recorded{gone}}}
	if got := shown(h.docs(context.Background(), readsPath)); got != want {
		t.Errorf("docs = %s, want %s", got, want)
	}
	items, err := h.pages(context.Background(), readsPath, "items")
	if got := shown(asList(items), err); got != want {
		t.Errorf("pages = %s, want %s", got, want)
	}
}

// Each want is python3's: the Python ci_gate's pages(readsPath, "items") on the same answer (the PR shows the
// run). If pages takes a total_count that is not an int as isinstance has it (5.0, null), or refuses
// true, or counts against a later page's total, or takes a page that is not an object of objects, or
// misreads a total past int64, this goes red.
func TestPagesReadsAsPython(t *testing.T) {
	one := `{"total_count": %s, "items": [{"n": 1}]}`
	cases := []struct{ name, out, want string }{
		{"two pages", `{"total_count": 2, "items": [{"n": 1}]}` + "\n" + `{"total_count": 2, "items": [{"n": 2}]}`, "[{'n': 1}, {'n': 2}]"},
		{"a short read", `{"total_count": 3, "items": [{"n": 1}]}` + "\n" + `{"total_count": 3, "items": [{"n": 2}]}`, "Err 'repos/o/r/x: read 2 of 3'"},
		{"the first page's total stands", fmt.Sprintf(one, "1") + "\n" + `{"total_count": 9, "items": []}`, "[{'n': 1}]"},
		{"a non-object item", `{"total_count": 2, "items": [{"n": 1}, 2]}`, unreadable},
		{"total_count true, no item", `{"total_count": true, "items": []}`, "Err 'repos/o/r/x: read 0 of 1'"},
		{"total_count true, one item", fmt.Sprintf(one, "true"), "[{'n': 1}]"},
		{"total_count false", `{"total_count": false, "items": []}`, "[]"},
		{"total_count 5.0", fmt.Sprintf(one, "5.0"), unreadable},
		{"total_count null", `{"total_count": null, "items": []}`, unreadable},
		{"total_count past int64", fmt.Sprintf(one, "100000000000000000000000000000"), "Err 'repos/o/r/x: read 1 of 100000000000000000000000000000'"},
		{"total_count below zero", `{"total_count": -1, "items": []}`, "[]"},
		{"no items key", `{"total_count": 0}`, unreadable},
		{"a page that is a list", `[]`, unreadable},
		{"a later page unreadable", fmt.Sprintf(one, "1") + "\n" + `{"total_count": 1, "items": {}}`, unreadable},
	}
	for _, c := range cases {
		host := &scriptHost{t: t, answers: []recorded{page(readsPath, c.out)}}
		items, err := hostCalls{host}.pages(context.Background(), readsPath, "items")
		if got := shown(asList(items), err); got != c.want {
			t.Errorf("pages on %s = %s, want python3's %s", c.name, got, c.want)
		}
	}
}

// The commit the checks cases read, and the paths of its two reads.
const (
	runsPath = "repos/o/r/commits/abc/check-runs?per_page=100"
	stsPath  = "repos/o/r/commits/abc/status?per_page=100"
)

// commitAnswers are the answers to the two reads of a commit with these runs and statuses, each a JSON
// object, on one page with its total_count.
func commitAnswers(runs, sts []string) []recorded {
	return []recorded{
		page(runsPath, fmt.Sprintf(`{"total_count": %d, "check_runs": [%s]}`, len(runs), strings.Join(runs, ", "))),
		page(stsPath, fmt.Sprintf(`{"total_count": %d, "statuses": [%s]}`, len(sts), strings.Join(sts, ", "))),
	}
}

const (
	greenRun    = `{"name": "test", "status": "completed", "conclusion": "success", "completed_at": "2026-12-01T10:00:00Z", "app": {"id": 15368}}`
	skipRun     = `{"name": "lint", "status": "completed", "conclusion": "skipped", "completed_at": "2026-12-01T10:02:00Z", "app": {"id": 15368}}`
	greenStatus = `{"context": "deploy", "state": "success", "updated_at": "2026-12-01T10:05:00Z", "target_url": "https://ci.example/1"}`
)

// passed is a completed, successful run with this name and app.
func passed(name, app string) string {
	return fmt.Sprintf(`{"name": %q, "status": "completed", "conclusion": "success", "app": %s}`, name, app)
}

// Each want is python3's: the Python ci_gate's checks("o/r", "abc", required, need_run, done) on the same
// answers, printed as ((red, wait, ok), done) (the PR shows the run). If checks misjudges a run or a
// status, drops or moves "no check runs", prints a missing field other than as "None", drops a run's
// or a status's time from done, or matches a required check other than by Python's == on its name
// and app, this goes red.
func TestChecksJudgesAsPython(t *testing.T) {
	cases := []struct {
		name       string
		runs, sts  []string
		required   []requiredCheck
		statusOnly bool // need_run=False
		want       string
	}{
		{name: "green", runs: []string{greenRun, skipRun}, sts: []string{greenStatus},
			want: "(([], [], ['test (success)', 'lint (skipped)', 'deploy (success)']), ['2026-12-01T10:00:00Z', '2026-12-01T10:02:00Z', '2026-12-01T10:05:00Z'])"},
		{name: "red", runs: []string{
			`{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "https://github.com/o/r/runs/1"}`,
			`{"name": "lint", "status": "completed", "conclusion": "timed_out"}`,
			`{"name": "vet", "status": "completed", "conclusion": null, "html_url": "https://github.com/o/r/runs/3"}`,
		}, sts: []string{
			`{"context": "deploy", "state": "failure", "target_url": "https://ci.example/2"}`,
			`{"context": "scan", "state": "error"}`,
		}, want: "((['test (failure) https://github.com/o/r/runs/1', 'lint (timed_out) None', 'vet (None) https://github.com/o/r/runs/3', 'deploy (failure) https://ci.example/2', 'scan (error) None'], [], []), [None, None, None, None, None])"},
		{name: "pending", runs: []string{
			`{"name": "test", "status": "in_progress"}`,
			`{"name": "lint", "status": "queued", "conclusion": "success"}`,
		}, sts: []string{`{"context": "deploy", "state": "pending", "updated_at": "2026-12-01T10:06:00Z"}`},
			want: "(([], ['test (in_progress)', 'lint (queued)', 'deploy (pending)'], []), [None, None, '2026-12-01T10:06:00Z'])"},
		{name: "status-only, need_run false", sts: []string{greenStatus}, statusOnly: true,
			want: "(([], [], ['deploy (success)']), ['2026-12-01T10:05:00Z'])"},
		{name: "status-only, need_run true", sts: []string{greenStatus},
			want: "(([], ['no check runs'], ['deploy (success)']), ['2026-12-01T10:05:00Z'])"},
		{name: "nothing, need_run true", want: "(([], ['no check runs'], []), [])"},
		{name: "a run with no name and a bool status", runs: []string{`{"status": true, "completed_at": 7}`},
			want: "(([], ['None (True)'], []), [7])"},
		{name: "done's times as read", runs: []string{
			greenRun,
			`{"name": "lint", "status": "completed", "conclusion": "success"}`,
			`{"name": "vet", "status": "completed", "conclusion": "success", "completed_at": null}`,
		}, sts: []string{greenStatus, `{"context": "scan", "state": "success", "updated_at": 5.5}`},
			want: "(([], [], ['test (success)', 'lint (success)', 'vet (success)', 'deploy (success)', 'scan (success)']), ['2026-12-01T10:00:00Z', None, None, '2026-12-01T10:05:00Z', 5.5])"},
		{name: "a required check bound to an app with no run from that app", runs: []string{greenRun}, sts: []string{greenStatus},
			required: []requiredCheck{{"test", Int("99")}, {"test", Int("15368")}, {"deploy", nil}, {"deploy", Int("-1")}, {"deploy", Int("15368")}, {"missing", nil}},
			want:     "(([], ['test (required, absent)', 'deploy (required, absent)', 'missing (required, absent)'], ['test (success)', 'deploy (success)']), ['2026-12-01T10:00:00Z', '2026-12-01T10:05:00Z'])"},
		{name: "required apps as Python's == has them", runs: []string{
			passed("test", `{"id": 15368.0}`), passed("one", `{"id": true}`), passed("none", `{}`), passed("zero", "0"),
		}, required: []requiredCheck{{"test", Int("15368")}, {"one", Int("1")}, {"one", 1.0}, {"none", nil}, {"none", Int("5")}, {"zero", -1.0}, {"zero", Int("3")}},
			want: "(([], ['none (required, absent)', 'zero (required, absent)'], ['test (success)', 'one (success)', 'none (success)', 'zero (success)']), [None, None, None, None])"},
		{name: "an app id of NaN, from json.loads", runs: []string{passed("test", `{"id": NaN}`)},
			required: []requiredCheck{{"test", math.NaN()}}, want: "(([], [], ['test (success)']), [None])"},
		// python3 raises AttributeError and TypeError for these, which are not Errs.
		{name: "an app that is a string", runs: []string{passed("test", `"github-actions"`)}, want: "not an Err"},
		{name: "a run named by a list", runs: []string{`{"name": ["a"], "status": "completed", "conclusion": "success"}`}, want: "not an Err"},
		{name: "a status whose context is an object", sts: []string{`{"context": {"a": 1}, "state": "success"}`}, want: "not an Err"},
		{name: "a required context that is a list", runs: []string{greenRun}, required: []requiredCheck{{[]any{"test"}, nil}}, want: "not an Err"},
	}
	for _, c := range cases {
		host := &scriptHost{t: t, answers: commitAnswers(c.runs, c.sts)}
		v, done, err := hostCalls{host}.checks(context.Background(), checkCall{repo: "o/r", sha: "abc", required: c.required, noRunNeeded: c.statusOnly})
		got := shown(nil, err)
		if err == nil {
			got = fmt.Sprintf("((%s, %s, %s), %s)", Repr(v.red), Repr(v.wait), Repr(v.ok), Repr(done))
		}
		if !matches(got, c.want) {
			t.Errorf("checks on %s =\n %s\nwant python3's\n %s", c.name, got, c.want)
		}
		if want := [][]string{{"api", "--paginate", runsPath}, {"api", "--paginate", stsPath}}; !slices.EqualFunc(host.calls, want, slices.Equal) {
			t.Errorf("checks on %s ran %q, want %q", c.name, host.calls, want)
		}
	}
}

// python3's checks stops at the check runs' Err and never reads the statuses. If checks reads on, the
// fake fails the call; if it words the Err over, this goes red.
func TestChecksStopsAtTheRunsErr(t *testing.T) {
	gone := recorded{args: []string{"api", "--paginate", runsPath}, result: failed(1, "HTTP 502: Bad Gateway\n")}
	host := &scriptHost{t: t, answers: []recorded{gone}}
	_, _, err := hostCalls{host}.checks(context.Background(), checkCall{repo: "o/r", sha: "abc"})
	if want := "Err 'gh api --paginate repos/o/r/commits/abc/check-runs?per_page=100: HTTP 502: Bad Gateway'"; shown(nil, err) != want {
		t.Errorf("checks = %s, want python3's %s", shown(nil, err), want)
	}
	if len(host.calls) != 1 {
		t.Errorf("checks ran %q after the runs' read failed, want no further call", host.calls)
	}
}

// newestCheck is a check run of Actions run id, its own id 100 times that; conclusion "" is one still in
// progress.
func newestCheck(name, conclusion string, id int) string {
	return newestCheckAt(name, conclusion, fmt.Sprintf("https://github.com/o/r/actions/runs/%d/job/1", id), id*100)
}

func newestCheckAt(name, conclusion, url string, check int) string {
	status, concl := "completed", `"`+conclusion+`"`
	if conclusion == "" {
		status, concl = "in_progress", "null"
	}
	return fmt.Sprintf(`{"id": %d, "name": %q, "status": %q, "conclusion": %s, "html_url": %q}`, check, name, status, concl, url)
}

// newestRun is workflow run id of file on event, on its first attempt, on commit abc.
func newestRun(id int, file, event, status string) string {
	return newestRunTry(id, file, event, status, 1)
}

func newestRunTry(id int, file, event, status string, attempt int) string {
	return fmt.Sprintf(`{"id": %d, "path": ".github/workflows/%s", "event": %q, "status": %q, "head_sha": "abc", "run_attempt": %d}`,
		id, file, event, status, attempt)
}

// newestRuns is the answer to the read of abc's workflow runs.
func newestRuns(runs ...string) recorded {
	return page("repos/o/r/actions/runs?head_sha=abc&per_page=100",
		fmt.Sprintf(`{"total_count": %d, "workflow_runs": [%s]}`, len(runs), strings.Join(runs, ", ")))
}

// If an old failed or cancelled check counted once a newer run of its workflow passed, wait-pr would end
// red on a green head, and a base would read red for good. If a check that nothing replaced were dropped
// (another workflow's, another app's, one whose newer check was skipped, one placed in no run, or one a
// re-run failed after the newer run), a red commit would merge. If a newer run still going passed the
// check, a job it has yet to start could fail after the merge. Each goes red here, on a PR's head and on
// a base, and so does a read of the runs that nothing needs.
func TestChecksJudgesACheckByItsNewestRun(t *testing.T) {
	const pr, done, going = "pull_request", "completed", "in_progress"
	const old, passes = "test (failure) https://github.com/o/r/actions/runs/1/job/1", "test (success)"
	fails, ok := newestCheck("test", "failure", 1), newestCheck("test", "success", 2)
	first, second := newestRun(1, "ci.yml", pr, done), newestRun(2, "ci.yml", pr, done)
	for _, c := range []struct {
		name       string
		checks     []string
		runs       []recorded // the runs' read, or none when nothing may make it
		head, base string     // the red and waiting lines, else the passes
	}{
		{"a newer run passed", []string{ok, fails}, []recorded{newestRuns(second, first)}, passes, passes},
		{"a cancelled one, and a newer run passed", []string{newestCheck("test", "cancelled", 1), ok}, []recorded{newestRuns(first, second)}, passes, passes},
		{"the newer run is of another event", []string{fails, ok}, []recorded{newestRuns(first, newestRun(2, "ci.yml", "push", done))}, old, passes},
		{"the newer run is of another workflow", []string{fails, ok}, []recorded{newestRuns(first, newestRun(2, "lint.yml", pr, done))}, old, old},
		{"a newer run failed too", []string{fails, newestCheck("test", "failure", 2)}, []recorded{newestRuns(first, second)},
			"test (failure) https://github.com/o/r/actions/runs/2/job/1", "test (failure) https://github.com/o/r/actions/runs/2/job/1"},
		{"an older run passed", []string{newestCheck("test", "success", 1), newestCheck("test", "failure", 2)}, nil,
			"test (failure) https://github.com/o/r/actions/runs/2/job/1", "test (failure) https://github.com/o/r/actions/runs/2/job/1"},
		{"another app's check", []string{newestCheckAt("test", "failure", "https://github.com/o/r/runs/1", 100), ok}, nil,
			"test (failure) https://github.com/o/r/runs/1", "test (failure) https://github.com/o/r/runs/1"},
		{"another app's newer check", []string{fails, newestCheckAt("test", "success", "https://github.com/o/r/runs/2", 200)}, nil, old, old},
		{"the newer check was skipped", []string{fails, newestCheck("test", "skipped", 2)}, nil, old, old},
		{"a newer check passed, then one was skipped", []string{fails, ok, newestCheck("test", "skipped", 3)},
			[]recorded{newestRuns(first, second, newestRun(3, "ci.yml", pr, done))}, passes + "; test (skipped)", passes + "; test (skipped)"},
		{"the newer check still runs", []string{fails, newestCheck("test", "", 2)}, []recorded{newestRuns(first, newestRun(2, "ci.yml", pr, going))},
			"test (in_progress)", "test (in_progress)"},
		{"the newer check passed in a run still going", []string{fails, ok}, []recorded{newestRuns(first, newestRun(2, "ci.yml", pr, going))},
			"test (in_progress)", "test (in_progress)"},
		{"an old check that never finished", []string{newestCheck("test", "", 1), ok}, []recorded{newestRuns(newestRun(1, "ci.yml", pr, going), second)}, passes, passes},
		{"cancelled, with no newer run", []string{newestCheck("test", "cancelled", 1), newestCheck("lint", "success", 2)}, nil,
			"test (cancelled) https://github.com/o/r/actions/runs/1/job/1", "test (cancelled) https://github.com/o/r/actions/runs/1/job/1"},
		{"a name that repeats, all green", []string{newestCheck("test", "success", 1), ok}, nil, passes + "; " + passes, passes + "; " + passes},
		{"the runs cannot be read", []string{fails, ok}, []recorded{{args: newestRuns().args, result: failed(1, "HTTP 502\n")}}, old, old},
		{"the newer run is not listed", []string{fails, ok}, []recorded{newestRuns(first)}, old, old},
		{"the old run is not listed", []string{fails, ok}, []recorded{newestRuns(second)}, old, old},
		{"the old run was run again after the newer one", []string{newestCheckAt("test", "failure", "https://github.com/o/r/actions/runs/1/job/1", 300), ok},
			[]recorded{newestRuns(newestRunTry(1, "ci.yml", pr, done, 2), second)}, old, old},
		{"the old run was run again before the newer one", []string{fails, ok},
			[]recorded{newestRuns(newestRunTry(1, "ci.yml", pr, done, 2), second)}, passes, passes},
	} {
		for _, onBase := range []bool{false, true} {
			host := &scriptHost{t: t, answers: append(commitAnswers(c.checks, nil), c.runs...)}
			v, _, err := hostCalls{host}.checks(context.Background(), checkCall{repo: "o/r", sha: "abc", onBase: onBase})
			got, want := strings.Join(slices.Concat(v.red, v.wait), "; "), c.head
			if got == "" {
				got = strings.Join(v.ok, "; ")
			}
			if onBase {
				want = c.base
			}
			if err != nil || got != want || len(host.calls) != 2+len(c.runs) {
				t.Errorf("%s (a base: %v): checks gave %q, %v after %d calls; want %q after %d", c.name, onBase, got, err, len(host.calls), want, 2+len(c.runs))
			}
		}
	}
}
