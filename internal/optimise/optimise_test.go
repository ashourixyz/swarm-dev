package optimise

import (
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

// at is a time minutes before testNow, as events.tsv writes it.
func at(minutesAgo int) string {
	return testNow.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
}

func lines(fs []Finding) string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = Line(i+1, f)
	}
	return strings.Join(out, "\n")
}

// If the clash hold's minutes, its split into list files and the rest, or its fix for a file many
// stories add to, change, this goes red.
func TestClashFindings(t *testing.T) {
	ev := strings.Join([]string{
		at(600) + "\thold\ta\tp\tok (clashes with x (building) on docs/port/env.tsv:rows; starts once that PR merges) ~~ version=1",
		at(500) + "\tstory\ta\tp\tok",
		at(400) + "\thold\tb\tp\tok (clashes with x (building) on bin/swarm.sh:CONFIG_KEYS and docs/port/env.tsv:other)",
		at(300) + "\tstory\tb\tp\tok",
		at(300) + "\thold\tc\tp\tok (clashes with y (building) on bin/swarm.sh:CONFIG_KEYS)",
		at(290) + "\tstory\tc\tp\tok",
		at(280) + "\thold\td\tp\tok (clashes with y (building) on bin/swarm.sh:dispatch)",
		at(270) + "\tstory\td\tp\tok",
		at(200) + "\thold\te\tp\tok (the give-up rule)",
		at(100) + "\tstory\te\tp\tok",
		at(95) + "\thold\tg\tp\tok (clashes with y on docs/port/env.tsv:a and docs/port/env.tsv:b)",
		at(92) + "\tstory\tg\tp\tok",
		at(89) + "\thold\tm\tp\tok (clashes with y on Makefile:test and both)",
		at(88) + "\tstory\tm\tp\tok",
		at(87) + "\thold\tq\tp\tok (clashes with y on docs/port/env.tsv and Makefile)",
		at(86) + "\tstory\tq\tp\tok",
		at(85) + "\thold\tr\tp\tok (clashes with y on Dockerfile)",
		at(83) + "\tstory\tr\tp\tok",
		at(90) + "\thold\tf\tp\tok (clashes with y on lib.sh:x)",
		at(80) + "\tdrop\tf\tp\tok (gone)",
	}, "\n") + "\n"
	got := lines(clashFindings(parseEvents([]byte(ev)), testNow.Add(-24*time.Hour), map[string]bool{"Dockerfile": true}))
	want := strings.Join([]string{
		"1. clashes: bin/swarm.sh:CONFIG_KEYS held 2 stories 110 min in 2 clash holds in 30 days; 3 stories in all were held on bin/swarm.sh. Fix: give each entry of bin/swarm.sh a file of its own in a folder, as the Go port registers each command from its own file.",
		"2. clashes: docs/port/env.tsv held 2 stories 103 min in 2 clash holds in 30 days; it is a list file swarm.sh merge already unions, so the holds bought nothing. Fix: count no clash between two stories whose only shared touches are list files merge unions.",
		"3. clashes: bin/swarm.sh:dispatch held 1 story 10 min in 1 clash hold in 30 days; 3 stories in all were held on bin/swarm.sh. Fix: give each entry of bin/swarm.sh a file of its own in a folder, as the Go port registers each command from its own file.",
		"4. clashes: Dockerfile held 1 story 2 min in 1 clash hold in 30 days. Fix: split Dockerfile along the part these stories share, so each names a part of its own.",
		"5. clashes: Makefile:test held 1 story 1 min in 1 clash hold in 30 days. Fix: split Makefile along the part these stories share, so each names a part of its own.",
	}, "\n")
	if got != want {
		t.Errorf("clash findings:\n%s\nwant:\n%s", got, want)
	}
	if got := clashFindings(parseEvents([]byte(ev)), testNow, nil); len(got) != 0 {
		t.Errorf("holds before the window: %v, want none", got)
	}
}

// If a false merge hold stops being one merged by hand after asking for the PR's answer with no
// commit after the hold, or a hold the builder answered with a commit, one swarm.sh merge later passed,
// one whose PR is unknown or a gate that asks for no answer counts as false, this goes red.
func TestHoldFindings(t *testing.T) {
	held := "held: s (dropped base lines: 1, first a: b); the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand ~~ hold=dropped-lines version=1"
	pr := func(n string) string { return "https://github.com/o/r/pull/" + n }
	ev := strings.Join([]string{
		at(310) + "\treview\ta\tp\tok (" + pr("1") + " https://github.com/old/r/pull/1) ~~ round=1",
		at(300) + "\tmerge\ta\tp\t" + held,
		at(290) + "\tmerge\ta\tp\t" + held,
		at(240) + "\treconcile\ta\tp\tok (finished by its PR) ~~ version=1",
		at(230) + "\treview\te\tp\tok (" + pr("5") + ")",
		at(220) + "\tmerge\te\tp\t" + held,
		at(210) + "\treconcile\te\tp\tok (finished by its PR)",
		at(200) + "\tmerge\tb\tp\t" + held,
		at(190) + "\tmerge\tb\tp\tok ~~ version=1",
		at(180) + "\treconcile\tb\tp\tok (finished by its PR)",
		at(170) + "\treview\th\tp\tok (" + pr("8") + ")",
		at(165) + "\tmerge\th\tp\t" + held,
		at(160) + "\treconcile\th\tp\tok (finished) ~~ version=1",
		at(160) + "\treview\tn\tp\tok (" + pr("6") + " https://github.com/o/other/pull/6)",
		at(150) + "\tmerge\tn\tp\t" + held,
		at(140) + "\treconcile\tn\tp\tok (finished by its PR)",
		at(140) + "\treview\tk\tp\tok (" + pr("9") + ")",
		at(130) + "\tmerge\tk\tp\t" + held,
		at(125) + "\treconcile\tk\tp\tok (reopened)",
		at(110) + "\tmerge\tk\tp\t" + held,
		at(100) + "\treconcile\tk\tp\tok (finished by its PR)",
		at(100) + "\tmerge\tc\tp\theld: c (protected path: x) ~~ hold=protected",
		at(99) + "\treview\tw\tp\tok (" + pr("10") + ")",
		at(98) + "\tmerge\tw\tp\t" + held,
		at(97) + "\treconcile\tw\tp\tok (finished by its PR)",
		at(96) + "\tmerge\tw\tp\tok ~~ version=1",
		at(90) + "\treconcile\tc\tp\tok (finished by its PR)",
	}, "\n") + "\n"
	last := map[string]time.Time{pr("1"): testNow.Add(-400 * time.Minute), pr("5"): testNow.Add(-215 * time.Minute), pr("8"): testNow.Add(-400 * time.Minute), pr("6"): testNow.Add(-400 * time.Minute), pr("7"): testNow.Add(-400 * time.Minute),
		pr("9"): testNow.Add(-115 * time.Minute), pr("10"): testNow.Add(-400 * time.Minute)} // after k's first hold, which its reopen ended, and before its second
	got := lines(holdFindings(parseEvents([]byte(ev)), testNow.Add(-24*time.Hour), last))
	want := "1. holds: 3 of 7 dropped-lines holds that ended in 30 days ended in a hand merge after the PR's answer, with no commit after the hold, so the user ruled them false; they waited 75 min. Fix: read those PRs' answers for what the dropped-lines check flags that it should pass, and fix the check."
	if got != want {
		t.Errorf("hold findings:\n%s\nwant:\n%s", got, want)
	}
	var prs []string
	for _, h := range HoldCases([]byte(ev), testNow) {
		prs = append(prs, h.Slug+"="+h.PR+strings.Join(h.Aliases, "+"))
	}
	if got := strings.Join(prs, " "); got != "a="+pr("1")+"https://github.com/old/r/pull/1 e="+pr("5")+" h="+pr("8")+" n= k="+pr("9") {
		t.Errorf("HoldCases: %s", got)
	}
}

// If the local finding drops its CI time, its gap rule or its number of runs, or counts a file CI did
// not time, this goes red.
func TestLocalFindings(t *testing.T) {
	runs := []testRun{
		{filter: "tests/a_test.sh", seconds: 600}, {filter: "tests/a_test.sh", seconds: 400},
		{filter: "tests/b_test.sh", seconds: 100},             // under the gap
		{filter: "tests/c_test.sh", seconds: 900},             // CI never timed it
		{filter: "tests/a_test.sh", seconds: 5000, status: 1}, // red: not a time
	}
	ci := CI{Slowest: Run{ID: 9}, Files: map[string]float64{"tests/a_test.sh": 50, "tests/b_test.sh": 40}}
	got := lines(localFindings(runs, ci))
	want := "1. local tests: tests/a_test.sh takes 500 s locally (the median of 2 runs) against 50 s in CI run 9, 10.0 times as long. Fix: run the tests where CI runs them, such as a Linux container with CI's tools, or let CI be the gate."
	if got != want {
		t.Errorf("local findings:\n%s\nwant:\n%s", got, want)
	}
	// Seven files with gaps: the five that cost the most minutes, worst first.
	many, files := []testRun{}, map[string]float64{}
	for i := 1; i <= 7; i++ {
		f := "tests/" + string(rune('a'+i)) + "_test.sh"
		files[f] = 10
		many = append(many, testRun{filter: f, seconds: float64(100 * i)})
	}
	var kept []string
	for _, f := range localFindings(many, CI{Files: files}) {
		kept = append(kept, f.Touches[0])
	}
	if got := strings.Join(kept, " "); got != "tests/h_test.sh tests/g_test.sh tests/f_test.sh tests/e_test.sh tests/d_test.sh" {
		t.Errorf("seven gaps kept %s, want the five worst, worst first", got)
	}
}

// If test-runs.tsv's reader takes a start line, an interrupted run, a torn last line or a run before
// the window, this goes red.
func TestParseTestRuns(t *testing.T) {
	end := strings.Join([]string{at(60), at(50), "42", "1", "tests/a_test.sh", "story/x", "1.0", "4", "0", "0", "123"}, "\t")
	start := strings.Join([]string{at(60), "", "", "1", "tests/a_test.sh", "story/x", "1.0", "4", "0", "", "123"}, "\t")
	stopped := strings.Join([]string{at(60), at(50), "42", "1", "tests/a_test.sh", "story/x", "1.0", "4", "0", "143", "123"}, "\t")
	old := strings.Join([]string{at(9000), at(8990), "42", "1", "tests/a_test.sh", "story/x", "1.0", "4", "0", "0", "123"}, "\t")
	got := parseTestRuns([]byte(start+"\n"+end+"\n"+stopped+"\n"+old+"\n"+end), testNow.Add(-24*time.Hour))
	if len(got) != 1 || got[0].seconds != 42 || got[0].branch != "story/x" {
		t.Errorf("parseTestRuns: %+v, want the one ended run", got)
	}
}

// If a setting suggestion stops naming its value, the suggested one or the numbers behind it, or
// suggests codex = off with no review bot, this goes red.
func TestSettingFindings(t *testing.T) {
	var runs []testRun
	for _, s := range []float64{1500, 1800, 2400, 2500, 2600} {
		runs = append(runs, testRun{branch: "story/x", filter: "3", seconds: s})
	}
	runs = append(runs, testRun{branch: "main", filter: "all", seconds: 9000})
	ci := CI{Read: true, PRsRead: 10, BotPRs: 6}
	for i, m := range []float64{40, 42, 44} {
		ci.Runs = append(ci.Runs, Run{Head: string(rune('a' + i)), Event: "pull_request", Conclusion: "success", Minutes: m})
	}
	settings := map[string]string{"codex": "on", "queue_minutes": "30", "stall_minutes": "30"}
	got := lines(settingFindings(settings, runs, ci))
	want := strings.Join([]string{
		"1. settings: codex is on, but a review bot reviewed 6 of 10 recent merged PRs, so codex reviews what the bot already does. Fix: set codex = off in .claude/swarm/config.",
		"2. settings: queue_minutes is 30, but the median CI time of the last 3 PR heads is 42 min, longer than it. Fix: set queue_minutes = 45 in .claude/swarm/config.",
		"3. settings: stall_minutes is 30, but the builders' test runs take 43 min at p90 (5 runs in 30 days), so a builder mid-run can be called stalled. Fix: set stall_minutes = 45 in .claude/swarm/config.",
	}, "\n")
	if got != want {
		t.Errorf("setting findings:\n%s\nwant:\n%s", got, want)
	}
	ci.BotPRs = 0
	for _, codex := range []string{"on", "off"} {
		settings = map[string]string{"codex": codex, "queue_minutes": "60", "stall_minutes": "60"}
		if got := settingFindings(settings, runs, ci); len(got) != 0 {
			t.Errorf("settings that fit, codex = %s and no review bot: %v, want none", codex, got)
		}
	}
}

// If the workflow reader misses merge_group in either form of on:, or a job's name: or id, this goes red.
func TestParseWorkflow(t *testing.T) {
	block := "name: CI\non:\n  pull_request:\n  merge_group: # the queue\njobs:\n  test:\n    runs-on: x\n    steps:\n      - name: step\n      - uses: a\n        with:\n          name: artifact\n  lint:\n    name: shellcheck\n"
	w := ParseWorkflow(".github/workflows/ci.yml", []byte(block))
	if w.Name != "CI" || !w.MergeGroup || strings.Join(w.Checks, ",") != "test,shellcheck" {
		t.Errorf("block on: %+v", w)
	}
	w = ParseWorkflow("p.yml", []byte("on:\n  pull_request:\n    paths: ['internal/merge_group/**']\n  workflow_dispatch:\n    inputs:\n      merge_group:\njobs:\n  t:\n"))
	if w.MergeGroup {
		t.Errorf("a path and an input that say merge_group: %+v, want no merge_group trigger", w)
	}
	for _, list := range []string{"on:\n  - push\n  - merge_group\njobs:\n  t:\n", "on:\n- push\n- merge_group\njobs:\n  t:\n"} {
		if w = ParseWorkflow("l.yml", []byte(list)); !w.MergeGroup || strings.Join(w.Checks, ",") != "t" {
			t.Errorf("merge_group in an on: list %q: %+v", list, w)
		}
	}
	if w = ParseWorkflow("fm.yml", []byte("on: {pull_request: {branches: [main]}, merge_group: {}}\njobs:\n  t:\n")); !w.MergeGroup {
		t.Errorf("merge_group as a flow map's key: %+v", w)
	}
	if w = ParseWorkflow("fp.yml", []byte("on: {pull_request: {paths: [merge_group/x]}}\njobs:\n  t:\n")); w.MergeGroup {
		t.Errorf("a flow map's path that says merge_group: %+v, want no merge_group", w)
	}
	if w = ParseWorkflow("f.yml", []byte("on: [push,\n  pull_request,\n  merge_group]\njobs:\n  t:\n")); !w.MergeGroup || strings.Join(w.Checks, ",") != "t" {
		t.Errorf("merge_group on a flow list's later line: %+v", w)
	}
	// A check an exact name and a queue workflow's matrix name both give: no blocker either.
	exactPR := Workflow{File: "e.yml", Name: "e", Checks: []string{"test (ubuntu-latest)"}}
	matrixQ := Workflow{File: "mq.yml", Name: "mq", MergeGroup: true, Checks: []string{"test (${{ matrix.os }})"}}
	if got := requiredFindings(CI{Queue: true, Required: []string{"test (ubuntu-latest)"}, Workflows: []Workflow{exactPR, matrixQ}}); len(got) != 0 {
		t.Errorf("a check from an exact PR job and a queue matrix job: %v, want no blocker", got)
	}
	// A check two workflows give: the queue's one runs on merge_group, so there is no blocker.
	prOnly := Workflow{File: "pr.yml", Name: "pr", Checks: []string{"test"}}
	queue := Workflow{File: "q.yml", Name: "q", MergeGroup: true, Checks: []string{"test"}}
	if got := requiredFindings(CI{Queue: true, Required: []string{"test"}, Workflows: []Workflow{prOnly, queue}}); len(got) != 0 {
		t.Errorf("a check from a PR workflow and a queue workflow: %v, want no blocker", got)
	}
	// A matrix name's text after its ${{ }} must match too.
	unit := Workflow{File: "u.yml", Checks: []string{"test (${{ matrix.os }}) - unit"}}
	integ := Workflow{File: "i.yml", Checks: []string{"test (${{ matrix.os }}) - integration"}}
	if got := checkWorkflow([]Workflow{unit, integ}, "test (ubuntu-latest) - integration"); got == nil || got.File != "i.yml" {
		t.Errorf("checkWorkflow by suffix: %+v, want i.yml", got)
	}
	// A matrix job's filled name wins over an earlier plain job whose name starts it.
	plain := Workflow{File: "p.yml", Checks: []string{"test"}}
	mat := Workflow{File: "m.yml", MergeGroup: true, Checks: []string{"test (${{ matrix.os }})"}}
	if got := checkWorkflow([]Workflow{plain, mat}, "test (ubuntu-latest)"); got == nil || got.File != "m.yml" {
		t.Errorf("checkWorkflow, plain before matrix: %+v, want m.yml", got)
	}
	// An exact check name wins over an earlier workflow's matrix name that starts it.
	matrix := Workflow{File: "a.yml", Checks: []string{"test (${{ matrix.os }})"}}
	exact := Workflow{File: "b.yml", MergeGroup: true, Checks: []string{"test (lint)"}}
	if got := checkWorkflow([]Workflow{matrix, exact}, "test (lint)"); got == nil || got.File != "b.yml" {
		t.Errorf("checkWorkflow: %+v, want b.yml", got)
	}
	w = ParseWorkflow("m.yml", []byte("on: push\njobs:\n  t:\n    name: test (${{ matrix.os }})\n"))
	if got := requiredFindings(CI{Queue: true, Required: []string{"test (ubuntu-latest)"}, Workflows: []Workflow{w}}); len(got) != 1 {
		t.Errorf("a matrix name: with ${{ }}: %v, want its merge_group finding", got)
	}
	w = ParseWorkflow("z.yml", []byte("on: [push, pull_request]\njobs:\n  zizmor:\n    runs-on: x\n"))
	if w.Name != "z.yml" || w.MergeGroup || strings.Join(w.Checks, ",") != "zizmor" {
		t.Errorf("inline on: %+v", w)
	}
}

// If the CI findings drop a slow job or file, a flaky check, a required check the queue never runs or
// one that never fails, or print one with no evidence, this goes red.
func TestCIFindings(t *testing.T) {
	ci := CI{Read: true, Slowest: Run{ID: 7, Workflow: "CI", WorkflowID: 1, Minutes: 10},
		Jobs:     map[string]float64{"shard 1": 300, "shard 2": 100},
		Files:    map[string]float64{"tests/a_test.sh": 280},
		Reruns:   map[string]int{"shard 1": 2},
		Required: []string{"test (ubuntu-latest)", "zizmor", "app-check"},
		Queue:    true,
		Workflows: []Workflow{
			{File: ".github/workflows/ci.yml", Name: "CI", MergeGroup: false, Checks: []string{"test"}},
			{File: ".github/workflows/z.yml", Name: "zizmor", MergeGroup: true, Checks: []string{"zizmor"}},
		}}
	for i := 0; i < neverFailRuns; i++ {
		ci.Runs = append(ci.Runs, Run{Workflow: "zizmor", WorkflowID: 2, Conclusion: "success"})
	}
	ci.Runs = append(ci.Runs, Run{Workflow: "CI", WorkflowID: 1, Conclusion: "failure"})
	got := lines(ciFindings(ci))
	cancelled := ci
	cancelled.Runs = nil
	for i := 0; i < neverFailRuns+5; i++ {
		cancelled.Runs = append(cancelled.Runs, Run{Workflow: "zizmor", Conclusion: map[bool]string{true: "success", false: "cancelled"}[i < neverFailRuns-1]})
	}
	if strings.Contains(lines(ciFindings(cancelled)), "failed none") {
		t.Errorf("19 green and 6 cancelled runs counted as %d that never failed", neverFailRuns)
	}
	rerun := ci
	rerun.Runs = append([]Run{{Workflow: "zizmor", Conclusion: "success", Attempt: 2}}, ci.Runs...)
	if strings.Contains(lines(ciFindings(rerun)), "failed none") {
		t.Errorf("a workflow with a rerun, whose earlier attempt may have failed, shown to fail none")
	}
	want := strings.Join([]string{
		`1. ci: job "shard 1" took 300 s in run 7 (CI), one of its 2 jobs, and the workflow ran 1 time of the last 21 runs. Fix: split the job, or cut what it waits on.`,
		`2. ci: job "shard 2" took 100 s in run 7 (CI), one of its 2 jobs, and the workflow ran 1 time of the last 21 runs. Fix: split the job, or cut what it waits on.`,
		`3. ci: tests/a_test.sh took 280 s in run 7 (CI), of the 1 test file its logs timed. Fix: split it into files by what it checks, or cut its fixed sleeps and slow polls.`,
		`4. ci: check "shard 1" was red, then green on a rerun of the same head, 2 times in the last 21 runs. Fix: find why it flakes from a red run's log and fix the test or the code under it.`,
		`5. ci: required check "test (ubuntu-latest)" comes from .github/workflows/ci.yml, which does not run on merge_group, so the merge queue waits for a check that never comes. Fix: add merge_group to .github/workflows/ci.yml's on:.`,
		`6. ci: required check "zizmor" (.github/workflows/z.yml): its workflow passed 20 of the last runs and failed none. Fix: break what it guards and see it go red; if it cannot, stop requiring it.`,
	}, "\n")
	if got != want {
		t.Errorf("ci findings:\n%s\nwant:\n%s", got, want)
	}
	if got := ciFindings(CI{}); len(got) != 0 {
		t.Errorf("CI gh could not read: %v, want none", got)
	}
	// A workflow file unread: it may give the check in the queue, so no blocker.
	unread := ci
	unread.Unread = true
	if got := lines(ciFindings(unread)); strings.Contains(got, "does not run on merge_group") {
		t.Errorf("CI with a workflow file unread:\n%s\nwant no merge_group blocker", got)
	}
	// Another workflow file named zizmor: its runs and z.yml's cannot be told apart, so no never-fails line.
	twin := ci
	twin.Workflows = append(append([]Workflow{}, ci.Workflows...), Workflow{File: ".github/workflows/z2.yml", Name: "zizmor"})
	if got := lines(ciFindings(twin)); strings.Contains(got, "failed none") {
		t.Errorf("two workflow files named zizmor:\n%s\nwant no never-fails line", got)
	}
	// The runs unread, the blocker still prints: it needs no run history.
	noRuns := ci
	noRuns.Read, noRuns.Runs = false, nil
	if got := lines(ciFindings(noRuns)); !strings.Contains(got, "does not run on merge_group") || strings.Contains(got, "job ") {
		t.Errorf("CI with its runs unread:\n%s\nwant the merge_group blocker alone", got)
	}
}

// If Findings stops ranking a blocking finding first and the rest by cost, this goes red.
func TestFindingsRankWorstFirst(t *testing.T) {
	ev := at(600) + "\thold\ta\tp\tok (clashes with x on lib/a.sh:f)\n" + at(500) + "\tstory\ta\tp\tok\n"
	in := Input{Now: testNow, Events: []byte(ev), Settings: map[string]string{}, CI: CI{Read: true,
		Slowest: Run{ID: 7, Workflow: "CI"}, Jobs: map[string]float64{"j": 60}, Required: []string{"test"}, Queue: true,
		Workflows: []Workflow{{File: "ci.yml", Name: "CI", Checks: []string{"test"}}}, Runs: []Run{{Workflow: "CI"}}}}
	var kinds []string
	for _, f := range Findings(in) {
		kinds = append(kinds, f.Kind+" "+f.What[:12])
	}
	want := "ci required che|clashes lib/a.sh:f h|ci job \"j\" took"
	if got := strings.Join(kinds, "|"); got != want {
		t.Errorf("order %q, want %q", got, want)
	}
}

// If the later story stops being later, or its slug stops being cut at a word, this goes red.
func TestStory(t *testing.T) {
	f := Finding{Kind: KindCI, What: "w", Fix: "x", Title: "Tests/a_test.sh no longer sets a floor on every CI run, ever again", Touches: []string{"tests/a_test.sh"}}
	if got := Slug(f.Title); got != "tests-a-test-sh-no-longer-sets-a-floor-on-every" {
		t.Errorf("slug %q", got)
	}
	s := Story(f, "2026-12-06")
	if !strings.Contains(s, "\nstatus: later\n") || !strings.Contains(s, "\ntouches: [tests/a_test.sh]\n") {
		t.Errorf("story:\n%s", s)
	}
}

// If the job log reader misses scripts/test.sh's ok or FAIL line after a job log's timestamp, keeps
// the smaller of two times, or takes a line that only quotes one, this goes red.
func TestFileTimes(t *testing.T) {
	log := "2026-12-06T14:03:51.7112012Z ok   tests/a_test.sh 12s\r\n" +
		"2026-12-06T14:03:52.1Z FAIL tests/b_test.sh 30s\n" +
		"2026-12-06T14:03:53.1Z ok   tests/a_test.sh 7s\n" +
		"2026-12-06T14:03:54.1Z   echo ok   tests/c_test.sh 99s\n"
	times := map[string]float64{}
	FileTimes([]byte(log), times)
	if len(times) != 2 || times["tests/a_test.sh"] != 12 || times["tests/b_test.sh"] != 30 {
		t.Errorf("FileTimes: %v, want a 12 and b 30", times)
	}
}

// checkWorkflow is the first workflow checkWorkflows gives for check, nil when none does.
func checkWorkflow(workflows []Workflow, check string) *Workflow {
	if all := checkWorkflows(workflows, check); len(all) > 0 {
		return all[0]
	}
	return nil
}
