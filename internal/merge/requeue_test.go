package merge

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	requeueTestRepo  = "o/r"
	requeueTestGroup = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	requeueTestHead  = "1111111111111111111111111111111111111111"
	requeueTestMod   = "github.com/x/m"
	requeueTestPkg   = requeueTestMod + "/internal/a" // the package that fails in requeueFlake's merge group
	// requeueTestBase is main's commit the queue built the group on, which GitHub's branch name ends with.
	requeueTestBase = "cccccccccccccccccccccccccccccccccccccccc"
	requeueTestRun  = "api repos/o/r/actions/runs/900"
	requeueTestLine = "dequeued (failed_checks): test-shard (2) (failure) https://github.com/o/r/actions/runs/900/job/11; " +
		"test (failure) https://github.com/o/r/actions/runs/900/job/12; shellcheck (in_progress)"
)

// requeueHost answers each gh call from answers, by its words joined with spaces, and fails any other
// with "no answer", which requeue passes on as an error. An answer that starts with requeueFails fails
// with the rest as its stderr.
type requeueHost struct {
	answers map[string]string
	calls   []string
}

// requeueFails starts a recorded answer that is a gh failure.
const requeueFails = "FAILS "

// requeueLineKey is the answers' key for the dequeue line requeueRun passes, when not requeueTestLine.
const requeueLineKey = "the dequeue line"

// requeueBoardKey is the answers' key for the board paths requeueRun passes, when not requeueTestBoard.
const requeueBoardKey = "the board paths"

// requeueTestBoard is the board's paths as merge.sh's board_paths gives them for board_dir = board.
const requeueTestBoard = "board/stories/\nboard/epics/\nboard/hld/\nboard/Board.base\nboard/.obsidian/\nboard/retros/*.md"

// requeueTestCompare is the answers' key for the compare that lists the PR's files.
const requeueTestCompare = "api repos/o/r/compare/main..." + requeueTestHead

func (h *requeueHost) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls = append(h.calls, call)
	out, ok := h.answers[call]
	switch {
	case !ok:
		return failed(1, "no answer\n")
	case strings.HasPrefix(out, requeueFails):
		return failed(1, strings.TrimPrefix(out, requeueFails))
	}
	return answered(out)
}

// requeueJobRun is a check run of run 900, job id, with that job's URL.
func requeueJobRun(name, conclusion, id string) string {
	return fmt.Sprintf(`{"name":%q,"status":"completed","conclusion":%q,"html_url":"https://github.com/o/r/actions/runs/900/job/%s"}`, name, conclusion, id)
}

// requeueLog is lines as a job's log holds them: a timestamp first, some with colour.
func requeueLog(lines ...string) string {
	var b strings.Builder
	b.WriteString("\uFEFF")
	for _, l := range lines {
		b.WriteString("2026-12-09T06:24:14.9964726Z " + l + "\n")
	}
	return b.String()
}

// requeueCI is a workflow whose test job needs every test-shard, as CI's go-checks needs its shards.
const requeueCI = `name: CI
on:
  merge_group:
jobs:
  test-shard:   # the shards
    runs-on: ubuntu-latest
    strategy:
      matrix:
        shard: [1, 2]
  shellcheck:
    runs-on: ubuntu-latest
  test:
    needs: test-shard
    if: always()
`

// requeueFlake is a dequeue that was a flake: test-shard (2) failed on requeueTestPkg alone, test
// is red after it, and the PR changes only bin/x.sh. On the head, test-shard (1) ran the package green.
func requeueFlake() map[string]string {
	commit := "repos/o/r/commits/"
	return map[string]string{
		requeueTestRun: `{"event":"merge_group","head_branch":"gh-readonly-queue/main/pr-7-` + requeueTestBase +
			`","head_sha":"` + requeueTestGroup + `","path":".github/workflows/ci.yml"}`,
		"api --paginate " + commit + requeueTestGroup + "/check-runs?per_page=100": `{"total_count":3,"check_runs":[` +
			requeueJobRun("test-shard (2)", "failure", "11") + "," + requeueJobRun("test", "failure", "12") + "," +
			requeueJobRun("shellcheck", "success", "13") + "]}",
		"api --paginate " + commit + requeueTestGroup + "/status?per_page=100": `{"total_count":0,"statuses":[]}`,
		"api --allow-escape-sequences repos/o/r/actions/jobs/11/logs": requeueLog("ok  \t"+requeueTestMod+"/internal/b\t2.0s",
			"--- FAIL: TestA (0.00s)", "FAIL", "\x1b[31mFAIL\t"+requeueTestPkg+"\t136.0s\x1b[0m", "FAIL"),
		"api --allow-escape-sequences repos/o/r/actions/jobs/12/logs":                                                   requeueLog("##[error]Process completed with exit code 1."),
		"api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=" + requeueTestGroup: requeueCI,
		requeueTestCompare: `{"files":[{"filename":"bin/x.sh","status":"modified"}]}`,
		"api --paginate " + commit + requeueTestHead + "/check-runs?per_page=100": `{"total_count":2,"check_runs":[` +
			requeueJobRun("go-checks", "success", "20") + "," + requeueJobRun("test-shard (1)", "success", "21") + "]}",
		"api --paginate " + commit + requeueTestHead + "/status?per_page=100":                        `{"total_count":0,"statuses":[]}`,
		"api --allow-escape-sequences repos/o/r/actions/jobs/20/logs":                                requeueLog("ok  \t" + requeueTestMod + "/cmd/swarm\t12.3s"),
		"api --allow-escape-sequences repos/o/r/actions/jobs/21/logs":                                requeueLog("ok  \t" + requeueTestPkg + "\t120.0s"),
		"api -H Accept: application/vnd.github.raw repos/o/r/contents/go.mod?ref=" + requeueTestHead: "module " + requeueTestMod + "\n\ngo 1.25\n",
	}
}

// requeueGoFlake is requeueFlake with go-checks red in place of the shard: TestX failed in the
// module's cmd/swarm package, which passed in go-checks on the head.
func requeueGoFlake() map[string]string {
	a := requeueFlake()
	a["api --paginate repos/o/r/commits/"+requeueTestGroup+"/check-runs?per_page=100"] = `{"total_count":1,"check_runs":[` +
		requeueJobRun("go-checks", "failure", "14") + "]}"
	a["api --allow-escape-sequences repos/o/r/actions/jobs/14/logs"] = requeueLog("--- FAIL: TestX (0.00s)", "FAIL",
		"FAIL\t"+requeueTestMod+"/cmd/swarm\t18.437s", "ok  \t"+requeueTestMod+"/internal/y\t1.0s")
	a[requeueLineKey] = "dequeued (failed_checks): go-checks (failure) https://github.com/o/r/actions/runs/900/job/14; test-shard (3) (in_progress)"
	return a
}

// requeueOldGhAnswers is requeueFlake on a gh older than --allow-escape-sequences: each log read with the
// flag fails on it, and the read without it gives the log.
func requeueOldGhAnswers() map[string]string {
	a := requeueFlake()
	for k, v := range a {
		if path, ok := strings.CutPrefix(k, "api --allow-escape-sequences "); ok {
			a[k] = requeueFails + "unknown flag: --allow-escape-sequences\n\nUsage:  gh api <endpoint> [flags]\n\nFlags:\n  --cache duration\n"
			a["api "+path] = v
		}
	}
	return a
}

// requeueBoardFlake is requeueFlake for a board-only PR: it changes a story and a retro, and its head
// has no check run, as CI's board-only gate skips the tests, so any read of the head fails.
func requeueBoardFlake() map[string]string {
	a := requeueFlake()
	a[requeueTestCompare] = `{"files":[{"filename":"board/stories/s.md","status":"removed"},{"filename":"board/retros/v1.0.0.md","previous_filename":"board/stories/r.md","status":"renamed"}]}`
	for k := range a {
		if strings.Contains(k, requeueTestHead) && k != requeueTestCompare {
			delete(a, k)
		}
	}
	return a
}

// requeueRun runs requeue on answers, edited by edit, and gives its exit and line.
func requeueRun(t *testing.T, answers map[string]string, edit func(map[string]string)) (int, string) {
	t.Helper()
	if edit != nil {
		edit(answers)
	}
	line, ok := answers[requeueLineKey]
	if !ok {
		line = requeueTestLine
	}
	board, ok := answers[requeueBoardKey]
	if !ok {
		board = requeueTestBoard
	}
	var out bytes.Buffer
	code := runMode(modes, Deps{Host: &requeueHost{answers: answers}, Stdout: &out},
		[]string{"requeue", requeueTestRepo, "7", requeueTestHead, "main", line, board})
	return code, strings.TrimSpace(out.String())
}

// If requeue stops saying yes to a dequeue whose only red checks are a Go package the PR leaves
// alone (and the job that rolls the shards up), or go-checks alone, this goes red: queue_merge would then
// stop on every flake again.
func TestRequeueSaysFlake(t *testing.T) {
	cases := []struct {
		name    string
		answers map[string]string
		want    string
	}{
		{"a test file", requeueFlake(), "flake " + requeueTestPkg},
		{"a Go package", requeueGoFlake(), "flake " + requeueTestMod + "/cmd/swarm"},
		{"a gh older than --allow-escape-sequences", requeueOldGhAnswers(), "flake " + requeueTestPkg},
		// If a board-only PR is judged as a code PR again, this goes red: its head runs no test, so
		// the merge queue's first flaky test would drop it for good.
		{"a board-only PR whose head ran no test", requeueBoardFlake(), "board-flake " + requeueTestPkg},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, line := requeueRun(t, c.answers, nil)
			if code != requeueYes || line != c.want {
				t.Errorf("requeue = %d %q; want %d %q", code, line, requeueYes, c.want)
			}
		})
	}
}

// Each case is a dequeue that is no flake. If requeue says yes to one, this goes red: queue_merge
// would requeue a PR whose own change, or a failure that is no test's, broke the queue's run.
func TestRequeueSaysNo(t *testing.T) {
	group := "api --paginate repos/o/r/commits/" + requeueTestGroup + "/check-runs?per_page=100"
	compare := requeueTestCompare
	noOK := func(a map[string]string) {
		a["api --allow-escape-sequences repos/o/r/actions/jobs/21/logs"] = requeueLog("ok  \t" + requeueTestMod + "/internal/b\t3.0s")
	}
	cases := []struct {
		name    string
		answers map[string]string
		edit    func(map[string]string)
		want    string
	}{
		{"the PR changes the failing file", requeueFlake(), func(a map[string]string) {
			a[compare] = `{"files":[{"filename":"internal/a/a.go","status":"modified"}]}`
		}, "no #7 changes internal/a, which failed"},
		{"the PR renamed the failing file", requeueFlake(), func(a map[string]string) {
			a[compare] = `{"files":[{"filename":"internal/c/a.go","previous_filename":"internal/a/a.go","status":"renamed"}]}`
		}, "no #7 changes internal/a, which failed"},
		{"the PR changes the failing Go package's folder", requeueGoFlake(), func(a map[string]string) {
			a[compare] = `{"files":[{"filename":"cmd/swarm/x.go","status":"modified"}]}`
		}, "no #7 changes cmd/swarm, which failed"},
		{"the file did not pass on the head", requeueFlake(), noOK, "no " + requeueTestPkg + " did not pass on the head 1111111"},
		// The board-only cases: if a PR with a file off the board, a board README or no board at all
		// reads as board-only, or a board-only PR skips a check of the merge group, this goes red.
		{"a board file beside a code file", requeueFlake(), func(a map[string]string) {
			noOK(a)
			a[compare] = `{"files":[{"filename":"board/stories/s.md","status":"modified"},{"filename":"bin/x.sh","status":"modified"}]}`
		}, "no " + requeueTestPkg + " did not pass on the head 1111111"},
		{"a code file renamed onto the board", requeueFlake(), func(a map[string]string) {
			noOK(a)
			a[compare] = `{"files":[{"filename":"board/stories/s.md","previous_filename":"bin/x.sh","status":"renamed"}]}`
		}, "no " + requeueTestPkg + " did not pass on the head 1111111"},
		{"a board README", requeueFlake(), func(a map[string]string) {
			noOK(a)
			a[compare] = `{"files":[{"filename":"board/stories/README.md","status":"modified"}]}`
		}, "no " + requeueTestPkg + " did not pass on the head 1111111"},
		{"a board file with no board paths", requeueFlake(), func(a map[string]string) {
			noOK(a)
			a[compare] = `{"files":[{"filename":"board/stories/s.md","status":"modified"}]}`
			a[requeueBoardKey] = ""
		}, "no " + requeueTestPkg + " did not pass on the head 1111111"},
		{"a board-only PR whose red job names no test", requeueBoardFlake(), func(a map[string]string) {
			a[group] = `{"total_count":2,"check_runs":[` + requeueJobRun("test-shard (2)", "failure", "11") + "," +
				requeueJobRun("shellcheck", "failure", "12") + "]}"
		}, "no shellcheck is red and names no failing test"},
		{"a board-only PR whose compare may be cut short", requeueBoardFlake(), func(a map[string]string) {
			a[compare] = `{"files":[` + strings.Repeat(`{"filename":"board/stories/s.md"},`, CompareFiles-1) + `{"filename":"board/stories/t.md"}]}`
		}, fmt.Sprintf("no the compare of main with 1111111 lists %d files, so it may not list them all", CompareFiles)},
		{"a red job that names no test and needs none", requeueFlake(), func(a map[string]string) {
			a[group] = `{"total_count":2,"check_runs":[` + requeueJobRun("test-shard (2)", "failure", "11") + "," +
				requeueJobRun("shellcheck", "failure", "12") + "]}"
		}, "no shellcheck is red and names no failing test"},
		{"a roll-up whose shard names no test", requeueFlake(), func(a map[string]string) {
			a["api --allow-escape-sequences repos/o/r/actions/jobs/11/logs"] = requeueLog("##[error]x.go:5:7: X redeclared in this block")
		}, "no test-shard (2) is red and names no failing test"},
		{"a Go package that did not build", requeueGoFlake(), func(a map[string]string) {
			a["api --allow-escape-sequences repos/o/r/actions/jobs/14/logs"] = requeueLog("FAIL\t"+requeueTestMod+"/cmd/swarm [build failed]",
				"FAIL\t"+requeueTestMod+"/internal/y\t1.0s")
			// internal/y passed on the head, so only the package that did not build makes this no flake.
			a["api --allow-escape-sequences repos/o/r/actions/jobs/20/logs"] = requeueLog("ok  \t" + requeueTestMod + "/internal/y\t1.0s")
		}, "no go-checks's log shows a Go package that did not build"},
		{"a red check that is no Actions job", requeueFlake(), func(a map[string]string) {
			a[group] = `{"total_count":1,"check_runs":[{"name":"ext","status":"completed","conclusion":"failure","html_url":"https://ci.example/1"}]}`
		}, "no ext (failure) is not an Actions job"},
		{"a red commit status", requeueFlake(), func(a map[string]string) {
			a["api --paginate repos/o/r/commits/"+requeueTestGroup+"/status?per_page=100"] = `{"total_count":1,"statuses":[{"context":"deploy","state":"failure"}]}`
		}, "no the commit status deploy is failure"},
		{"a dequeue line that names no job", requeueFlake(), func(a map[string]string) {
			a[requeueLineKey] = "dequeued (failed_checks): no red check on the merge group's commit bbbbbbb"
		}, "no the dequeue line names no Actions job of o/r"},
		{"a run that is no merge group's", requeueFlake(), func(a map[string]string) {
			a[requeueTestRun] = `{"event":"pull_request","head_branch":"story/s","head_sha":"` + requeueTestHead + `","path":".github/workflows/ci.yml"}`
		}, "no run 900 is a pull_request run on story/s, not #7's merge group"},
		{"another PR's merge group", requeueFlake(), func(a map[string]string) {
			a[requeueTestRun] = `{"event":"merge_group","head_branch":"gh-readonly-queue/main/pr-70-` + requeueTestBase +
				`","head_sha":"` + requeueTestGroup + `","path":".github/workflows/ci.yml"}`
		}, "no run 900 is a merge_group run on gh-readonly-queue/main/pr-70-" + requeueTestBase + ", not #7's merge group"},
		{"a Go package outside the module", requeueGoFlake(), func(a map[string]string) {
			a["api -H Accept: application/vnd.github.raw repos/o/r/contents/go.mod?ref="+requeueTestHead] = "module example.com/other\n"
		}, "no " + requeueTestMod + "/cmd/swarm is not a package of example.com/other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, line := requeueRun(t, c.answers, c.edit)
			if code != requeueNo || line != c.want {
				t.Errorf("requeue = %d %q; want %d %q", code, line, requeueNo, c.want)
			}
		})
	}
}

// If a gh read that fails turns into a yes or a no, this goes red: a read that fails is an error,
// and queue_merge stops on it as it stops on a no.
func TestRequeueReadFails(t *testing.T) {
	code, line := requeueRun(t, requeueFlake(), func(a map[string]string) {
		delete(a, "api --allow-escape-sequences repos/o/r/actions/jobs/11/logs")
	})
	if code != ciError || !strings.HasPrefix(line, "error gh api --allow-escape-sequences repos/o/r/actions/jobs/11/logs: no answer") {
		t.Errorf("requeue = %d %q; want %d and the failed read", code, line, ciError)
	}
}

// If the workflow reader misses a job's needs in any form CI's workflows write it (one key, a [a, b]
// list, a - list), or a job's name:, or takes a nested key for a job, this goes red: a roll-up would
// stop every requeue, or a job's needs would be read from the wrong block.
func TestRequeueJobsReadsNeeds(t *testing.T) {
	text := `on: push
jobs:
  a:
    runs-on: x
    steps:
      - name: not the job's name
        needs: [not, these]
  b:
    name: "Bee"   # shown so
    needs: [a, 'c']
  c:
    needs:
      - a
      - b
  d: {runs-on: x}
  e:
    needs: a
other:
  f:
    needs: a
`
	got := requeueJobs(text)
	want := []requeueJob{{key: "a"}, {key: "b", name: "Bee", needs: []string{"a", "c"}}, {key: "c", needs: []string{"a", "b"}}, {key: "e", needs: []string{"a"}}}
	if !slices.EqualFunc(got, want, func(x, y requeueJob) bool {
		return x.key == y.key && x.name == y.name && slices.Equal(x.needs, y.needs)
	}) {
		t.Errorf("requeueJobs = %+v; want %+v", got, want)
	}
	for check, key := range map[string]string{"Bee": "b", "Bee (1)": "b", "c": "c", "e (x, y)": "e"} {
		if j, ok := requeueJobFor(got, check); !ok || j.key != key {
			t.Errorf("requeueJobFor(%q) = %q %v; want %q", check, j.key, ok, key)
		}
	}
	if j, ok := requeueJobFor(got, "b"); ok {
		t.Errorf("requeueJobFor(%q) = %q; want none, as b is shown as Bee", "b", j.key)
	}
}
