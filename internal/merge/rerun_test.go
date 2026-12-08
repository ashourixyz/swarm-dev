package merge

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants below are python3 3.14's: the Python ci_gate main (`main o/r <sha> main 7 3 60 0.01 0`) on a stub
// gh that answers each read's runs and check runs from a list, one entry a read, the last again once
// all are used. The base requires no check and the commit has no workflow folder, so every check and
// run decides, and main ends at the first read that leaves nothing waiting. The poll wants are each
// read's wait and held as main_wait had them when it slept, from a second run with next_poll wrapped
// to print them. The PR shows the answers, the stub and both runs.

const (
	run11 = "https://github.com/o/r/actions/runs/11"
	run22 = "https://github.com/o/r/actions/runs/22"
	at1   = "2026-12-06T10:00:00Z"
	at2   = "2026-12-06T10:20:00Z"
	// rerunSecs is main's <secs> in every case: the fresh wait a rerun that starts gives.
	rerunSecs = 60
	// maxReads is how many reads drive makes before it stops, which only a wait that runs out reaches.
	maxReads = 10
)

// wfRun is workflow run id (11 is CI, 22 is Lint) as GitHub's runs API lists it: conclusion "" is null.
func wfRun(id, attempt int, status, conclusion string) string {
	name := map[int]string{11: "CI", 22: "Lint"}[id]
	return fmt.Sprintf(`{"id": %d, "name": %q, "path": ".github/workflows/%s.yml", "head_sha": "x", "event": "push",`+
		` "status": %q, "conclusion": %s, "run_attempt": %d, "html_url": "%s/actions/runs/%d"}`,
		id, name, strings.ToLower(name), status, orNull(conclusion), attempt, "https://github.com/o/r", id)
}

// checkRun is a check run as GitHub's check-runs API lists it: conclusion or at "" is null.
func checkRun(name, url, status, conclusion, at string) string {
	return fmt.Sprintf(`{"name": %q, "status": %q, "conclusion": %s, "html_url": %q, "completed_at": %s, "app": {"id": 15368}}`,
		name, status, orNull(conclusion), url, orNull(at))
}

// orNull is s as a JSON string, or null for "".
func orNull(s string) string {
	if s == "" {
		return "null"
	}
	return fmt.Sprintf("%q", s)
}

// list is a JSON list of items.
func list(items ...string) string { return "[" + strings.Join(items, ", ") + "]" }

// rerunAnswers is one read: the commit's workflow runs and its check runs, each a JSON list.
type rerunAnswers struct{ runs, items string }

// The reads several cases share: run 11 red with its test check, and both green after a rerun.
var (
	red11 = rerunAnswers{list(wfRun(11, 1, "completed", "failure")),
		list(checkRun("test", run11+"/job/101", "completed", "failure", at1))}
	green11 = rerunAnswers{list(wfRun(11, 2, "completed", "success")),
		list(checkRun("test", run11+"/job/103", "completed", "success", at2))}
)

// The rerun answers: one that starts, a transient failure and a refusal, as gh prints them.
var (
	rerunOK   = answered("")
	rerun502  = failed(1, "HTTP 502: Bad Gateway\n")
	rerun403  = failed(1, "HTTP 403: Resource not accessible by integration\n")
	rerunCall = func(id string) string { return "gh run rerun " + id + " --failed --repo o/r" }
)

// rerunTrace is one read that did not end the wait: its wait lines and the reds held.
type rerunTrace struct{ wait, held []string }

// rerunCase is a run of main on its answers, and what python3 made of it.
type rerunCase struct {
	name    string
	answers []rerunAnswers
	said    map[string][]iface.GhResult // each rerun's answers by run id, in order, the last again
	want    string                      // what main printed
	calls   []string                    // main's gh run rerun calls
	polls   []rerunTrace
}

// rerunHost answers gh run rerun <id> --failed --repo o/r from said, as the PR's stub gh does, and logs
// each call. It fails the test on any other call.
type rerunHost struct {
	t     *testing.T
	said  map[string][]iface.GhResult
	used  map[string]int
	calls []string
}

func (h *rerunHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, "gh "+strings.Join(args, " "))
	if len(args) != 6 || args[0] != "run" || args[1] != "rerun" || args[3] != "--failed" || args[4] != "--repo" || args[5] != "o/r" {
		h.t.Errorf("gh ran %q, which is no rerun", args)
		return failed(1, "no recorded answer")
	}
	said, ok := h.said[args[2]]
	if !ok {
		h.t.Errorf("gh reran run %q, which has no recorded answer", args[2])
		return failed(1, "no recorded answer")
	}
	n := h.used[args[2]]
	h.used[args[2]]++
	return said[min(n, len(said)-1)]
}

// driven is what drive saw: what main would print ("" when the reads ran out first), the error behind
// an error line, each read that did not end the wait, the gh calls, and the reruns.
type driven struct {
	end   string
	err   error
	polls []rerunTrace
	calls []string
	r     *reruns
}

// drive reads c's answers as main_wait's loop does with nothing required, nothing expected and no
// grace: mainPoll's read, then step, then verdict. It ends on a refusal's red line, an error, or the
// line verdict ends the wait on: ok with its flaky lines, or red_line on its red, failed and under.
// Past c's answers it reads the last again.
func drive(t *testing.T, c rerunCase) driven {
	t.Helper()
	host := &rerunHost{t: t, said: c.said, used: map[string]int{}}
	p := &mainPoll{sha: "x", base: "main"}
	r := p.newReruns(Deps{Host: host, Now: func() time.Time { return time.Unix(1000, 0) }}, "o/r", rerunSecs)
	d := driven{r: r}
	for n := 0; n < maxReads && d.end == ""; n++ {
		a := c.answers[min(n, len(c.answers)-1)]
		read, err := p.read(mainObjects(t, a.runs), mainObjects(t, a.items), 0)
		var step rerunPoll
		if err == nil {
			step, err = r.step(context.Background(), read, 0)
		}
		var end mainEnd
		if err == nil && step.refused == "" {
			end, err = p.verdict(read, 0)
		}
		switch {
		case err != nil:
			d.end, d.err = "error "+err.Error(), err
		case step.refused != "":
			d.end = step.refused
		case end.code == ciRed:
			d.end = redLine(end.red, redNotes{failed: end.failed, under: end.under})
		case end.code == ciOK:
			d.end = end.ok
		default:
			d.polls = append(d.polls, rerunTrace{wait: end.wait, held: r.held})
		}
	}
	d.calls = host.calls
	return d
}

// check drives c and compares what main printed, its rerun calls and each read's wait and held lines.
func (c rerunCase) check(t *testing.T) {
	t.Helper()
	d := drive(t, c)
	if d.end != c.want {
		t.Errorf("%s: drive ended\n%s\nwant python3's\n%s", c.name, d.end, c.want)
	}
	if !slices.Equal(d.calls, c.calls) {
		t.Errorf("%s: gh calls %q, want python3's %q", c.name, d.calls, c.calls)
	}
	if !slices.EqualFunc(d.polls, c.polls, func(a, b rerunTrace) bool {
		return slices.Equal(a.wait, b.wait) && slices.Equal(a.held, b.held)
	}) {
		t.Errorf("%s: polls\n%q\nwant python3's\n%q", c.name, d.polls, c.polls)
	}
}

// failure and suffix build wait and held lines: a check's red line as judge writes it, and with s after.
func failure(name, url string) string { return name + " (failure) " + url }

func suffix(s string, lines ...string) []string { return suffixed(lines, s) }

// Each run is rerun once. If step reruns a run already rerun, or stops keeping a rerun run in again, or
// a red check its rerun made stale in stale, so that read shows them "rerun requested" until they
// change, this goes red: the first case then ends red on the stale reds, and the second reruns run 11
// again.
func TestRerunEachRunOnce(t *testing.T) {
	both := rerunAnswers{list(wfRun(11, 1, "completed", "failure"), wfRun(22, 1, "completed", "failure")),
		list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("lint", run22+"/job/201", "completed", "failure", at1))}
	three := list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("vet", run11+"/job/102", "completed", "failure", at1),
		checkRun("lint", run22+"/job/201", "completed", "failure", at1))
	for _, c := range []rerunCase{{
		name: "one rerun per run",
		answers: []rerunAnswers{
			{list(wfRun(11, 1, "completed", "failure"), wfRun(22, 1, "completed", "failure")), three},
			{list(wfRun(11, 2, "in_progress", ""), wfRun(22, 1, "completed", "failure")), three},
			{list(wfRun(11, 2, "completed", "success"), wfRun(22, 2, "completed", "success")),
				list(checkRun("test", run11+"/job/103", "completed", "success", at2), checkRun("vet", run11+"/job/104", "completed", "success", at2),
					checkRun("lint", run22+"/job/202", "completed", "success", at2))},
		},
		said:  map[string][]iface.GhResult{"11": {rerunOK}, "22": {rerunOK}},
		want:  "ok\nflaky 11 1 test; vet; CI\nflaky 22 1 lint; Lint",
		calls: []string{rerunCall("11"), rerunCall("22")},
		polls: []rerunTrace{
			{wait: suffix(", rerun", failure("test", run11+"/job/101"), failure("vet", run11+"/job/102"),
				failure("lint", run22+"/job/201"), failure("CI", run11), failure("Lint", run22))},
			{wait: []string{"test (rerun requested)", "vet (rerun requested)", "lint (rerun requested)", "CI (in_progress)", "Lint (rerun requested)"}},
		},
	}, {
		name: "the rerun failed too",
		answers: []rerunAnswers{both, {list(wfRun(11, 2, "completed", "failure"), wfRun(22, 2, "in_progress", "")),
			list(checkRun("test", run11+"/job/103", "completed", "failure", at2), checkRun("lint", run22+"/job/201", "completed", "failure", at1))}},
		said: map[string][]iface.GhResult{"11": {rerunOK}, "22": {rerunOK}},
		want: "red test (failure) https://github.com/o/r/actions/runs/11/job/103; CI (failure) https://github.com/o/r/actions/runs/11\n" +
			"note: Run 11's failed jobs were rerun once, and the rerun failed too; A rerun of run 22's failed jobs is under way",
		calls: []string{rerunCall("11"), rerunCall("22")},
		polls: []rerunTrace{{wait: suffix(", rerun", failure("test", run11+"/job/101"), failure("lint", run22+"/job/201"),
			failure("CI", run11), failure("Lint", run22))}},
	}} {
		c.check(t)
	}
}

// A red waits while its run is still going ('finishing before its rerun'), and is held, so a wait that
// runs out first ends red. If step reruns a run that has not finished, or stops holding its reds, this
// goes red.
func TestRerunHoldsARunStillGoing(t *testing.T) {
	going := rerunAnswers{list(wfRun(11, 1, "in_progress", "")),
		list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("build", run11+"/job/102", "in_progress", "", ""))}
	heldPoll := rerunTrace{
		wait: []string{"build (in_progress)", "CI (in_progress)", failure("test", run11+"/job/101") + ", finishing before its rerun"},
		held: []string{failure("test", run11+"/job/101")},
	}
	rerunCase{
		name: "held",
		answers: []rerunAnswers{going,
			{list(wfRun(11, 1, "completed", "failure")),
				list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("build", run11+"/job/102", "completed", "success", at1))},
			{list(wfRun(11, 2, "completed", "success")),
				list(checkRun("test", run11+"/job/103", "completed", "success", at2), checkRun("build", run11+"/job/102", "completed", "success", at1))},
		},
		said:  map[string][]iface.GhResult{"11": {rerunOK}},
		want:  "ok\nflaky 11 1 test; CI",
		calls: []string{rerunCall("11")},
		polls: []rerunTrace{heldPoll, {wait: suffix(", rerun", failure("test", run11+"/job/101"), failure("CI", run11))}},
	}.check(t)

	// main with <secs> 0.5 read this until the time ran out (3 or 4 reads, by the stub's speed), then
	// ended on the timeout's red line (the Python ci_gate's lines 1032-1033), which with no run rerun is
	// red_line(held, [], []).
	d := drive(t, rerunCase{answers: []rerunAnswers{going}, said: map[string][]iface.GhResult{}})
	if d.end != "" || len(d.calls) != 0 || len(d.polls) != maxReads || !slices.Equal(d.polls[0].held, heldPoll.held) {
		t.Fatalf("held until the wait ends: drive ended %q after %d reads, calls %q", d.end, len(d.polls), d.calls)
	}
	if got, want := redLine(d.r.held, redNotes{}), "red test (failure) https://github.com/o/r/actions/runs/11/job/101"; got != want {
		t.Errorf("held until the wait ends: the timeout's line %q, want python3's %q", got, want)
	}
}

// A transient gh error on a rerun is a missed poll that holds the reds, and readTries of them in a row
// end the wait in an Err; a rerun that starts ends the row. If a transient failure ended the wait as a
// refusal does, or never ended it, or a rerun that starts left the count where it was, this goes red.
func TestRerunTransientFailures(t *testing.T) {
	failed11 := "a rerun failed: gh run rerun 11 --failed --repo o/r: HTTP 502: Bad Gateway"
	missed11 := rerunTrace{
		wait: append([]string{failed11}, suffix(", rerun", failure("test", run11+"/job/101"), failure("CI", run11))...),
		held: []string{failure("test", run11+"/job/101"), failure("CI", run11)},
	}
	started11 := rerunTrace{wait: suffix(", rerun", failure("test", run11+"/job/101"), failure("CI", run11))}
	red22 := rerunAnswers{list(wfRun(11, 2, "in_progress", ""), wfRun(22, 1, "completed", "failure")),
		list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("lint", run22+"/job/201", "completed", "failure", at1))}
	lines22 := suffix(", rerun", failure("lint", run22+"/job/201"), failure("Lint", run22))
	missed22 := rerunTrace{
		wait: append([]string{"test (rerun requested)", "CI (in_progress)", "a rerun failed: gh run rerun 22 --failed --repo o/r: HTTP 502: Bad Gateway"}, lines22...),
		held: []string{failure("lint", run22+"/job/201"), failure("Lint", run22)},
	}
	for _, c := range []rerunCase{{
		name:    "a transient failure",
		answers: []rerunAnswers{red11, red11, green11},
		said:    map[string][]iface.GhResult{"11": {rerun502, rerunOK}},
		want:    "ok\nflaky 11 1 test; CI",
		calls:   []string{rerunCall("11"), rerunCall("11")},
		polls:   []rerunTrace{missed11, started11},
	}, {
		name:    "three transient failures in a row",
		answers: []rerunAnswers{red11},
		said:    map[string][]iface.GhResult{"11": {rerun502}},
		want:    "error gh run rerun 11 --failed --repo o/r: HTTP 502: Bad Gateway (3 reruns in a row failed)",
		calls:   []string{rerunCall("11"), rerunCall("11"), rerunCall("11")},
		polls:   []rerunTrace{missed11, missed11},
	}, {
		name: "a rerun that starts ends the row",
		answers: []rerunAnswers{red11, red11, red11, red22, red22, red22,
			{list(wfRun(11, 2, "completed", "success"), wfRun(22, 2, "completed", "success")),
				list(checkRun("test", run11+"/job/103", "completed", "success", at2), checkRun("lint", run22+"/job/202", "completed", "success", at2))}},
		said:  map[string][]iface.GhResult{"11": {rerun502, rerun502, rerunOK}, "22": {rerun502, rerun502, rerunOK}},
		want:  "ok\nflaky 11 1 test; CI\nflaky 22 1 lint; Lint",
		calls: []string{rerunCall("11"), rerunCall("11"), rerunCall("11"), rerunCall("22"), rerunCall("22"), rerunCall("22")},
		polls: []rerunTrace{missed11, missed11, started11, missed22, missed22,
			{wait: append([]string{"test (rerun requested)", "CI (in_progress)"}, lines22...)}},
	}} {
		c.check(t)
	}
	d := drive(t, rerunCase{answers: []rerunAnswers{red11}, said: map[string][]iface.GhResult{"11": {rerun502}}})
	if !isErr(d.err) {
		t.Errorf("three transient failures in a row: the error %v is no Err, as Python's raise Err is", d.err)
	}
}

// A rerun gh refuses ends the wait red, its note saying why, and naming the runs whose rerun started
// before it. If a refusal were a missed poll, or its note left out the runs under way, this goes red.
func TestRerunRefused(t *testing.T) {
	refused := "HTTP 403: Resource not accessible by integration"
	for _, c := range []rerunCase{{
		name:    "a refusal",
		answers: []rerunAnswers{red11},
		said:    map[string][]iface.GhResult{"11": {rerun403}},
		want: "red test (failure) https://github.com/o/r/actions/runs/11/job/101; CI (failure) https://github.com/o/r/actions/runs/11\n" +
			"note: A rerun of run 11's failed jobs was refused: gh run rerun 11 --failed --repo o/r: " + refused,
		calls: []string{rerunCall("11")},
	}, {
		name: "a refusal after a rerun started",
		answers: []rerunAnswers{{list(wfRun(11, 1, "completed", "failure"), wfRun(22, 1, "completed", "failure")),
			list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("lint", run22+"/job/201", "completed", "failure", at1))}},
		said: map[string][]iface.GhResult{"11": {rerunOK}, "22": {rerun403}},
		want: "red test (failure) https://github.com/o/r/actions/runs/11/job/101; lint (failure) https://github.com/o/r/actions/runs/22/job/201;" +
			" CI (failure) https://github.com/o/r/actions/runs/11; Lint (failure) https://github.com/o/r/actions/runs/22\n" +
			"note: A rerun of run 22's failed jobs was refused: gh run rerun 22 --failed --repo o/r: " + refused +
			"; A rerun of run 11's failed jobs is under way",
		calls: []string{rerunCall("11"), rerunCall("22")},
	}} {
		c.check(t)
	}
}

// Only a red whose every check is an Actions run's is rerun. If step reran run 11 beside a red check
// whose URL names no run, this goes red.
func TestRerunOnlyWhenEveryRedIsFromARun(t *testing.T) {
	rerunCase{
		name: "a red from outside Actions",
		answers: []rerunAnswers{{list(wfRun(11, 1, "completed", "failure")),
			list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("ext", "https://example.com/checks/9", "completed", "failure", at1))}},
		said: map[string][]iface.GhResult{"11": {rerunOK}},
		want: "red test (failure) https://github.com/o/r/actions/runs/11/job/101; ext (failure) https://example.com/checks/9;" +
			" CI (failure) https://github.com/o/r/actions/runs/11",
	}.check(t)
}

// A rerun that starts gives the wait a fresh secs from when it started, as line 1015 of the Python ci_gate had it: end =
// time.time() + secs, read after each one; a read that starts none leaves the end as it was. If step
// kept the old end, or read the clock once before its reruns, this goes red.
func TestRerunGivesAFreshWait(t *testing.T) {
	clock := []int64{100, 130}
	d := Deps{Host: &rerunHost{t: t, said: map[string][]iface.GhResult{"11": {rerunOK}, "22": {rerunOK}}, used: map[string]int{}},
		Now: func() time.Time { s := clock[0]; clock = clock[1:]; return time.Unix(s, 0) }}
	p := &mainPoll{sha: "x", base: "main"}
	r := p.newReruns(d, "o/r", rerunSecs)
	both := rerunAnswers{list(wfRun(11, 1, "completed", "failure"), wfRun(22, 1, "completed", "failure")),
		list(checkRun("test", run11+"/job/101", "completed", "failure", at1), checkRun("lint", run22+"/job/201", "completed", "failure", at1))}
	for _, c := range []struct {
		name      string
		end, want float64
	}{
		{"two reruns that start at 100 and 130", 50, 130 + rerunSecs},
		{"a read that starts no rerun", 190, 190},
	} {
		read, err := p.read(mainObjects(t, both.runs), mainObjects(t, both.items), 0)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.step(context.Background(), read, c.end); err != nil || got.end != c.want {
			t.Errorf("%s: end %v (%v), want %v", c.name, got.end, err, c.want)
		}
	}
}

// The wants are python3's red_line on the same lists. If redLine dropped a note, put them in another
// order or wrote a note line with nothing to say, this goes red.
func TestRedLineNotes(t *testing.T) {
	refused := "A rerun of run 55's failed jobs was refused: x"
	for _, c := range []struct {
		red  []string
		n    redNotes
		want string
	}{
		{[]string{"a (failure) u", "b (cancelled) v"}, redNotes{failed: []string{"11", "22"}, refused: refused, under: []string{"33", "44"}},
			"red a (failure) u; b (cancelled) v\nnote: Run 11's failed jobs were rerun once, and the rerun failed too;" +
				" Run 22's failed jobs were rerun once, and the rerun failed too; A rerun of run 55's failed jobs was refused: x;" +
				" A rerun of run 33's failed jobs is under way; A rerun of run 44's failed jobs is under way"},
		{[]string{"a (failure) u"}, redNotes{}, "red a (failure) u"},
		{nil, redNotes{under: []string{"7"}}, "red \nnote: A rerun of run 7's failed jobs is under way"},
	} {
		if got := redLine(c.red, c.n); got != c.want {
			t.Errorf("redLine(%q, %+v) = %q, want python3's %q", c.red, c.n, got, c.want)
		}
	}
}
