package merge

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The recorded answers under testdata/queue_main are GitHub's own, for this repo's main at qmHead, a
// merge through the merge queue, cut to the fields the reads use: its merge_group runs, its check runs
// (the merge queue's suites and the push's), its commit status, the rules of main, release.yml's push
// runs, main's latest activity (the queue's pushes) and the compare of the push's before with qmHead.

// qmHead is the merge commit the recorded answers are for.
const qmHead = "4eeb9d6d0ffecf3d3e6d864442d8bcc16a7c60c9"

// The workflows the queue ran that a push to main runs too, and the two a push alone runs.
const (
	qmCI      = ".github/workflows/ci.yml"
	qmGo      = ".github/workflows/go.yml"
	qmZizmor  = ".github/workflows/zizmor.yml"
	qmMacOS   = ".github/workflows/macos.yml"
	qmRelease = ".github/workflows/release.yml"
	qmScore   = ".github/workflows/scorecard.yml"
)

// qmPushSuite is the check suite of the push's CI run on qmHead, which holds a test check run.
const qmPushSuite = "129712065307"

// qmRecorded is a recorded answer under testdata/queue_main.
func qmRecorded(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "queue_main", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// qmPage is the items under key of a recorded page, read as the real reads read it.
func qmPage(t *testing.T, name, key string) []*Object {
	t.Helper()
	items, err := pageItems(name, key, qmRecorded(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// qmRequired is what required reads from the recorded rules of main, which has no classic protection.
func qmRequired(t *testing.T) []requiredCheck {
	t.Helper()
	host := &scriptHost{t: t, answers: ruleAnswers(unprotectedAnswer, qmRecorded(t, "rules.json"))}
	req, why, err := hostCalls{host}.required(context.Background(), "o/r", "main")
	if err != nil || why != "" || len(req) != 8 {
		t.Fatalf("the recorded rules gave %d required checks, why %q, error %v; want main's 8", len(req), why, err)
	}
	return req
}

// qmInputs is the recorded commit, as the reads give it, with want as the expected push workflows.
func qmInputs(t *testing.T, want ...string) queueInputs {
	t.Helper()
	return queueInputs{sha: qmHead, group: qmPage(t, "merge_group_runs.json", "workflow_runs"),
		checks: qmPage(t, "check_runs.json", "check_runs"), statuses: qmPage(t, "status.json", "statuses"),
		req: qmRequired(t), want: want}
}

// qmObject is a JSON object, read as the reads read one.
func qmObject(t *testing.T, text string) *Object {
	t.Helper()
	v, err := Loads(text)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*Object)
}

// qmEdit gives in's check runs with each one named name in suite (any suite when "") passed to edit.
// It fails the test when none is.
func qmEdit(t *testing.T, checks []*Object, name, suite string, edit func(*Object)) []*Object {
	t.Helper()
	hit := false
	for _, c := range checks {
		k, _ := suiteKey(c)
		if isStr(pyGet(c, "name"), name) && (suite == "" || k == "i"+suite) {
			edit(c)
			hit = true
		}
	}
	if !hit {
		t.Fatalf("the recorded check runs hold no %s in suite %q", name, suite)
	}
	return checks
}

// Each case is one rule of queueMain on the recorded commit. If queueMain called covered a commit
// with a push-only workflow left, it would skip the release's run; if it waited on a workflow the
// queue ran green, it would repeat that run; if any full rule went (no required checks, required
// checks not read, no merge_group run, a required check with no passed run in the queue's suites,
// one from an app with no workflow run or a commit status, one already red on the push), it would take
// the queue's run for CI on main where it shows nothing. Each goes red.
func TestQueueMainOnRecordedAnswers(t *testing.T) {
	covered := []string{qmCI, qmGo, qmZizmor, qmMacOS}
	sha7 := qmHead[:shortSHA]
	for _, c := range []struct {
		name string
		in   func(t *testing.T) queueInputs
		want queueVerdict
	}{
		{"covered: every required check green in the merge group, no push-only workflow",
			func(t *testing.T) queueInputs { return qmInputs(t, covered...) }, queueVerdict{end: queueCovered}},
		{"no workflow expected at all is covered",
			func(t *testing.T) queueInputs { return qmInputs(t) }, queueVerdict{end: queueCovered}},
		{"wait on release.yml when it is expected",
			func(t *testing.T) queueInputs { return qmInputs(t, append(covered, qmRelease)...) },
			queueVerdict{end: queueWait, paths: []string{qmRelease}}},
		{"wait on both push-only workflows, in expected's order",
			func(t *testing.T) queueInputs { return qmInputs(t, qmRelease, qmCI, qmScore, qmGo) },
			queueVerdict{end: queueWait, paths: []string{qmRelease, qmScore}}},
		{"wait on a workflow whose merge_group run is still going",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				for _, r := range in.group {
					if isStr(pyGet(r, "path"), qmGo) {
						r.Set("status", "in_progress")
						r.Set("conclusion", nil)
					}
				}
				return in
			},
			queueVerdict{end: queueWait, paths: []string{qmGo}}},
		{"full on an empty required list",
			func(t *testing.T) queueInputs { in := qmInputs(t, covered...); in.req = nil; return in },
			fullFor("the base requires no checks, so no check shows what the merge queue's run passed")},
		{"full on a required list not read",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.req, in.unread = nil, "gh api repos/o/r/rules/branches/main?per_page=100: HTTP 502"
				return in
			},
			fullFor("the base's required checks could not be read: gh api repos/o/r/rules/branches/main?per_page=100: HTTP 502")},
		{"full on a sha with only push runs",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.group = qmPage(t, "release_push_runs.json", "workflow_runs")
				return in
			},
			fullFor("%s is the head of no merge_group run", sha7)},
		{"full on a merge_group run of another sha",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				for _, r := range in.group {
					r.Set("head_sha", strings.Repeat("a", 40))
				}
				return in
			},
			fullFor("%s is the head of no merge_group run", sha7)},
		{"full on a required check missing from the merge group",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.checks = slices.DeleteFunc(in.checks, func(c *Object) bool { return isStr(pyGet(c, "name"), "build-check") })
				return in
			},
			fullFor("build-check has no passed check run in the merge queue's run on %s", sha7)},
		{"full on a required check that ran in the merge group only on the push",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.checks = slices.DeleteFunc(in.checks, func(c *Object) bool {
					k, _ := suiteKey(c)
					return isStr(pyGet(c, "name"), "test") && k != "i"+qmPushSuite
				})
				return in
			},
			fullFor("test has no passed check run in the merge queue's run on %s", sha7)},
		{"full on a required check skipped in the merge group",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.checks = qmEdit(t, in.checks, "build-check", "", func(c *Object) { c.Set("conclusion", "skipped") })
				return in
			},
			fullFor("build-check has no passed check run in the merge queue's run on %s", sha7)},
		{"full on a required check from an app with no workflow run",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.checks = append(in.checks, qmObject(t, `{"id": 1, "name": "gitleaks", "head_sha": "`+qmHead+
					`", "status": "completed", "conclusion": "success", "html_url": "https://example.test/1",
					"app": {"id": 9426, "slug": "other-ci"}, "check_suite": {"id": 1}}`))
				return in
			},
			fullFor("gitleaks comes from app 9426, which has no workflow run on %s", sha7)},
		{"full on a required check bound to an app with no workflow run",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.req = append(in.req, requiredCheck{context: "coverage", app: Int("9426")})
				return in
			},
			fullFor("coverage is required from app 9426, which has no workflow run on %s", sha7)},
		{"full on a required check a commit status answers",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.statuses = append(in.statuses, qmObject(t, `{"context": "shellcheck", "state": "success"}`))
				return in
			},
			fullFor("shellcheck is a commit status on %s, which no workflow run sets", sha7)},
		{"full on a required check's push run already red",
			func(t *testing.T) queueInputs {
				in := qmInputs(t, covered...)
				in.checks = qmEdit(t, in.checks, "test", qmPushSuite, func(c *Object) { c.Set("conclusion", "failure") })
				return in
			},
			fullFor("test is red on %s: test (failure) https://github.com/ashourixyz/swarm-dev/actions/runs/47979792482/job/147188033005", sha7)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := queueMain(c.in(t)); !queueVerdictsEqual(got, c.want) {
				t.Errorf("queueMain gave %+v; want %+v", got, c.want)
			}
		})
	}
}

// queueVerdictsEqual reports whether a and b are the same verdict.
func queueVerdictsEqual(a, b queueVerdict) bool {
	return a.end == b.end && a.why == b.why && slices.Equal(a.paths, b.paths)
}

// qmRun runs `queue-main o/r <qmHead> main <seconds> 5` through CIGate on a seqHost with answers,
// a clock that each sleep moves on, and a sleep that only records.
func qmRun(t *testing.T, seconds string, answers []recorded, args ...string) (modeRun, *seqHost) {
	t.Helper()
	host := &seqHost{t: t, answers: answers}
	var stdout, stderr bytes.Buffer
	now := time.Unix(1_700_000_000, 0)
	var sleeps []time.Duration
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr, Now: func() time.Time { return now },
		Sleep: func(s time.Duration) { sleeps, now = append(sleeps, s), now.Add(s) }}
	if args == nil {
		args = []string{"queue-main", "o/r", qmHead, "main", seconds, "5"}
	}
	code := CIGate(d, args)
	return modeRun{printed{code, stdout.String(), stderr.String()}, host.calls, sleeps}, host
}

// qmBefore is main's head before the merge queue pushed qmHead, as main's recorded activity has it.
const qmBefore = "d56755328557d73339cfe09ee73040e0665398ec"

// The args of the reads of main's activity and of the compare of the push.
var (
	qmActivity = []string{"api", "repos/o/r/activity?ref=main&per_page=100"}
	qmCompare  = []string{"api", "repos/o/r/compare/" + qmBefore + "..." + qmHead}
)

// qmReads are the answers to queue-main's reads of the recorded commit before any poll: main's rules,
// the merge_group runs, the check runs, the status, the workflows ci.yml and release.yml, which both
// run on a push to main, main's activity and the push's compare.
func qmReads(t *testing.T) []recorded {
	t.Helper()
	return qmReadsWith(t, "on:\n  push:\n    branches: [main]\n", qmRecorded(t, "activity.json"), qmRecorded(t, "push_compare.json"))
}

// qmReadsWith are qmReads with release.yml's text, the activity and the compare given.
func qmReadsWith(t *testing.T, release, activity, compare string) []recorded {
	t.Helper()
	commit := "repos/o/r/commits/" + qmHead
	return append(ruleAnswers(unprotectedAnswer, qmRecorded(t, "rules.json")),
		page("repos/o/r/actions/runs?head_sha="+qmHead+"&event=merge_group&per_page=100", qmRecorded(t, "merge_group_runs.json")),
		page(commit+"/check-runs?per_page=100", qmRecorded(t, "check_runs.json")),
		page(commit+"/status?per_page=100", qmRecorded(t, "status.json")),
		exListing(qmHead, "ci.yml", "release.yml"),
		exRaw(qmHead, "ci.yml", "on:\n  push:\n    branches: [main]\n  merge_group:\n"),
		exRaw(qmHead, "release.yml", release),
		recorded{args: qmActivity, result: answered(activity)},
		recorded{args: qmCompare, result: answered(compare)})
}

// qmReleaseRuns is the args of the read of release.yml's push runs on qmHead.
var qmReleaseRuns = []string{"api", "--paginate", "repos/o/r/actions/workflows/release.yml/runs?head_sha=" + qmHead + "&event=push&per_page=100"}

// qmReleaseAnswer is the recorded release.yml push run with its status and conclusion set.
func qmReleaseAnswer(t *testing.T, status, conclusion string) recorded {
	t.Helper()
	text := strings.Replace(qmRecorded(t, "release_push_runs.json"), `"status": "completed"`, `"status": "`+status+`"`, 1)
	text = strings.Replace(text, `"conclusion": "success"`, `"conclusion": `+conclusion, 1)
	return recorded{args: qmReleaseRuns, result: answered(text)}
}

// If queue-main read a malformed sha or PR number into gh's paths, a caller's typo could aim a read at
// another path; if it polled anything but release.yml, the one workflow left, or kept polling it once
// green, or slept past the deadline, or gave up a wait before the seconds passed, or waited on past
// readTries failed reads in a row, each goes red.
func TestQueueMainModePolls(t *testing.T) {
	failedRead := recorded{args: qmReleaseRuns, result: failed(1, "HTTP 502: Bad Gateway")}
	for _, c := range []struct {
		name, seconds string
		polls         []recorded
		want          printed
		sleeps        []time.Duration
		reads         int // the polls of release.yml's push runs
	}{
		{"pending then green", "60", []recorded{qmReleaseAnswer(t, "in_progress", "null"), qmReleaseAnswer(t, "completed", `"success"`)},
			printed{ciOK, "ok queue 4eeb9d6\n", ""}, []time.Duration{5 * time.Second}, 2},
		{"red", "60", []recorded{qmReleaseAnswer(t, "completed", `"failure"`)},
			printed{queueMainFull, "full red on 4eeb9d6: Release (failure) https://github.com/ashourixyz/swarm-dev/actions/runs/47979792417\n", ""}, nil, 1},
		{"missing until the seconds pass", "12", []recorded{{args: qmReleaseRuns, result: answered(`{"total_count": 0, "workflow_runs": []}`)}},
			printed{queueMainFull, "full timed out after 12s: .github/workflows/release.yml (no push run on 4eeb9d6)\n", ""},
			[]time.Duration{5 * time.Second, 5 * time.Second, 2 * time.Second}, 4},
		{"pending past the seconds", "7", []recorded{qmReleaseAnswer(t, "queued", "null")},
			printed{queueMainFull, "full timed out after 7s: Release (queued)\n", ""}, []time.Duration{5 * time.Second, 2 * time.Second}, 3},
		{"a green run on a tag of the sha alone", "7", []recorded{{args: qmReleaseRuns, result: answered(strings.Replace(
			qmRecorded(t, "release_push_runs.json"), `"head_branch": "main"`, `"head_branch": "v1.0.0"`, 1))}},
			printed{queueMainFull, "full timed out after 7s: .github/workflows/release.yml (no push run on 4eeb9d6)\n", ""},
			[]time.Duration{5 * time.Second, 2 * time.Second}, 3},
		{"a failed read, then green", "60", []recorded{failedRead, qmReleaseAnswer(t, "completed", `"success"`)},
			printed{ciOK, "ok queue 4eeb9d6\n", ""}, []time.Duration{5 * time.Second}, 2},
		{"three failed reads in a row", "60", []recorded{failedRead},
			printed{queueMainFull, "full a read failed 3 times in a row: gh api --paginate " + qmReleaseRuns[2] + ": HTTP 502: Bad Gateway\n", ""},
			[]time.Duration{5 * time.Second, 5 * time.Second}, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			run, host := qmRun(t, c.seconds, append(qmReads(t), c.polls...))
			if run.printed != c.want || !slices.Equal(run.sleeps, c.sleeps) {
				t.Errorf("queue-main printed %+v and slept %v; want %+v and %v", run.printed, run.sleeps, c.want, c.sleeps)
			}
			polled := host.calls[len(qmReads(t)):]
			for _, p := range polled {
				if !slices.Equal(p, qmReleaseRuns) {
					t.Errorf("queue-main polled %q; want only release.yml's push runs", p)
				}
			}
			if len(polled) != c.reads {
				t.Errorf("queue-main polled %d times; want %d", len(polled), c.reads)
			}
		})
	}
	for _, c := range []struct{ name, sha, want string }{
		{"a short sha", qmHead[:shortSHA], "error queue-main takes a full commit sha, 40 lowercase hex digits, not '4eeb9d6'\n"},
		{"a sha with a query", qmHead + "&event=push", "error queue-main takes a full commit sha, 40 lowercase hex digits, not '" + qmHead + "&event=push'\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			run, _ := qmRun(t, "60", nil, "queue-main", "o/r", c.sha, "main", "60", "5")
			if run.printed != (printed{ciError, c.want, ""}) || len(run.calls) != 0 {
				t.Errorf("queue-main printed %+v after %d gh calls; want %q after none", run.printed, len(run.calls), c.want)
			}
		})
	}
}

// If queue-main read on past a full verdict's first deciding read, or polled after covered, it would
// spend reads for nothing; if it printed anything but full and exit 5 for a full verdict, or took a
// workflow listing that reads as a 404 for a push that runs nothing, the caller would skip the wait.
// Each goes red.
func TestQueueMainModeEnds(t *testing.T) {
	noRules := []recorded{page(rulesPath, "[]"), {args: []string{"api", protPath}, result: unprotectedAnswer}}
	run, _ := qmRun(t, "60", noRules)
	want := printed{queueMainFull, "full the base requires no checks, so no check shows what the merge queue's run passed\n", ""}
	if run.printed != want || len(run.calls) != len(noRules) {
		t.Errorf("with no required checks, queue-main printed %+v after %d gh calls; want %+v after %d", run.printed, len(run.calls), want, len(noRules))
	}
	reads := slices.DeleteFunc(qmReads(t), func(r recorded) bool { return strings.Contains(strings.Join(r.args, " "), "release.yml") })
	reads[len(reads)-4] = exListing(qmHead, "ci.yml")
	run, _ = qmRun(t, "60", reads)
	if want := (printed{ciOK, "ok queue 4eeb9d6\n", ""}); run.printed != want || len(run.calls) != len(reads) {
		t.Errorf("with ci.yml alone expected, queue-main printed %+v after %d gh calls; want %+v after %d", run.printed, len(run.calls), want, len(reads))
	}
	// A listing that is a 404, which a token without contents access gets, lists no workflow.
	listing := exListing(qmHead).args
	gone := append(slices.Clone(qmReads(t)[:5]), recorded{args: listing, result: failed(1, "gh: Not Found (HTTP 404)")})
	run, _ = qmRun(t, "60", gone)
	want = printed{queueMainFull, "full a read failed: no workflow is listed at 4eeb9d6, so what a push of it runs is not known\n", ""}
	if run.printed != want || len(run.calls) != len(gone) {
		t.Errorf("with the listing a 404, queue-main printed %+v after %d gh calls; want %+v after %d", run.printed, len(run.calls), want, len(gone))
	}
	quiet := append(slices.Clone(qmReads(t)[:5]), exListing(qmHead, "ci.yml"), exRaw(qmHead, "ci.yml", "on:\n  push:\n    branches: [release]\n"),
		recorded{args: qmActivity, result: answered(qmRecorded(t, "activity.json"))},
		recorded{args: qmCompare, result: answered(qmRecorded(t, "push_compare.json"))})
	run, _ = qmRun(t, "60", quiet)
	if want := (printed{ciOK, "ok queue 4eeb9d6\n", ""}); run.printed != want || len(run.calls) != len(quiet) {
		t.Errorf("with no workflow run on the push, queue-main printed %+v after %d gh calls; want %+v after %d", run.printed, len(run.calls), want, len(quiet))
	}
	cut := append(qmReads(t), recorded{args: qmReleaseRuns, result: iface.GhResult{Exit: -1, CutShort: true}})
	run, _ = qmRun(t, "60", cut)
	if !strings.HasPrefix(run.stdout, "full a read failed: gh api --paginate "+qmReleaseRuns[2]+": cut short") || run.code != queueMainFull {
		t.Errorf("a poll gh cut short printed %+v; want full with the read that failed", run.printed)
	}
}

// If queue-main judged path filters by anything but the push's own files (one PR's, when the queue
// pushed several at once), it would miss a push-only workflow another PR's files start; if it took a
// push that is not the merge queue's, one with no commit before it or one not found for the push's
// before, or took a compare cut at compareFiles as the whole push, each goes red.
func TestQueueMainReadsThePushsFiles(t *testing.T) {
	activity, compare := qmRecorded(t, "activity.json"), qmRecorded(t, "push_compare.json")
	agentnames := "on:\n  push:\n    branches: [main]\n    paths: ['internal/agentnames/**']\n"
	docs := "on:\n  push:\n    branches: [main]\n    paths: ['docs/**']\n"
	var many []string
	for i := range compareFiles {
		many = append(many, `{"filename": "src/f`+strconv.Itoa(i)+`.go", "status": "added"}`)
	}
	cut := `{"status": "ahead", "files": [` + strings.Join(many, ", ") + `]}`
	sha7 := qmHead[:shortSHA]
	for _, c := range []struct {
		name, release, activity, compare string
		want                             []string
		err                              string
	}{
		{"a path filter the push's files hit", agentnames, activity, compare, []string{qmCI, qmRelease}, ""},
		{"a path filter the push's files miss", docs, activity, compare, []string{qmCI}, ""},
		{"a path filter a renamed file's old path hits", docs, activity,
			`{"files": [{"filename": "src/a.go", "previous_filename": "docs/a.go", "status": "renamed"}]}`, []string{qmCI, qmRelease}, ""},
		{"a compare cut at compareFiles hits every path filter", docs, activity, cut, []string{qmCI, qmRelease}, ""},
		{"no push of the sha in the activity", docs, `[{"before": "` + qmBefore + `", "after": "` + qmBefore + `", "activity_type": "merge_queue_merge"}]`, compare, nil,
			"no push of " + sha7 + " is among main's latest activity"},
		{"a push that is not the merge queue's", docs, strings.ReplaceAll(activity, queueMergeActivity, "force_push"), compare, nil,
			"the push of " + sha7 + " to main is a force_push, not the merge queue's"},
		{"a push with no commit before it", docs, strings.ReplaceAll(activity, qmBefore, noSHA), compare, nil,
			"the merge queue's push of " + sha7 + " to main has no commit before it: '" + noSHA + "'"},
		{"a compare entry with no filename", docs, activity, `{"files": [{"status": "added"}]}`, nil,
			"unreadable files for " + qmBefore + "..." + sha7 + ": entry 1 has no filename"},
	} {
		t.Run(c.name, func(t *testing.T) {
			host := &seqHost{t: t, answers: qmReadsWith(t, c.release, c.activity, c.compare)}
			in, err := hostCalls{host}.readQueueInputs(context.Background(), queueMainCall{repo: "o/r", sha: qmHead, base: "main", secs: 60, poll: 5})
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.err || !slices.Equal(in.want, c.want) {
				t.Errorf("readQueueInputs wanted %q with error %q; want %q with %q", in.want, got, c.want, c.err)
			}
		})
	}
}
