package main

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// If _ci-gate needed the frame, CI's board-only gate, which runs it with no project, would stop at
// the frame's exit 2 and never reach ci_gate's registry: this goes red. The arguments name no mode,
// so no mode runs, whichever modes are registered.
func TestCIGateRunsWithoutTheFrame(t *testing.T) {
	r := runFixture(t, []string{"PATH=/usr/bin"}, "", "_ci-gate")
	want := "error ci_gate takes <mode> <owner/repo> [<arg>...]\n"
	if r.code != 3 || r.stdout != want || r.stderr != "" || len(r.writes) != 0 {
		t.Errorf("_ci-gate with no frame: code %d, stdout %q, stderr %q, wrote %q; want 3, %q, nothing, no file",
			r.code, r.stdout, r.stderr, r.writes, want)
	}
}

// If the wiring handed the modes the call's stdout as their stderr, or no stderr, main's warnings
// would land in its answer or nowhere: this goes red. It also fails when the store or the streams
// are swapped.
func TestCIGateDepsCarryTheCallsStreams(t *testing.T) {
	var stdout, stderr bytes.Buffer
	st := &recordingStore{}
	d := ciGateDeps(&call{stdout: &stdout, stderr: &stderr, store: st})
	if d.Stdout != &stdout || d.Stderr != &stderr || d.Store != st {
		t.Errorf("ciGateDeps gave Stdout %p, Stderr %p, Store %p; want the call's %p, %p, %p",
			d.Stdout, d.Stderr, d.Store, &stdout, &stderr, st)
	}
	if d.Getenv == nil || d.Now == nil || d.Sleep == nil {
		t.Errorf("ciGateDeps left Getenv, Now or Sleep unset: %v, %v, %v", d.Getenv != nil, d.Now != nil, d.Sleep != nil)
	}
	// A poll cache lock holds the pid. With 0, which the store never calls alive, every other reader
	// would release the lock as a dead reader's and read gh for itself.
	if d.Pid != os.Getpid() {
		t.Errorf("ciGateDeps gave Pid %d; want this process's, %d", d.Pid, os.Getpid())
	}
	// queued and stop would get nil, or a stand-in that catches nothing, in place of signals.go's.
	if !sameFunc(d.StopContext, stopContext) || !sameFunc(d.IgnoreStops, ignoreStops) {
		t.Errorf("ciGateDeps gave StopContext %p and IgnoreStops %p; want signals.go's stopContext and ignoreStops",
			d.StopContext, d.IgnoreStops)
	}
}

// sameFunc reports whether got is the top-level function want, as a func value cannot be compared
// with ==. A nil got is never want.
func sameFunc(got, want any) bool {
	g := reflect.ValueOf(got)
	return !g.IsNil() && g.Pointer() == reflect.ValueOf(want).Pointer()
}

// qmSHA is the merge commit the queue-main process tests read, qmSHA7 its short form, and qmBefore
// the base's head before the merge queue pushed it.
const (
	qmSHA    = "abc1234def5678abc1234def5678abc1234def56"
	qmSHA7   = "abc1234"
	qmBefore = "0123456789abcdef0123456789abcdef01234567"
)

// qmReleaseRuns is the path of release.yml's runs list, which queue-main reads for its push runs.
const qmReleaseRuns = "/actions/workflows/release.yml/runs"

// qmStub is the gh the queue-main process tests run. It logs each call to $QM_DIR/gh.log and answers
// from the files under $QM_DIR: main requires test from GitHub Actions; the merge queue ran ci.yml on
// the commit, green, and the push's ci.yml run is still going; the merge queue's push to main, from
// qmBefore, changed src/a.go, and runs ci.yml and release.yml. The nth read of release.yml's push runs
// answers release-<n>.json, else release.json. It counts n from gh.log, never from a counter file it
// rewrites: queue-main's deadline SIGKILLs the gh call still going, and a stub killed between the
// rewrite's truncate and its write would leave the count empty.
const qmStub = `#!/bin/sh
echo "$*" >> "$QM_DIR/gh.log"
case "$*" in
*"/rules/branches/main?"*) cat "$QM_DIR/rules.json" ;;
*"/branches/main/protection") echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
*"/actions/runs?head_sha=` + qmSHA + `&event=merge_group&"*) cat "$QM_DIR/group.json" ;;
*"/commits/` + qmSHA + `/check-runs?"*) cat "$QM_DIR/checks.json" ;;
*"/commits/` + qmSHA + `/status?"*) echo '{"state": "pending", "total_count": 0, "statuses": []}' ;;
*"/contents/.github/workflows?ref=` + qmSHA + `") cat "$QM_DIR/listing.json" ;;
*"/contents/.github/workflows/ci.yml?ref=` + qmSHA + `") printf 'on:\n  push:\n    branches: [main]\n  merge_group:\n' ;;
*"/contents/.github/workflows/release.yml?ref=` + qmSHA + `") printf 'on:\n  push:\n    branches: [main]\n' ;;
*"/activity?ref=main&per_page=100") echo '[{"before": "` + qmBefore + `", "after": "` + qmSHA + `", "activity_type": "merge_queue_merge"}]' ;;
*"/compare/` + qmBefore + `...` + qmSHA + `") echo '{"status": "ahead", "files": [{"filename": "src/a.go", "status": "modified"}]}' ;;
*"` + qmReleaseRuns + `?head_sha=` + qmSHA + `&event=push&"*)
  n=$(grep -c '` + qmReleaseRuns + `' "$QM_DIR/gh.log")
  f="$QM_DIR/release-$n.json"
  [ -f "$f" ] || f="$QM_DIR/release.json"
  cat "$f" ;;
*) echo "the stub has no answer for $*" >&2; exit 1 ;;
esac
`

// qmFiles are the stub's answers but release.yml's push runs.
var qmFiles = map[string]string{
	"rules.json": `[{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": false,
		"required_status_checks": [{"context": "test", "integration_id": 15368}]},
		"ruleset_source_type": "Repository", "ruleset_source": "o/r", "ruleset_id": 1}]`,
	"group.json": `{"total_count": 1, "workflow_runs": [{"id": 101, "name": "CI", "path": ".github/workflows/ci.yml",
		"head_sha": "` + qmSHA + `", "event": "merge_group", "status": "completed", "conclusion": "success",
		"run_attempt": 1, "check_suite_id": 201, "html_url": "https://github.com/o/r/actions/runs/101"}]}`,
	"checks.json": `{"total_count": 2, "check_runs": [
		{"id": 301, "name": "test", "head_sha": "` + qmSHA + `", "status": "completed", "conclusion": "success",
		 "html_url": "https://github.com/o/r/actions/runs/101/job/301", "app": {"id": 15368, "slug": "github-actions"},
		 "check_suite": {"id": 201}},
		{"id": 302, "name": "test", "head_sha": "` + qmSHA + `", "status": "in_progress", "conclusion": null,
		 "html_url": "https://github.com/o/r/actions/runs/102/job/302", "app": {"id": 15368, "slug": "github-actions"},
		 "check_suite": {"id": 202}}]}`,
	"listing.json": `[{"type": "file", "name": "ci.yml", "path": ".github/workflows/ci.yml"},
		{"type": "file", "name": "release.yml", "path": ".github/workflows/release.yml"}]`,
}

// qmRelease is a page of release.yml's push runs on qmSHA, one run with status and conclusion (JSON),
// or none when status is "".
func qmRelease(status, conclusion string) string {
	if status == "" {
		return `{"total_count": 0, "workflow_runs": []}`
	}
	return `{"total_count": 1, "workflow_runs": [{"id": 103, "name": "Release", "path": ".github/workflows/release.yml",
		"head_branch": "main", "head_sha": "` + qmSHA + `", "event": "push", "status": "` + status + `", "conclusion": ` + conclusion + `,
		"run_attempt": 1, "check_suite_id": 203, "html_url": "https://github.com/o/r/actions/runs/103"}]}`
}

// qmGHRun is one run of the binary's `_ci-gate queue-main` on the stub: its exit, stdout and stderr,
// the calls the stub logged and how many of them read release.yml's push runs. A read the deadline cut
// short counts, as the stub logs a call before it answers.
type qmGHRun struct {
	code           int
	stdout, stderr string
	calls          []string
	polls          int
}

// qmStubDir writes qmStub as gh, the release.yml answers named in release and the rest from qmFiles
// to a new folder, and returns it and the env a queue-main run on the stub takes.
func qmStubDir(t *testing.T, release map[string]string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"gh": qmStub}
	maps.Copy(files, qmFiles)
	maps.Copy(files, release)
	for name, text := range files {
		writeExecutable(t, filepath.Join(dir, name), text)
	}
	return dir, []string{"PATH=" + dir + ":/usr/bin:/bin", "QM_DIR=" + dir}
}

// runQueueMain runs `swarm _ci-gate queue-main o/r <qmSHA> main <seconds> <poll>` with qmStub as
// gh, the release.yml answers named in release, and the rest from qmFiles.
func runQueueMain(t *testing.T, seconds, poll string, release map[string]string) qmGHRun {
	t.Helper()
	dir, env := qmStubDir(t, release)
	code, stdout, stderr := runMain(t, env, "", "_ci-gate", "queue-main", "o/r", qmSHA, "main", seconds, poll)
	r := qmGHRun{code: code, stdout: stdout, stderr: stderr}
	if b, err := os.ReadFile(filepath.Join(dir, "gh.log")); err == nil {
		r.calls = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
	for _, call := range r.calls {
		if strings.Contains(call, qmReleaseRuns+"?") {
			r.polls++
		}
	}
	return r
}

// If queue-main, its merge queue run covering ci.yml, read ci.yml's push runs (or any workflow's but
// release.yml's), it would wait on what the queue already ran; if it printed ok before release.yml's
// push run went green, or anything but full and exit 5 once that run went red, never started or
// outlasted the seconds, the caller would skip a wait it still needs. Each goes red.
func TestCIGateQueueMain(t *testing.T) {
	for _, c := range []struct {
		name, seconds string
		release       map[string]string
		code          int
		stdout        string
		polls         int // 0 for any number but none
	}{
		{"pending then green", "60",
			map[string]string{"release-1.json": qmRelease("in_progress", "null"), "release.json": qmRelease("completed", `"success"`)},
			0, "ok queue " + qmSHA7 + "\n", 2},
		{"red", "60", map[string]string{"release.json": qmRelease("completed", `"failure"`)},
			5, "full red on " + qmSHA7 + ": Release (failure) https://github.com/o/r/actions/runs/103\n", 1},
		{"missing", "5", map[string]string{"release.json": qmRelease("", "")},
			5, "full timed out after 5s: .github/workflows/release.yml (no push run on " + qmSHA7 + ")\n", 0},
		{"past the seconds", "5", map[string]string{"release.json": qmRelease("in_progress", "null")},
			5, "full timed out after 5s: Release (in_progress)\n", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := runQueueMain(t, c.seconds, "0.2", c.release)
			if r.code != c.code || r.stdout != c.stdout || r.stderr != "" {
				t.Errorf("queue-main: exit %d, stdout %q, stderr %q; want %d, %q, nothing", r.code, r.stdout, r.stderr, c.code, c.stdout)
			}
			if want := qmWantPolls(c.polls); (c.polls != 0 && r.polls != c.polls) || (c.polls == 0 && r.polls < 2) {
				t.Errorf("queue-main read release.yml's push runs %d times; want %s", r.polls, want)
			}
			for _, call := range r.calls {
				if strings.Contains(call, "/runs") && !strings.Contains(call, "event=merge_group") &&
					!strings.Contains(call, qmReleaseRuns+"?") {
					t.Errorf("queue-main read %q; want no runs read but the merge queue's and release.yml's push runs", call)
				}
			}
		})
	}
}

// qmCacheCase is the TestCIGateQueueMain case qmCacheRun re-runs, as -test.run names it, and the line
// the child prints once it passed. qmCacheTimeout bounds that child, and qmCacheKept is how many
// entries a queue-main run on qmStub keeps: the listing at qmSHA, ci.yml and release.yml.
const (
	qmCacheCase    = "^TestCIGateQueueMain$/^pending_then_green$"
	qmCachePassed  = "--- PASS: TestCIGateQueueMain/pending_then_green"
	qmCacheTimeout = "-test.timeout=2m"
	qmCacheKept    = 3
)

// If TestMain stopped setting SWARM_WORKFLOW_CACHE empty, a builder's go test ./cmd/swarm, whose pane
// carries the lead's value, would write the queue-main fixture's workflows into the real project's
// cache folder: this goes red. It re-runs this test binary for one queue-main case, whose reads are at
// qmSHA, a full 40-hex commit as the cache keeps, with the variable naming a 0700 folder in that
// child's environment, and finds the folder empty after. First, as a positive control, a queue-main
// run that gets the variable in its own env keeps its reads, so an empty folder means the variable
// never reached the _ci-gate child, not that the cache keeps none of qmStub's reads.
func TestCIGateTestsKeepNoWorkflowCache(t *testing.T) {
	t.Parallel()
	_, env := qmStubDir(t, map[string]string{"release.json": qmRelease("completed", `"success"`)})
	kept := qmCacheDir(t)
	if code, stdout, stderr := runMain(t, append(env, mainWorkflowCacheVar+"="+kept), "",
		"_ci-gate", "queue-main", "o/r", qmSHA, "main", "60", "0.2"); code != 0 {
		t.Fatalf("queue-main with the cache on: exit %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
	}
	if n := qmCacheEntries(t, kept); n != qmCacheKept {
		t.Fatalf("queue-main with %s in its env kept %d entries; want %d", mainWorkflowCacheVar, n, qmCacheKept)
	}

	dir := qmCacheDir(t)
	child := exec.Command(os.Args[0], "-test.run="+qmCacheCase, "-test.v", qmCacheTimeout)
	child.Env = append(os.Environ(), mainWorkflowCacheVar+"="+dir)
	out, err := child.CombinedOutput()
	if err != nil || !strings.Contains(string(out), qmCachePassed) {
		t.Fatalf("re-running %s: %v; want it to pass, printing %q:\n%s", qmCacheCase, err, qmCachePassed, out)
	}
	if n := qmCacheEntries(t, dir); n != 0 {
		t.Errorf("go test with %s=%s in its env left %d entries there; want none", mainWorkflowCacheVar, dir, n)
	}
}

// qmCacheDir is a new folder at the one mode the workflow-file cache uses (0700), as t.TempDir's own
// folders are made at 0777 less the umask.
func qmCacheDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "workflow-cache")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// qmCacheEntries is how many files dir holds.
func qmCacheEntries(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

// qmWantPolls is what TestCIGateQueueMain's failure says it wanted for a case's polls: that number,
// or more than one for 0.
func qmWantPolls(polls int) string {
	if polls == 0 {
		return "more than one"
	}
	return strconv.Itoa(polls)
}
