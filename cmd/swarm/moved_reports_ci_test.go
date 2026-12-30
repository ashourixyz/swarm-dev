package main

// The cases tests/ci_health_test.sh held: flow's ci_health row and its CI time table, over a gh stub.
// moved_reports_flaky_test.go holds the section's flaky tests.

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// movedReportsCIGh answers from the files under G: each story's PR (d's on GitHub Enterprise, g's with
// its repo spelled O/r), the PR and its commits, its branch's runs, and a run's jobs or earlier attempt.
// GITHUB_CASE says what goes wrong, and each call is a line of LOG.
const movedReportsCIGh = `#!/bin/sh
echo "$*" >> "$LOG"
U=https://github.com
limit() { echo 'gh: API rate limit exceeded for user ID 1. (HTTP 403)' >&2; exit 1; }
case "$GITHUB_CASE $*" in *RATELIMIT*" api "*|*RATELIMIT*" run "*) limit ;; esac
for s in b c; do case "$GITHUB_CASE $*" in *"FLAKY=$s "*"run list -R o/r --branch story/$s "*)
  [ "$(cat "$LOG.flaky" 2>/dev/null)" = xx ] || { printf x >> "$LOG.flaky"; echo 'read: connection reset by peer' >&2; exit 1; } ;;
esac; done
case "$*" in
"pr list --head story/d"*) printf 'https://ghe.example.com/o/r/pull/9\tOPEN\t\t2026-10-01T10:00:00Z\t0\n' ;;
"pr list --head story/g"*) printf '%s/O/r/pull/7\tOPEN\t\t2026-10-01T10:00:00Z\t0\n' "$U" ;;
"pr list --head story/"*) printf '%s/o/r/pull/%s\tOPEN\t\t2026-10-01T10:00:00Z\t0\n' "$U" "$(echo "${4##*/}" | tr abcef 12356)" ;;
"pr view $U/"[oO]"/r/pull/"*" --json createdAt"*) echo 2026-10-01T10:00:00Z ;;
"api repos/"[oO]"/r/pulls/"*)
  case "$GITHUB_CASE $2" in *SLOW*/pulls/1) exec sleep 60 ;; *BADPR*) echo '{}' ;; *) cat "$G/pull-${2##*/}" ;; esac ;;
"api --paginate --slurp repos/"[oO]"/r/pulls/"*"/commits?per_page=100") cat "$G/commits-$(echo "$4" | cut -d/ -f5)" ;;
"run list -R o/r --branch story/a "*) case "$GITHUB_CASE" in *RERUN*) cat "$G/rerun-a" ;; *) cat "$G/runs-a" ;; esac ;;
"run list -R o/r --branch story/b "*) case "$GITHUB_CASE" in
  *FAIL\ *|*FAILB*) echo 'HTTP 403: You have exceeded a secondary rate limit.' >&2; exit 1 ;;
  *BADJSON*) echo 'not json' ;; *) cat "$G/runs-b" ;; esac ;;
"run list -R "[oO]"/r --branch story/"*) case "$GITHUB_CASE" in
  *FAIL\ *) exit 1 ;; *ATTEMPT*) cat "$G/runs-${6##*/}3" ;; *) cat "$G/runs-${6##*/}" ;; esac ;;
"api --paginate --slurp repos/o/r/actions/runs?created="*) echo '[{"total_count":0,"workflow_runs":[]}]' ;;
"api --paginate --slurp repos/"[oO]"/r/actions/runs/"*"/attempts/"*"/jobs?per_page=100") cat "$G/jobs-$(echo "$4" | cut -d/ -f6,8 | tr / -)" ;;
"api repos/"[oO]"/r/actions/runs/"*)
  case "$GITHUB_CASE $2" in *ATTEMPT*/runs/32/attempts/1) echo 'HTTP 502: Bad Gateway' >&2; exit 1 ;; esac
  cat "$G/attempt-$(echo "$2" | cut -d/ -f6,8 | tr / -)" ;;
esac
`

// movedReportsCIRun is one run in gh run list's answer, on 2026-10-01: its times are HH:MM, and it
// started when it was created unless started says otherwise.
type movedReportsCIRun struct {
	id                               int
	head, workflow, event, conclused string
	attempt                          int
	created, updated, started        string
}

func movedReportsCIRuns(runs ...movedReportsCIRun) string {
	var list []string
	for _, r := range runs {
		if r.started == "" {
			r.started = r.created
		}
		list = append(list, fmt.Sprintf(`{"databaseId":%d,"headSha":%q,"workflowName":%q,"event":%q,"status":"completed","conclusion":%q,"attempt":%d,`+
			`"createdAt":"2026-10-01T%s:00Z","startedAt":"2026-10-01T%s:00Z","updatedAt":"2026-10-01T%s:00Z"}`,
			r.id, r.head, r.workflow, r.event, r.conclused, r.attempt, r.created, r.started, r.updated))
	}
	return "[" + strings.Join(list, ",") + "]"
}

// movedReportsCIJobs is an attempt's jobs listing, its pages slurped: each job is "<name>|<run_attempt>
// <started> <completed>", the name as JSON writes it.
func movedReportsCIJobs(pages ...[]string) string {
	var list []string
	for _, page := range pages {
		var jobs []string
		for _, j := range page {
			name, rest, _ := strings.Cut(j, "|")
			w := strings.Fields(rest)
			jobs = append(jobs, `{"name":"`+name+`","run_attempt":`+w[0]+`,"started_at":"2026-10-01T`+w[1]+`:00Z","completed_at":"2026-10-01T`+w[2]+`:00Z"}`)
		}
		list = append(list, `{"jobs":[`+strings.Join(jobs, ",")+`]}`)
	}
	return "[" + strings.Join(list, ",") + "]"
}

// movedReportsCIProject makes root's gh stub, its answers and the project, and gives its path. Built on
// 2020-01-01: a (PR 1, red then green on a1), b (PR 2, red on b1, green on b2 but for a push run), c
// (PR 3, green, one run cancelled and rerun, one with no parseable time and one of an old head) and d
// (on Enterprise). Built today: e (4 min); 6 and 8 days ago: f (19 min on its newest head f1, its test
// job on the listing's second page); 9 days ago: g (13 min on its newest head g1, its test job's name
// with a bell and a line break). ago gives the local day n days back.
func movedReportsCIProject(t *testing.T, root string, ago func(int) string) string {
	t.Helper()
	p, g := root+"/repo", root+"/gh/"
	var agents string
	for _, s := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		tellWrite(t, p+"/docs/stories/"+s+".md", "---\nkind: code\nstatus: ready\n---\n")
		if s < "e" {
			agents += movedReportsFlowBuild("2020-01-01", s, "-")
		}
	}
	tellWrite(t, p+"/.swarm/agents.tsv", agents+movedReportsFlowBuild(ago(0), "e", "-")+movedReportsFlowBuild(ago(6), "f", "-")+
		movedReportsFlowBuild(ago(8), "f", "-")+movedReportsFlowBuild(ago(9), "g", "-"))
	movedReportsGit(t, p, "init", "-q")
	for pr, v := range map[string]string{"1": "a a1", "2": "b b1 b2", "3": "c c1", "5": "e e1", "6": "f f0 f1", "7": "g g0 g1"} {
		w := strings.Fields(v)
		tellWrite(t, g+"pull-"+pr, `{"head":{"ref":"story/`+w[0]+`"}}`)
		tellWrite(t, g+"commits-"+pr, `[[{"sha":"`+strings.Join(w[1:], `"},{"sha":"`)+`"}]]`)
	}
	const ci, onPR = "CI", "pull_request"
	runsC := []movedReportsCIRun{{31, "c1", ci, onPR, "success", 1, "10:00", "10:08", ""}, {32, "c1", "zizmor", onPR, "success", 2, "10:01", "10:07", ""},
		{33, "c1", ci, onPR, "success", 1, "xx", "10:40", ""}, {30, "c0", ci, onPR, "failure", 1, "09:00", "09:30", ""}}
	attempt := func(conclusion string) string { return `{"conclusion":"` + conclusion + `"}` }
	files := map[string]string{
		"runs-a":  movedReportsCIRuns(movedReportsCIRun{11, "a1", ci, onPR, "success", 1, "10:10", "10:16", ""}, movedReportsCIRun{10, "a1", ci, onPR, "failure", 1, "10:00", "10:04", ""}),
		"rerun-a": movedReportsCIRuns(movedReportsCIRun{12, "a1", ci, onPR, "success", 2, "10:00", "10:16", "10:10"}),
		"runs-b": movedReportsCIRuns(movedReportsCIRun{21, "b2", ci, onPR, "success", 1, "10:20", "10:26", ""}, movedReportsCIRun{22, "b2", ci, "push", "failure", 1, "10:19", "10:22", ""},
			movedReportsCIRun{20, "b1", ci, onPR, "failure", 1, "10:00", "10:05", ""}, movedReportsCIRun{23, "b1", "lint", onPR, "startup_failure", 1, "10:00", "10:01", ""}),
		"runs-c": movedReportsCIRuns(runsC...),
		"runs-e": movedReportsCIRuns(movedReportsCIRun{51, "e1", ci, onPR, "success", 1, "11:00", "11:04", ""}),
		"runs-f": movedReportsCIRuns(movedReportsCIRun{61, "f1", ci, onPR, "success", 1, "10:00", "10:19", ""}, movedReportsCIRun{62, "f1", "zizmor", onPR, "success", 2, "10:00", "10:01", ""},
			movedReportsCIRun{63, "f0", ci, onPR, "success", 1, "09:00", "09:40", ""}),
		"runs-g":       movedReportsCIRuns(movedReportsCIRun{72, "g0", ci, onPR, "success", 1, "10:30", "10:50", ""}, movedReportsCIRun{71, "g1", ci, onPR, "success", 1, "10:00", "10:13", ""}),
		"attempt-12-1": attempt("failure"), "attempt-32-1": attempt("cancelled"), "attempt-32-2": attempt("cancelled"), "attempt-62-1": attempt("success"),
		"jobs-11-1": movedReportsCIJobs([]string{"test|1 10:10 10:15", "lint|1 10:10 10:11"}),
		"jobs-12-2": movedReportsCIJobs([]string{"test|2 10:10 10:15", "lint|2 10:10 10:11", "build|1 10:00 10:09"}), // build carried over from attempt 1
		"jobs-12-1": movedReportsCIJobs([]string{"test|1 10:00 10:20"}),
		"jobs-21-1": movedReportsCIJobs([]string{"test|1 10:21 10:25", "build|1 10:20 10:22"}),
		"jobs-31-1": movedReportsCIJobs([]string{"lint|1 10:00 10:07", "test|1 10:00 10:03"}),
		"jobs-51-1": movedReportsCIJobs([]string{"test|1 11:00 11:02", "lint|1 11:00 11:01"}),
		"jobs-61-1": movedReportsCIJobs([]string{"lint|1 10:01 10:05"}, []string{"test|1 10:02 10:18"}),
		"jobs-71-1": movedReportsCIJobs([]string{`te\u0007s\nt|1 10:01 10:11`, "build|1 10:00 10:03"}),
	}
	runsC[1].attempt = 3 // the ATTEMPT case's: gh cannot read the first of the zizmor run's three attempts
	files["runs-c3"] = movedReportsCIRuns(runsC...)
	files["runs-a3"], files["runs-b3"] = files["runs-a"], files["runs-b"]
	for name, body := range files {
		tellWrite(t, g+name, body)
	}
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsCIGh)
	return p
}

// The ci_health row's header and the CI time table's.
const (
	movedReportsCIHead = "prs\theads\tci_min_median\tred_runs_per_pr\tflakes\n"
	movedReportsCITime = "\nrepo\tprs\tci_min_median\tslowest_job\tslowest_job_min_median\tprev_prs\tprev_ci_min_median\tprev_slowest_job\tprev_slowest_job_min_median\tci_min_change"
)

// movedReportsCISection is out's ci_health section with no flaky tests line.
func movedReportsCISection(out string) string {
	var got []string
	for _, l := range strings.Split(movedReportsFlowSection(out, "ci_health"), "\n") {
		if !strings.HasPrefix(l, "flaky tests: ") {
			got = append(got, l)
		}
	}
	return strings.Join(got, "\n")
}

// movedReportsCILeft is the lines of section for the PRs left out for why, whose % is each PR's number.
func movedReportsCILeft(section, why string, prs ...string) string {
	out := ""
	for _, n := range prs {
		out += "\n" + section + ": left out " + movedReportsFlowURL + "/" + n + ": " + strings.ReplaceAll(why, "%", n)
	}
	return out
}

// flow's ci_health row and CI time table over a to d, with gh answering well and badly. If a rerun or a
// run that could not start were not red, a new head's fix or another event's green run a flake, a
// cancelled run red, or a run of no head of the PR's counted, the row changes. If the table took an older
// head, a run's first attempt or a job carried over from one, its row does. If a PR gh could not read
// were counted, or left with no line naming the call and gh's error, its case fails. If an error that
// will not pass were tried again, one that may were not, or gh were called after the hourly limit was
// spent, the calls counted at the end change.
func TestMovedReportsCIHealth(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p := movedReportsCIProject(t, root, func(n int) string { return time.Now().UTC().AddDate(0, 0, -n).Format(time.DateOnly) })
	const (
		whole = movedReportsCIHead + "3\t4\t7.5\t1.33\t1" + movedReportsCITime + "\no/r\t3\t6.0\tlint\t7.0\t0\t\t\t\t"
		b     = "gh run list -R o/r --branch story/b --limit 200: HTTP 403: You have exceeded a secondary rate limit."
		c     = "gh run list -R o/r --branch story/c --limit 200: exit 1"
		limit = "gh: API rate limit exceeded for user ID 1. (HTTP 403)"
	)
	// left is a case where gh could not read n of the 3 PRs: the row, row's line of the table and why.
	left := func(health, table, n string, why func(section string) string) string {
		return movedReportsCIHead + health + "\nci health: gh could not read " + n + " of 3 PRs, left out" + why("ci health") + movedReportsCITime + table +
			"\nci time: gh could not read " + n + " of 3 PRs (" + n + " of 3 in this window), left out" + why("ci time")
	}
	onlyB := left("2\t2\t12.0\t0.50\t1", "\no/r\t2\t7.0\tlint\t7.0\t0\t\t\t\t", "1", func(s string) string { return movedReportsCILeft(s, b, "2") })
	for _, tc := range []struct {
		name, gh, want string
		call           string // a part of a gh call's line, and how often a call with it ran
		calls          int
	}{
		{"a flaky head, a red one a new head fixed and a green PR", "", whole, "", 0},
		{"a run rerun to green is red once and a flake, timed from the rerun's start", "RERUN", whole, "", 0},
		{"a failing gh leaves out the PRs it could not read, and does not try a secondary limit again", "FAIL",
			left("1\t1\t16.0\t1.00\t1", "\no/r\t1\t6.0\ttest\t5.0\t0\t\t\t\t", "2",
				func(s string) string { return movedReportsCILeft(s, b, "2") + movedReportsCILeft(s, c, "3") }), "run list -R o/r --branch story/b ", 1},
		{"a PR answered with no branch is left out", "BADPR", left("0\t0\t\t\t0", "", "3", func(s string) string {
			return movedReportsCILeft(s, "gh api repos/o/r/pulls/%: no branch", "1", "2", "3")
		}), "", 0},
		{"a gh call over 10 seconds is a failure", "SLOW", left("2\t3\t7.0\t1.50\t0", "\no/r\t2\t7.0\tlint\t7.0\t0\t\t\t\t", "1",
			func(s string) string { return movedReportsCILeft(s, "gh api repos/o/r/pulls/%: over 10 s", "1") }), "", 0},
		{"the row and the table keep the PRs gh could read", "FAILB", onlyB, "", 0},
		{"another PR's run list failing twice does not stand in for b's error", "FAILB FLAKY=c", onlyB, "run list -R o/r --branch story/c ", 3},
		{"an earlier attempt gh cannot read is named by its own call, tried three times", "ATTEMPT",
			movedReportsCIHead + "2\t3\t7.0\t2.00\t1\nci health: gh could not read 1 of 3 PRs, left out" +
				movedReportsCILeft("ci health", "gh api repos/o/r/actions/runs/32/attempts/1: HTTP 502: Bad Gateway", "3") +
				movedReportsCITime + "\no/r\t3\t6.0\tlint\t7.0\t0\t\t\t\t", "runs/32/attempts/1\n", 3},
		{"a run list that fails twice on a reset connection still counts", "FLAKY=b", whole, "run list -R o/r --branch story/b ", 3},
		{"a try that answers with no JSON after two that failed names that", "FLAKY=b BADJSON",
			left("2\t2\t12.0\t0.50\t1", "\no/r\t2\t7.0\tlint\t7.0\t0\t\t\t\t", "1", func(s string) string {
				return movedReportsCILeft(s, "gh run list -R o/r --branch story/b --limit 200: an answer that is not JSON", "2")
			}), "", 0},
		{"once the hourly limit is spent, no more REST calls", "RATELIMIT", left("0\t0\t\t\t0", "", "3", func(s string) string {
			return movedReportsCILeft(s, "gh api repos/o/r/pulls/1: "+limit, "1") + movedReportsCILeft(s, "gh api repos/o/r/pulls/%: not tried: "+limit, "2", "3")
		}), "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			log := t.TempDir() + "/gh.log"
			env := movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS=ci_health", "G="+root+"/gh", "LOG="+log, "GITHUB_CASE=x "+tc.gh+" ")
			_, out := movedReportsRun(t, p, env, "flow", "--since", "2020-01-01", "--until", "2020-01-01")
			if got := movedReportsCISection(out); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
			b, err := os.ReadFile(log)
			tellMust(t, err)
			calls := 0
			for _, l := range strings.SplitAfter(string(b), "\n") {
				rest := strings.HasPrefix(l, "api ") || strings.HasPrefix(l, "run ")
				if strings.Contains(l, tc.call) && rest {
					calls++
				}
			}
			if tc.calls > 0 && calls != tc.calls {
				t.Errorf("%d REST calls holding %q; want %d, in:\n%s", calls, tc.call, tc.calls, b)
			}
		})
	}
}

// The windows ci_health counts days in. If the default window lost a day or its line, a PR built in both
// weeks counted in its earlier, a PR's older head or the listing's first page alone were timed, or the
// change were not this week's median less the last's, a case fails. If flow took its today from the
// clock and not SWARM_DASH_NOW, the last two cases hold e's PR or start on another day.
func TestMovedReportsCIHealthWindows(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	now := time.Now().UTC()
	ago := func(n int) string { return now.AddDate(0, 0, -n).Format(time.DateOnly) }
	p := movedReportsCIProject(t, root, ago)
	// Each run's today is noon of its day, so no case meets a day's turn.
	flow := func(day int, args ...string) string {
		noon := time.Date(now.Year(), now.Month(), now.Day()-day, 12, 0, 0, 0, time.UTC)
		env := movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS=ci_health", "G="+root+"/gh", "LOG="+root+"/gh.log", fmt.Sprintf("SWARM_DASH_NOW=%d", noon.Unix()))
		_, out := movedReportsRun(t, p, env, append([]string{"flow"}, args...)...)
		return movedReportsCISection(out)
	}
	movedReportsIs(t, "with no since, the PRs of the last 30 days, and a line that says so", flow(0),
		"PRs from the last 30 days, "+ago(30)+" on; --since sets the start\n"+movedReportsCIHead+"3\t5\t19.0\t0.00\t0"+movedReportsCITime+"\no/r\t3\t13.0\ttest\t10.0\t0\t\t\t\t")
	movedReportsIs(t, "the last 7 days against the 7 before", flow(0, "--since", ago(6)),
		movedReportsCIHead+"2\t3\t19.0\t0.00\t0"+movedReportsCITime+"\no/r\t2\t11.5\ttest\t9.0\t1\t13.0\ttest\t10.0\t-1.5")
	movedReportsIs(t, "with today set 3 days back, the 7 days to that day hold f and g alone", flow(3, "--since", ago(9)),
		movedReportsCIHead+"2\t4\t19.5\t0.00\t0"+movedReportsCITime+"\no/r\t2\t16.0\ttest\t13.0\t0\t\t\t\t")
	first, _, _ := strings.Cut(flow(3), "\n")
	movedReportsIs(t, "with today set 3 days back and no since, the window starts 30 days before it", first, "PRs from the last 30 days, "+ago(33)+" on; --since sets the start")
}
