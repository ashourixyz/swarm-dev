package main

// The cases tests/flow_test.sh held of the flaky tests flow's ci_health section ends with.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// movedReportsFlakyGh answers from the files under G, and with an HTTP 404 where there is none. gh's
// hourly limit is spent on run 2004's log, and where LIMITED says; each call is a line of LOG.
const movedReportsFlakyGh = `#!/bin/sh
echo "$*" >> "$LOG"
limit() { echo 'gh: API rate limit exceeded for user ID 1. (HTTP 403)' >&2; exit 1; }
gone() { echo 'HTTP 404: Not Found' >&2; exit 1; }
pr() { printf 'https://github.com/o/r/pull/%s\tMERGED\t%sT12:00:00Z\t%sT10:00:00Z\t0\n' "$1" "$2" "$2"; }
case "$LIMITED $*" in "pulls api repos/o/r/pulls/9"|"log90 run view 90 "*|"listing api --paginate --slurp repos/o/z/"*|*" run view 2004 "*) limit ;;
  "pull404 api repos/o/r/pulls/9") gone ;; esac
case "$*" in
  "pr list --head story/u1"*) pr 9 2026-10-06 ;;
  "pr list --head story/t"*) pr "${4#story/t}" 2026-10-01 ;;
  "pr view "*) echo 2026-10-01T10:00:00Z ;;
  "api --paginate --slurp repos/o/z/actions/runs?created="*) echo '[]' ;;
  "api --paginate --slurp repos/o/r/actions/runs?created="*) c="${4#*created=}"; cat "$G/runs-${c%%&*}" 2>/dev/null || gone ;;
  "api --paginate --slurp repos/o/r/actions/runs/91/attempts/1/jobs?per_page=100") cat "$G/jobs-91-1" ;;
  "api --paginate --slurp repos/o/r/pulls/"*) n="${4#repos/o/r/pulls/}"; cat "$G/commits-${n%%/*}" ;;
  "api repos/o/r/pulls/"*) cat "$G/pull-${2##*/}" ;;
  "run list -R o/r --branch story/"*) cat "$G/runs-$(echo "$6" | tr / -)" ;;
  "api repos/o/r/actions/runs/"*) cat "$G/attempt-$(echo "$2" | cut -d/ -f6,8 | tr / -)" 2>/dev/null || gone ;;
  "run view "*) cat "$G/log-$3-$7" 2>/dev/null || gone ;;
esac
`

// movedReportsFlakyListing is GitHub's runs for a created filter, slurped into one page of total runs.
// Each run is "<id> <head> <workflow> <event> <conclusion> <attempts> <created>".
func movedReportsFlakyListing(total int, runs ...string) string {
	var list []string
	for _, r := range runs {
		w := strings.Fields(r)
		list = append(list, fmt.Sprintf(`{"id":%s,"head_sha":%q,"name":%q,"event":%q,"status":"completed","conclusion":%q,"run_attempt":%s,"created_at":%q}`,
			w[0], w[1], w[2], w[3], w[4], w[5], w[6]))
	}
	return fmt.Sprintf(`[{"total_count":%d,"workflow_runs":[%s]}]`, total, strings.Join(list, ","))
}

// movedReportsFlakyRun is a run in gh run list's answer, given as movedReportsFlakyListing's are, that
// was updated at updated.
func movedReportsFlakyRun(run, updated string) string {
	w := strings.Fields(run)
	return fmt.Sprintf(`{"databaseId":%s,"headSha":%q,"workflowName":%q,"event":%q,"status":"completed","conclusion":%q,"attempt":%s,"createdAt":%q,"startedAt":%q,"updatedAt":%q}`,
		w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[6], updated)
}

// movedReportsFlakyProjects makes root's gh stub, its answers and two projects: root/t of o/r, with PRs
// #1 to #7 (t1 and t3 of epic e1 on t1's branch, t2, t4 and t5 of e2 on t4's, t6, which gh cannot read,
// and t7 of e3 on t4's), and root/u of o/z, with u1's PR #9 on o/r.
//
// root/t's go.mod names the module example.com/m. Of o/r's runs of 10-01 to 10-03, runs 10 (TestA, its
// log holding a byte that is not UTF-8), 11 (TestE), 21 and 24 (TestC), 25 (TestF), all of cmd/swarm, and
// main's 30 (TestC twice, and once internal/hung, which timed out and names no test) are flaky. Run 20 is
// red alone on its head; run 22's log and 26's first attempt gh cannot read; run 27's log holds a bash
// test file's line and a package that did not build; run 23 is green the first time. Run 30's log also
// holds a subtest's --- FAIL: line, and quotes FAIL lines of z and y that are not go test's own.
func movedReportsFlakyProjects(t *testing.T, root string) {
	t.Helper()
	g := root + "/gh/"
	var agents string
	for n, epic := range []string{"epic: e1\n", "", "epic: e1\n", "epic: e2\n", "epic: e2\n", "epic: e3\n", "epic: e3\n"} {
		s := "t" + strconv.Itoa(n+1)
		tellWrite(t, root+"/t/docs/stories/"+s+".md", "---\nkind: code\nstatus: ready\n"+epic+"---\n")
		agents += movedReportsFlowBuild("2026-10-01", s, "-")
	}
	tellWrite(t, root+"/t/.swarm/agents.tsv", agents)
	tellWrite(t, root+"/t/go.mod", "module example.com/m\n\ngo 1.27\n")
	tellWrite(t, root+"/u/docs/stories/u1.md", "---\nkind: code\nstatus: ready\n---\n")
	tellWrite(t, root+"/u/.swarm/agents.tsv", movedReportsFlowBuild("2026-10-06", "u1", "-"))
	for dir, repo := range map[string]string{"t": "r", "u": "z"} {
		movedReportsGit(t, root+"/"+dir, "init", "-q")
		movedReportsGit(t, root+"/"+dir, "remote", "add", "origin", "https://github.com/o/"+repo+".git")
	}
	for pr, v := range map[string]string{"1": "t1 a1", "2": "t2 b1", "3": "t1 a1", "4": "t4 c4", "5": "t4 c4", "7": "t4 c4", "9": "u1 c4"} {
		branch, sha, _ := strings.Cut(v, " ")
		tellWrite(t, g+"pull-"+pr, `{"head":{"ref":"story/`+branch+`"}}`)
		tellWrite(t, g+"commits-"+pr, `[[{"sha":"`+sha+`"}]]`)
	}
	const day1 = " 2026-10-01T"
	run10, run11 := "10 a1 CI pull_request success 2"+day1+"10:00:00Z", "11 a1 CI pull_request failure 2"+day1+"09:00:00Z"
	run30 := "30 m1 CI push success 3 2026-10-02T09:00:00Z"
	var capped []string
	for i := 1000; i <= 1100; i++ { // 101 reruns: past the flaky tests' cap of 100 gh calls
		capped = append(capped, fmt.Sprintf("%d s%d CI push success 2 2026-10-04T10:00:00Z", i, i))
		tellWrite(t, fmt.Sprintf("%sattempt-%d-1", g, i), `{"conclusion":"cancelled"}`)
	}
	at := "test-shard (1)\tRun this shard's tests\t2026-10-01T10:05:00Z "
	log := func(lines ...string) string { return at + strings.Join(lines, "\n"+at) + "\n" }
	const pkg = "example.com/m/cmd/swarm"
	failed := func(pkg string, tests ...string) string { // go test's lines for a package and its failed tests
		var lines []string
		for _, name := range tests {
			lines = append(lines, "--- FAIL: "+name+" (0.01s)", "    --- FAIL: "+name+"/sub (0.01s)", "        x_test.go:3: no")
		}
		return strings.Join(append(lines, "FAIL", "FAIL\t"+pkg+"\t4.012s", "FAIL"), "\n"+at)
	}
	c := log(failed(pkg, "TestC"), "FAIL a check: want 'FAIL\texample.com/m/z\t3.012s', got ''", "  FAIL\texample.com/m/y\t3.012s", "> FAIL\texample.com/m/y\t3.012s")
	for name, body := range map[string]string{
		"runs-story-t1": "[" + movedReportsFlakyRun(run11, "2026-10-01T09:00:00Z") + "," + movedReportsFlakyRun(run10, "2026-10-01T10:00:00Z") + "]",
		"runs-story-t2": "[]",
		"runs-story-t4": "[" + movedReportsFlakyRun("40 c4 CI pull_request success 1"+day1+"10:00:00Z", "2026-10-01T10:00:00Z") + "]",
		"runs-story-u1": "[" + movedReportsFlakyRun("91 c4 CI pull_request success 1 2026-10-06T10:00:00Z", "2026-10-06T10:05:00Z") + "]",
		"jobs-91-1":     `[{"jobs":[{"name":"test","run_attempt":1,"started_at":"2026-10-06T10:00:00Z","completed_at":"2026-10-06T10:04:00Z"}]}]`,
		"runs-2026-10-01..2026-10-03": movedReportsFlakyListing(12, run11, run10, "20 b1 CI pull_request failure 2"+day1+"10:00:00Z", "21 b1 CI push success 2"+day1+"11:00:00Z",
			"22 b1 lint pull_request success 2"+day1+"10:00:00Z", "23 b1 zizmor pull_request success 1"+day1+"10:00:00Z", "24 b1 CI merge_group success 4"+day1+"12:00:00Z",
			"25 b1 test schedule failure 3"+day1+"13:00:00Z", "26 b1 docs pull_request success 2"+day1+"14:00:00Z", "27 b1 go pull_request success 2"+day1+"08:00:00Z", run30),
		"runs-2026-10-02..2026-10-03": movedReportsFlakyListing(1, run30),
		"runs-2026-10-04..2026-10-04": movedReportsFlakyListing(101, capped...),
		"runs-2026-10-05..2026-10-05": movedReportsFlakyListing(4, "2001 x1 CI push success 2 2026-10-05T08:00:00Z", "2002 x2 CI push success 2 2026-10-05T09:00:00Z",
			"2003 x3 CI push success 2 2026-10-05T10:00:00Z", "2004 x3 CI push success 2 2026-10-05T10:30:00Z"),
		"runs-2026-10-06..2026-10-06": movedReportsFlakyListing(1, "90 c9 CI push success 2 2026-10-06T10:00:00Z"),
		"runs-2026-10-07..2026-10-07": movedReportsFlakyListing(1, "50 e5 CI push success 2 2026-10-07T10:00:00Z"),
		"runs-2026-10-08..2026-10-08": movedReportsFlakyListing(5, "60 e6 CI push success 1 2026-10-08T10:00:00Z"),
		"log-10-1":                    log("\xff", failed(pkg, "TestA"), "FAIL a check in it", failed(pkg, "TestA")),
		"log-11-1":                    log(failed(pkg, "TestE")), "log-11-2": log(failed(pkg, "TestE")),
		"log-20-1": log(failed(pkg, "TestB")), "log-20-2": log(failed(pkg, "TestB")),
		"log-21-1": c, "log-24-1": c, "log-24-3": c, "log-30-1": c, "log-30-2": log(failed(pkg, "TestC"), "panic: test timed out after 30m0s", failed("example.com/m/internal/hung")),
		"log-25-1": log(failed(pkg, "TestF")), "log-27-1": log("FAIL tests/h_test.sh 2s", "FAIL\t"+pkg+" [build failed]"), "log-2003-1": log(failed("example.com/other", "TestG")),
	} {
		tellWrite(t, g+name, body)
	}
	for conclusion, attempts := range map[string]string{"success": "24-2 25-2",
		"failure": "10-1 11-1 20-1 21-1 22-1 24-1 24-3 25-1 27-1 30-1 30-2 90-1 2001-1 2002-1 2003-1 2004-1"} {
		for _, a := range strings.Fields(attempts) {
			tellWrite(t, g+"attempt-"+a, `{"conclusion":"`+conclusion+`"}`)
		}
	}
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsFlakyGh)
}

// The tests a head's red attempts failed before a green one, each by its package and name. If a run were
// counted once per attempt or per PR that shares it, a run alone and red were a flake, two tests of one
// package shared a row, a subtest had one, a log's quoted FAIL line were read as go test's, the module's
// path stayed on a row, or --epic read another epic's runs, a table changes. If what gh did not list or could not
// read were not named, or a "none" line came after it, its case fails. If the reads went on past the cap
// or gh's hourly limit, or lost what they had read, or came before the CI time table, the last cases do.
func TestMovedReportsFlakyTests(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	movedReportsFlakyProjects(t, root)
	const (
		head  = "test\tflaky_runs\tlast_seen\texample_run"
		runs  = "https://github.com/o/r/actions/runs"
		limit = "flaky tests: stopped at gh's rate limit (gh: API rate limit exceeded for user ID 1. (HTTP 403)): "
	)
	row := func(test string, n int, day, run string) string {
		return fmt.Sprintf("\n%s\t%d\t2026-10-%s\t%s/%s", test, n, day, runs, run)
	}
	for _, tc := range []struct {
		name, project, limited, args, want string
		call                               string // the start of a gh call's line, and how many calls start with it
		calls                              int
	}{
		{"each test by its runs, worst first, with what was not read", "t", "", "--since 2026-10-01 --until 2026-10-03",
			head + row("cmd/swarm TestC", 3, "02", "30/attempts/1") + row("internal/hung", 1, "02", "30/attempts/2") + row("cmd/swarm TestF", 1, "01", "25/attempts/1") + row("cmd/swarm TestA", 1, "01", "10/attempts/1") + row("cmd/swarm TestE", 1, "01", "11/attempts/1") +
				"\nflaky tests: gh listed 11 of the 12 runs of o/r created 2026-10-01..2026-10-03, the newest; the rest are left out" +
				"\nflaky tests: left out " + runs + "/26: gh api repos/o/r/actions/runs/26/attempts/1: HTTP 404: Not Found" +
				"\nflaky tests: could not read " + runs + "/22/attempts/1: gh run view 22 -R o/r --attempt 1 --log-failed: HTTP 404: Not Found" +
				"\nflaky tests: 1 of the 7 flaky runs whose failed logs were read have no FAIL <package> <n>s line from go test",
			"api repos/o/r/actions/runs/10/attempts/1", 2}, // once for each of the two PRs that share the run
		{"with an epic, its PRs' own runs alone, one two PRs share once", "t", "", "--since 2026-10-01 --until 2026-10-03 --epic e1",
			head + row("cmd/swarm TestA", 1, "01", "10/attempts/1") + row("cmd/swarm TestE", 1, "01", "11/attempts/1"), "", 0},
		{"with an epic and no flaky run, none in the runs read", "t", "", "--since 2026-10-01 --until 2026-10-03 --epic e2", "flaky tests: none in the 1 runs read", "", 0},
		{"with an epic and a PR gh cannot read, no none line", "t", "", "--since 2026-10-01 --until 2026-10-03 --epic e3", "", "", 0},
		{"with no PR in the window, the project's origin is still read", "t", "", "--since 2026-10-02 --until 2026-10-03",
			head + row("internal/hung", 1, "02", "30/attempts/2") + row("cmd/swarm TestC", 1, "02", "30/attempts/1"), "", 0},
		{"with no until, the runs created on since's UTC day and after", "t", "", "--since 2026-10-01",
			"flaky tests: left out the runs of o/r created >=2026-10-01: gh api --paginate --slurp repos/o/r/actions/runs?created=%3E%3D2026-10-01&per_page=100: HTTP 404: Not Found", "", 0},
		{"the reads stop at 100 gh calls, the listing and 99 runs' attempts", "t", "", "--since 2026-10-04 --until 2026-10-04",
			"flaky tests: stopped at its cap of 100 gh invocations: 2 of 101 runs that may be flaky not read in full", "api ", 100},
		{"the reads stop at gh's hourly limit and keep what they read", "t", "", "--since 2026-10-05 --until 2026-10-05",
			head + row("example.com/other TestG", 1, "05", "2003/attempts/1") + "\n" + limit + "4 of 4 runs that may be flaky not read in full", "api repos/o/r/actions/runs/2", 2},
		{"a run whose attempts gh cannot read leaves no none line", "t", "", "--since 2026-10-07 --until 2026-10-07",
			"flaky tests: left out " + runs + "/50: gh api repos/o/r/actions/runs/50/attempts/1: HTTP 404: Not Found", "", 0},
		{"a listing cut short leaves no none line", "t", "", "--since 2026-10-08 --until 2026-10-08",
			"flaky tests: gh listed 1 of the 5 runs of o/r created 2026-10-08..2026-10-08, the newest; the rest are left out", "", 0},
		{"the repo of a PR gh could not read is still listed", "u", "pull404", "--since 2026-10-06 --until 2026-10-06",
			"flaky tests: could not read " + runs + "/90/attempts/1: gh run view 90 -R o/r --attempt 1 --log-failed: HTTP 404: Not Found", "", 0},
		{"a limit the flaky tests hit leaves the CI time table whole", "u", "log90", "--since 2026-10-06 --until 2026-10-06",
			"o/r\t1\t5.0\ttest\t4.0\t0\t\t\t\t\n" + limit + "1 of 1 runs that may be flaky not read in full", "", 0},
		{"a limit while listing a later repo keeps the earlier one's runs", "u", "listing", "--since 2026-10-06 --until 2026-10-06",
			"o/r\t1\t5.0\ttest\t4.0\t0\t\t\t\t\n" + limit + "the runs of o/z not listed; 1 of 1 runs that may be flaky not read in full", "", 0},
		{"a limit spent before leaves the listings unread, with no none line", "u", "pulls", "--since 2026-10-06 --until 2026-10-06",
			limit + "the runs of o/r, o/z not listed", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			log := t.TempDir() + "/gh.log"
			env := movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS=ci_health", "G="+root+"/gh", "LOG="+log, "LIMITED="+tc.limited)
			if !strings.Contains(tc.args, "--until") {
				env = append(env, "TZ=Etc/GMT-14") // a local day ahead of UTC's, so a local window start would name another day
			}
			_, out := movedReportsRun(t, root+"/"+tc.project, env, append([]string{"flow"}, strings.Fields(tc.args)...)...)
			var got []string
			for _, l := range strings.Split(movedReportsFlowSection(out, "ci_health"), "\n") {
				if strings.HasPrefix(l, "test\t") || strings.Contains(l, "\t"+runs+"/") || strings.HasPrefix(l, "flaky tests:") || tc.project == "u" && strings.HasPrefix(l, "o/r\t") {
					got = append(got, l)
				}
			}
			if got := strings.Join(got, "\n"); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s\nin:\n%s", got, tc.want, out)
			}
			b, err := os.ReadFile(log)
			tellMust(t, err)
			if n := strings.Count("\n"+string(b), "\n"+tc.call); tc.calls > 0 && n != tc.calls {
				t.Errorf("%d gh calls start %q; want %d, in:\n%s", n, tc.call, tc.calls, b)
			}
		})
	}
}
