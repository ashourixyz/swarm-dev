package merge

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
)

// The wants are python3 3.14's: the Python ci_gate's main_ci on the same runs and checks, with gh answering
// from a table and time.time and time.sleep on a fake clock (the PR shows the harness and its output).
// Each case is the read that ends the wait, or for the waits, the read the clock runs out on.

const (
	pollSHA   = "abcdef1234567890abcdef1234567890abcdef12"
	pollFlow  = ".github/workflows/ci.yml"
	pollJob1  = "https://github.com/o/r/actions/runs/555/job/1"
	pollJob2  = "https://github.com/o/r/actions/runs/555/job/2"
	pollLint  = `{"name": "lint", "status": "completed", "conclusion": "failure", "html_url": "https://ci.example/lint/1", "completed_at": "2026-12-06T10:00:00Z"}`
	pollGreen = `{"name": "test", "status": "completed", "conclusion": "success", "html_url": "https://ci.example/test/9", "completed_at": "2026-12-06T10:00:00Z"}`
	pollRed   = `{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "https://ci.example/test/9", "completed_at": "2026-12-06T10:00:00Z"}`
	pollTest1 = `{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "` + pollJob1 + `", "completed_at": "2026-12-06T10:00:00Z"}`
	pollTest2 = `{"name": "test", "status": "completed", "conclusion": "success", "html_url": "` + pollJob2 + `", "completed_at": "2026-12-06T10:05:00Z"}`
	pollRed2  = `{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "` + pollJob2 + `", "completed_at": "2026-12-06T10:05:00Z"}`
)

// mainRun is the push run of ci.yml, run 555, as the Actions runs API gives it.
func mainRun(status, conclusion string, attempt int) string {
	return `{"id": 555, "name": "CI", "path": "` + pollFlow + `", "head_sha": "` + pollSHA + `", "event": "push", "status": "` +
		status + `", "conclusion": ` + conclusion + `, "run_attempt": ` + Str(attempt) + `, "html_url": "https://github.com/o/r/actions/runs/555"}`
}

// mainObjects reads a JSON list of objects, as json.loads would.
func mainObjects(t *testing.T, text string) []*Object {
	t.Helper()
	v, err := Loads(text)
	if err != nil {
		t.Fatalf("Loads(%s): %v", text, err)
	}
	var out []*Object
	for _, o := range v.([]any) {
		out = append(out, o.(*Object))
	}
	return out
}

// mainPrinted is what main_ci prints when the wait ends on this read: ok's message, or red_line on
// verdict's red, failed and under. When the read ends nothing, it is what main_wait prints once the
// clock runs out: red_line on the known reds, with a note for each rerun still going, else the timeout
// line.
func mainPrinted(p *mainPoll, r *mainRead, end mainEnd) string {
	switch {
	case end.code == ciOK:
		return end.ok
	case end.code == ciRed:
		return mainRedLine(end.red, end.failed, end.under)
	case len(end.known) > 0:
		var lines []string
		under := map[string]bool{}
		for _, k := range end.known {
			lines, under[k.run] = append(lines, k.line), true
		}
		for k := range r.going {
			if _, rerun := p.again[k]; rerun {
				under[k] = true
			}
		}
		return mainRedLine(lines, nil, slices.Sorted(maps.Keys(under)))
	}
	var absent []string
	for _, c := range r.absent {
		absent = append(absent, c+" (required, no run on abcdef1)")
	}
	return "timeout (" + strings.Join(slices.Concat(end.wait, absent), "; ") + ")"
}

// mainRedLine is the Python ci_gate's red_line, with no refusal: red <checks>, then a note for each rerun that
// failed too and each one under way.
func mainRedLine(red, failed, under []string) string {
	var notes []string
	for _, k := range failed {
		notes = append(notes, "Run "+k+"'s failed jobs were rerun once, and the rerun failed too")
	}
	for _, k := range under {
		notes = append(notes, "A rerun of run "+k+"'s failed jobs is under way")
	}
	if len(notes) == 0 {
		return "red " + strings.Join(red, "; ")
	}
	return "red " + strings.Join(red, "; ") + "\nnote: " + strings.Join(notes, "; ")
}

// reran is again and stale as the read before left them when its rerun of run 555 started: the test
// check of attempt 1 was red, and with no check required, so was the run.
func reran(p *mainPoll) *mainPoll {
	runURL := "https://github.com/o/r/actions/runs/555"
	p.again = map[string]rerunMade{"555": {attempt: Int("1"), names: []string{"test"}, red: []string{"test (failure) " + pollJob1}}}
	p.stale = map[[2]string]bool{{"s" + pollJob1, "s2026-12-06T10:00:00Z"}: true}
	if len(p.req) == 0 {
		p.again["555"] = rerunMade{attempt: Int("1"), names: []string{"test", "CI"},
			red: []string{"test (failure) " + pollJob1, "CI (failure) " + runURL}}
		p.stale[[2]string{"s" + runURL, noneKey}] = true
	}
	return p
}

// Each case breaks if its rule does: the split of the required checks from the rest (a red that is not
// required is a warning after ok, and a red required one ends the wait red); the held line while a
// required check has no run; every check counting once the push workflows finish; the wait for grace
// with nothing expected; the "(no run on <sha>)" line; a rerun's run and check reading "rerun
// requested" while the rerun has not finished, so the wait holds them as known reds and does not end
// red at once; the reruns red_line notes, one that went red again or one still going; and the flaky
// line once the rerun has gone green.
func TestMainPollMatchesPython(t *testing.T) {
	requireTest := []requiredCheck{{context: "test"}}
	cases := []struct {
		name        string
		poll        *mainPoll
		runs, items string
		now         float64
		code        int
		want        string
		going       []string
	}{
		{name: "ok-warning", poll: &mainPoll{req: requireTest, want: []string{pollFlow}},
			runs: mainRun("completed", `"success"`, 1), items: pollGreen + ", " + pollLint, code: ciOK,
			want: "ok\nwarning: lint (failure) https://ci.example/lint/1 is red on main, which does not require it"},
		{name: "required-red", poll: &mainPoll{req: requireTest, want: []string{pollFlow}},
			runs: mainRun("completed", `"success"`, 1), items: pollRed + ", " + pollLint, code: ciRed,
			want: "red test (failure) https://ci.example/test/9"},
		{name: "held", poll: &mainPoll{req: requireTest, want: []string{pollFlow}},
			runs: mainRun("in_progress", "null", 1), items: pollLint, code: mainGoesOn, going: []string{"555"},
			want: "timeout (CI (in_progress); lint (failure) https://ci.example/lint/1, held until every required check has a run; " +
				"test (required, no run on abcdef1))"},
		{name: "every-check-counts", poll: &mainPoll{req: requireTest, want: []string{pollFlow}},
			runs: mainRun("completed", `"success"`, 1), items: pollLint, code: ciRed,
			want: "red lint (failure) https://ci.example/lint/1"},
		// python3 sleeps here (no verdict: it sleeps 10 s): grace runs 60 s, and nothing waits.
		{name: "grace-not-over", poll: &mainPoll{settled: 60}, items: pollGreen, code: mainGoesOn, want: "timeout ()"},
		{name: "grace-over", poll: &mainPoll{settled: 60}, items: pollGreen, now: 60, code: ciOK, want: "ok"},
		{name: "no-run-on", poll: &mainPoll{want: []string{pollFlow}}, items: pollGreen, code: mainGoesOn,
			want: "timeout (.github/workflows/ci.yml (no run on abcdef1))"},
		{name: "rerun-requested", poll: reran(&mainPoll{req: requireTest, want: []string{pollFlow}}),
			runs: mainRun("completed", `"failure"`, 1), items: pollTest1, code: mainGoesOn, going: []string{"555"},
			want: "red test (failure) " + pollJob1 + "\nnote: A rerun of run 555's failed jobs is under way"},
		{name: "rerun-requested-none-required", poll: reran(&mainPoll{want: []string{pollFlow}}),
			runs: mainRun("completed", `"failure"`, 1), items: pollTest1, code: mainGoesOn, going: []string{"555"},
			want: "red test (failure) " + pollJob1 + "; CI (failure) https://github.com/o/r/actions/runs/555" +
				"\nnote: A rerun of run 555's failed jobs is under way"},
		{name: "rerun-failed-too", poll: reran(&mainPoll{req: requireTest, want: []string{pollFlow}}),
			runs: mainRun("completed", `"failure"`, 2), items: pollRed2, code: ciRed,
			want: "red test (failure) " + pollJob2 + "\nnote: Run 555's failed jobs were rerun once, and the rerun failed too"},
		{name: "red-while-rerun-going", poll: reran(&mainPoll{want: []string{pollFlow}}),
			runs: mainRun("in_progress", `"null"`, 2), items: pollTest1 + ", " + pollLint, code: ciRed, going: []string{"555"},
			want: "red lint (failure) https://ci.example/lint/1\nnote: A rerun of run 555's failed jobs is under way"},
		{name: "flaky", poll: reran(&mainPoll{req: requireTest, want: []string{pollFlow}}),
			runs: mainRun("completed", `"success"`, 2), items: pollTest2 + ", " + pollLint, code: ciOK,
			want: "ok\nwarning: lint (failure) https://ci.example/lint/1 is red on main, which does not require it\nflaky 555 1 test"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.poll.sha, c.poll.base = pollSHA, "main"
			r, err := c.poll.read(mainObjects(t, "["+c.runs+"]"), mainObjects(t, "["+c.items+"]"), c.now)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			end, err := c.poll.verdict(r, c.now)
			if err != nil {
				t.Fatalf("verdict: %v", err)
			}
			var going []string
			for k := range r.going {
				going = append(going, k)
			}
			slices.Sort(going)
			if got := mainPrinted(c.poll, r, end); end.code != c.code || got != c.want {
				t.Errorf("exit %d, %q; want exit %d, %q", end.code, got, c.code, c.want)
			}
			if !slices.Equal(going, c.going) {
				t.Errorf("going %q; want %q", going, c.going)
			}
		})
	}
}

// queueRun and pushRun are a merge queue's run of a workflow and the push run after it, on one commit.
func queueRun(id int, name, path, status, conclusion string) string {
	return `{"id": ` + Str(id) + `, "name": "` + name + `", "path": "` + path + `", "event": "merge_group", "status": "` + status +
		`", "conclusion": ` + conclusion + `, "run_attempt": 1, "html_url": "https://github.com/o/r/actions/runs/` + Str(id) + `"}`
}

// pollJob is a job's check run in Actions run id.
func pollJob(name, conclusion string, id, job int) string {
	return `{"name": "` + name + `", "status": "completed", "conclusion": "` + conclusion +
		`", "html_url": "https://github.com/o/r/actions/runs/` + Str(id) + `/job/` + Str(job) + `", "completed_at": "2026-12-09T08:42:32Z"}`
}

// The merge queue's green test must not answer the required check while the push run of the same
// workflow still runs. There the push test waits on every shard, so it gets no check run until they
// end. If someone drops the hold, the shard's red reads as a warning and main reads ok before the push
// run's red test shows ("held" goes red). If the hold catches a going run of another workflow, a red
// check main does not require holds main until the wait runs out ("other-workflow-going" goes red).
func TestMainPollHoldsARequiredCheckWhileANewerRunOfItsWorkflowGoes(t *testing.T) {
	const scorecard = ".github/workflows/scorecard.yml"
	const speed = ".github/workflows/speed.yml"
	queue, push := queueRun(500, "CI", pollFlow, "completed", `"success"`), mainRun("in_progress", "null", 1)
	queueTest, shard := pollJob("test", "success", 500, 1), pollJob("test-shard (12)", "failure", 555, 3)
	cases := []struct {
		name, runs, items string
		code              int
		want              string
	}{
		{name: "held", runs: queue + ", " + push, items: queueTest + ", " + shard, code: mainGoesOn,
			want: "timeout (test (success), held until .github/workflows/ci.yml's newer run 555 on abcdef1 finishes; CI (in_progress))"},
		{name: "push-test-red", runs: queue + ", " + mainRun("completed", `"failure"`, 1),
			items: queueTest + ", " + shard + ", " + pollJob("test", "failure", 555, 4), code: ciRed,
			want: "red test (failure) https://github.com/o/r/actions/runs/555/job/4"},
		{name: "push-test-green", runs: queue + ", " + mainRun("completed", `"success"`, 1),
			items: queueTest + ", " + pollJob("test", "success", 555, 4), code: ciOK, want: "ok"},
		{name: "other-workflow-going",
			runs:  queue + ", " + queueRun(600, "Scorecard", scorecard, "completed", `"failure"`) + ", " + queueRun(700, "speed", speed, "in_progress", "null"),
			items: queueTest + ", " + pollJob("Scorecard analysis", "failure", 600, 1), code: ciOK,
			want: "ok\nwarning: Scorecard analysis (failure) https://github.com/o/r/actions/runs/600/job/1 is red on main, which does not require it" +
				"\nwarning: Scorecard (failure) https://github.com/o/r/actions/runs/600 is red on main, which does not require it"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := &mainPoll{sha: pollSHA, base: "main", req: []requiredCheck{{context: "test"}}, want: []string{pollFlow}}
			r, err := p.read(mainObjects(t, "["+c.runs+"]"), mainObjects(t, "["+c.items+"]"), 0)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			end, err := p.verdict(r, 0)
			if err != nil {
				t.Fatalf("verdict: %v", err)
			}
			if got := mainPrinted(p, r, end); end.code != c.code || got != c.want {
				t.Errorf("exit %d, %q; want exit %d, %q", end.code, got, c.code, c.want)
			}
		})
	}
}

// If nextPoll stopped doubling, passed the cap, or kept the long gap after a run started or ended,
// this goes red. The wants are python3's next_poll on the same reads (poll 10, cap 60), each state
// standing for what ci_state gave.
func TestNextPollDoublesToTheCapAndDropsBackOnAChange(t *testing.T) {
	a, b := []ciRow{{"1", "queued", "None"}}, []ciRow{{"1", "completed", "success"}}
	pace, last, before := mainPace{poll: 10, cap: 60}, 10.0, []ciRow(nil)
	var got []float64
	for _, now := range [][]ciRow{a, a, a, a, a, a, b, b, b} {
		last, before = pace.nextPoll(last, before, now), now
		got = append(got, last)
	}
	if want := []float64{10, 20, 40, 60, 60, 60, 10, 20, 40}; !slices.Equal(got, want) {
		t.Errorf("gaps %v; want %v", got, want)
	}
	if got := (mainPace{poll: 10, cap: 4}).nextPoll(10, a, a); got != 10 {
		t.Errorf("with the cap under poll: %v; want 10", got)
	}
}

// If ciState stopped sorting, or named a row by another field than Python's id, else html_url, else
// name, or printed one unlike Python's str(), this goes red. The wants are python3's ci_state on the
// same runs and checks.
func TestCIStateSortsAsPython(t *testing.T) {
	runs := mainObjects(t, `[{"id": 20, "status": "completed", "conclusion": "success"},
		{"id": 3, "status": "queued", "conclusion": null},
		{"id": 0, "html_url": "https://x/b", "status": "completed", "conclusion": "failure"},
		{"name": "Zed", "status": "in_progress"},
		{"id": 1.5, "status": "completed", "conclusion": "neutral"}]`)
	items := mainObjects(t, `[{"html_url": "https://x/a", "name": "lint", "status": "completed", "conclusion": "success"},
		{"name": "build", "status": "completed", "conclusion": "skipped"},
		{"id": true, "status": "completed", "conclusion": "success"},
		{}]`)
	want := []ciRow{
		{"1.5", "completed", "neutral"}, {"20", "completed", "success"}, {"3", "queued", "None"},
		{"None", "None", "None"}, {"True", "completed", "success"}, {"Zed", "in_progress", "None"},
		{"build", "completed", "skipped"}, {"https://x/a", "completed", "success"}, {"https://x/b", "completed", "failure"},
	}
	if got := ciState(runs, items); !slices.Equal(got, want) {
		t.Errorf("ciState:\n got %q\nwant %q", got, want)
	}
}

// If byRule let a check from another app answer a required check bound to one, matched the app by
// type rather than by Python's == (15368.0 is 15368), stopped taking -1 as no app, or dropped a run
// from rest, this goes red. The wants are python3's by_rule on the same checks and run.
func TestByRuleSplitsAsPython(t *testing.T) {
	items := mainObjects(t, `[{"name": "test", "app": {"id": 99}, "status": "completed", "conclusion": "success"},
		{"name": "lint", "app": {"id": 15368}, "status": "completed", "conclusion": "success"},
		{"name": "docs", "status": "completed", "conclusion": "success"}]`)
	runs := mainObjects(t, `[{"id": 1, "name": "CI", "path": ".github/workflows/ci.yml@refs/heads/main", "status": "completed"}]`)
	cases := []struct {
		req                []requiredCheck
		mine, rest, absent []string
	}{
		{req: []requiredCheck{{"test", Int("15368")}, {"lint", Int("15368")}, {"docs", nil}},
			mine: []string{"lint", "docs"}, rest: []string{"test", "CI"}, absent: []string{"test"}},
		{req: []requiredCheck{{"test", Int("-1")}, {"lint", 15368.0}},
			mine: []string{"test", "lint"}, rest: []string{"docs", "CI"}},
		{mine: []string{"test", "lint", "docs", "CI"}},
	}
	names := func(rs []*Object) []string {
		var out []string
		for _, r := range rs {
			out = append(out, Str(pyGet(r, "name")))
		}
		return out
	}
	for _, c := range cases {
		mine, rest, absent, err := byRule(c.req, runs, items)
		if err != nil || !slices.Equal(names(mine), c.mine) || !slices.Equal(names(rest), c.rest) || !slices.Equal(absent, c.absent) {
			t.Errorf("byRule(%v) = %q, %q, %q, %v; want %q, %q, %q", c.req, names(mine), names(rest), absent, err, c.mine, c.rest, c.absent)
		}
	}
	if path, err := runPath(runs[0]); path != pollFlow || err != nil {
		t.Errorf("runPath = %q, %v; want %q", path, err, pollFlow)
	}
}

// If pyLE compared attempts by type or text, pyD rounded a float attempt rather than cutting it, or
// pyEq told True, 1 and 1.0 apart or called NaN equal to itself, this goes red. The wants are
// python3's <=, "%d" % and == on the same values; "error" is where python3 raised.
func TestMainPollValuesMatchPython(t *testing.T) {
	nan := math.NaN()
	for _, c := range []struct {
		a, b any
		want string
	}{{Int("2"), 1.5, "false"}, {true, Int("1"), "true"}, {Int("0"), Int("1"), "true"}, {Int("2"), Int("2"), "true"},
		{Int("3"), Int("2"), "false"}, {"2", Int("1"), "error"}} {
		le, err := pyLE(c.a, c.b)
		got := map[bool]string{false: "false", true: "true"}[le]
		if err != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("pyLE(%s, %s) = %s; want %s", Repr(c.a), Repr(c.b), got, c.want)
		}
	}
	for _, c := range []struct {
		v    any
		want string
	}{{Int("3"), "3"}, {2.7, "2"}, {-0.5, "0"}, {-2.5, "-2"}, {true, "1"}, {"x", "error"}, {math.Inf(1), "error"}} {
		got, err := pyD(c.v)
		if err != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("pyD(%s) = %s; want %s", Repr(c.v), got, c.want)
		}
	}
	for _, c := range []struct {
		a, b any
		want bool
	}{{Int("1"), 1.0, true}, {true, Int("1"), true}, {"1", Int("1"), false}, {nan, nan, false}, {nil, nil, true},
		{Int("-1"), -1.0, true}, {Int("15368"), 15368.5, false}} {
		if got := pyEq(c.a, c.b); got != c.want {
			t.Errorf("pyEq(%s, %s) = %v; want %v", Repr(c.a), Repr(c.b), got, c.want)
		}
	}
}
