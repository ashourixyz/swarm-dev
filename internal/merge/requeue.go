package merge

// The requeue mode, `requeue <owner/repo> <pr> <head> <base> <dequeue line> <board paths>`: whether a PR the merge
// queue dropped on red checks may go back in the queue at the same head. queue_merge (bin/lib/merge.sh)
// runs it once, on a `dequeued (failed_checks)` line, and requeues only when it exits 0. It is the Go's
// own: no Python ci_gate had it.
//
// The merge group is the one the dequeue line's first job URL ran on: that run must be a merge_group
// run of the PR into base. GitHub names its branch gh-readonly-queue/<base>/pr-<n>-<the base's commit>,
// so the branch alone cannot tell this enqueue's group from an earlier one.
//
// It says yes only when every red check on the merge group's commit is a test job, each failing file
// those jobs name is one the PR's diff leaves alone, and each passed on the PR's own head. A red job
// that names no failing test passes only as a roll-up: a job its workflow says needs one of the red
// jobs that does, such as CI's `test`, which is red when a `test-shard` is.
//
// A board-only PR, whose every file is on <board paths> (merge.sh's board_paths, one a line) and none
// a README.md, as behind judges the board's files, touches no test. CI's board-only gate runs no test
// on its head, so nothing there could show one passed: requeue skips both of those checks for it, and
// keeps every other one.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

func init() { registerMode("requeue", requeueMode) }

// requeue's exits but the error, ciError (3).
const (
	requeueYes = 0 // a flake: queue the same head again
	requeueNo  = 1 // not one: stop as the dequeue stops
)

// requeueArgs is how many arguments requeue reads after <owner/repo>: <pr>, <head>, <base>, <dequeue
// line>, <board paths>.
const requeueArgs = 5

// requeueUsage is requeue's error for a command line short of its arguments.
const requeueUsage = "requeue takes <owner/repo> <pr> <head> <base> <dequeue line> <board paths>"

// requeueFlakeWord starts requeue's yes line for a PR that passed every check, and requeueBoardWord
// the one for a board-only PR, whose tests did not run on its head.
const (
	requeueFlakeWord = "flake"
	requeueBoardWord = "board-flake"
)

// The lines requeue reads in a job's log, once each line's timestamp and colour are off.
var (
	// A job's URL, as GitHub gives an Actions check run's html_url: the run's id, then the job's.
	requeueJobURL = regexp.MustCompile(`^https://github\.com/[^/]+/[^/]+/actions/runs/([0-9]+)/job/([0-9]+)$`)
	// The same, as the dequeue line names a red check's, after its " (<conclusion>) ".
	requeueLineJob = regexp.MustCompile(`\) https://github\.com/([^/ ]+/[^/ ]+)/actions/runs/([0-9]+)/job/[0-9]+(?:;|$)`)
	// The colour codes a log holds, and the timestamp GitHub puts first on each line.
	requeueColour = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	requeueStamp  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+Z `)
	// scripts/test.sh's line for a test file that failed or ran out of time, and for one that passed.
	requeueShFail = regexp.MustCompile(`^(?:FAIL (\S+_test\.sh) [0-9]+s|TIMEOUT (\S+_test\.sh) after [0-9]+s)$`)
	requeueShOK   = regexp.MustCompile(`^ok   (\S+_test\.sh) [0-9]+s$`)
	// go test's line for a package whose tests failed, for one that did not build or set up, and for
	// one that passed.
	requeueGoFail   = regexp.MustCompile(`^FAIL\t(\S+)\t[0-9.]+s$`)
	requeueGoBroken = regexp.MustCompile(`^FAIL\t\S+ \[`)
	requeueGoOK     = regexp.MustCompile(`^ok  \t(\S+)\t`)
	// A matrix job's check name, "<job> (<values>)".
	requeueMatrix = regexp.MustCompile(`^(.*) \([^()]*\)$`)
	// go.mod's module line.
	requeueModule = regexp.MustCompile(`(?m)^module[ \t]+(\S+)[ \t]*$`)
)

// requeueTest is one failing test a red job names: a test file scripts/test.sh ran, or a Go package.
// families are the check names, matrix values off, of the jobs that named it.
type requeueTest struct {
	name     string // the file's path, or the package's import path
	goPkg    bool
	families []string
}

// requeueRed is one red check run on the merge group's commit, with the job and run its URL names.
type requeueRed struct {
	name, run, job string
	tests          []string // the names of the tests its log says failed
}

// requeueWait is one run of requeue: its arguments, and the job logs and workflows it has read.
type requeueWait struct {
	h                   hostCalls
	repo, n, head, base string
	line                string   // the dequeue line
	board               []string // the board's paths, as merge.sh's board_paths gives them
	logs                map[string]string
	runs                map[string]requeueRunInfo
	tests               map[string]*requeueTest
	order               []string // the tests' names as first read, for the line
}

// requeueMode is requeue's arm: `flake <test>, <test>...`, or `board-flake <test>, <test>...` for a
// board-only PR, and exit 0; or `no <why>` and exit 1.
func requeueMode(d Deps, repo string, args []string) (int, error) {
	if len(args) < requeueArgs {
		return 0, errors.New(requeueUsage)
	}
	w := &requeueWait{h: hostCalls{d.Host}, repo: repo, n: args[0], head: args[1], base: args[2], line: args[3],
		logs: map[string]string{}, runs: map[string]requeueRunInfo{}, tests: map[string]*requeueTest{}}
	for _, b := range strings.Split(args[4], "\n") { // outcome-scan: ok requeue's fifth argument, the board paths, not events.tsv's outcome
		if b != "" {
			w.board = append(w.board, b)
		}
	}
	flakes, word, why, err := w.judge(context.Background())
	if err != nil {
		return 0, err
	}
	return requeueSay(d.Stdout, word, flakes, why), nil
}

// requeueSay prints requeue's line and gives its exit: no and why when why is set, else word and the
// flakes.
func requeueSay(out io.Writer, word string, flakes []string, why string) int {
	// The exit says what requeue found; a stdout that cannot take the line cannot be told so either.
	if why != "" {
		_, _ = fmt.Fprintln(out, "no "+why)
		return requeueNo
	}
	_, _ = fmt.Fprintln(out, word+" "+strings.Join(flakes, ", "))
	return requeueYes
}

// judge gives the failing tests and the yes line's word when the dequeue was a flake, or why it was
// not one. A gh read that fails is an error, which stops the merge as a refusal does.
func (w *requeueWait) judge(ctx context.Context) ([]string, string, string, error) {
	flakes, why, err := w.flakes(ctx)
	if why != "" || err != nil {
		return nil, "", why, err
	}
	files, why, err := w.files(ctx)
	if why != "" || err != nil {
		return nil, "", why, err
	}
	if requeueBoardOnly(files, w.board) {
		return flakes, requeueBoardWord, "", nil
	}
	if why, err := w.untouched(ctx, files); why != "" || err != nil {
		return nil, "", why, err
	}
	if why, err := w.passedOnHead(ctx); why != "" || err != nil {
		return nil, "", why, err
	}
	return flakes, requeueFlakeWord, "", nil
}

// flakes gives the failing tests when every red check on the merge group's commit names them or rolls
// up into one that does, or why it is no flake.
func (w *requeueWait) flakes(ctx context.Context) ([]string, string, error) {
	sha, why, err := w.group(ctx)
	if why != "" || err != nil {
		return nil, why, err
	}
	reds, why, err := w.redJobs(ctx, sha)
	if why != "" || err != nil {
		return nil, why, err
	}
	if why, err := w.rollUps(ctx, sha, reds); why != "" || err != nil {
		return nil, why, err
	}
	return w.order, "", nil
}

// group is the merge group's commit: the head commit of the run the dequeue line's first job URL names,
// once that run reads as a merge_group run of the PR into base.
func (w *requeueWait) group(ctx context.Context) (string, string, error) {
	m := requeueLineJob.FindStringSubmatch(w.line)
	if m == nil || !strings.EqualFold(m[1], w.repo) {
		return "", "the dequeue line names no Actions job of " + w.repo, nil
	}
	run, err := w.run(ctx, m[2])
	if err != nil {
		return "", "", err
	}
	if run.Event != "merge_group" || !strings.HasPrefix(run.HeadBranch, "gh-readonly-queue/"+w.base+"/pr-"+w.n+"-") || run.HeadSHA == "" {
		return "", fmt.Sprintf("run %s is a %s run on %s, not #%s's merge group", m[2], run.Event, run.HeadBranch, w.n), nil
	}
	return run.HeadSHA, "", nil
}

// requeueRunInfo is what requeue reads of a workflow run.
type requeueRunInfo struct {
	Event      string `json:"event"`
	HeadBranch string `json:"head_branch"`
	HeadSHA    string `json:"head_sha"`
	Path       string `json:"path"`
}

// run is the workflow run id, read once.
func (w *requeueWait) run(ctx context.Context, id string) (requeueRunInfo, error) {
	if r, ok := w.runs[id]; ok {
		return r, nil
	}
	out, err := w.h.gh(ctx, "api", "repos/"+w.repo+"/actions/runs/"+id)
	if err != nil {
		return requeueRunInfo{}, err
	}
	var r requeueRunInfo
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return requeueRunInfo{}, fmt.Errorf("run %s's read is not a run: %w", id, err)
	}
	w.runs[id] = r
	return r, nil
}

// redJobs is each red check run on sha, with the tests its log says failed. A red commit status, a
// red check that is no Actions job and a log that shows a Go package that did not build are each why
// it is no flake.
func (w *requeueWait) redJobs(ctx context.Context, sha string) ([]requeueRed, string, error) {
	runs, sts, err := w.h.checkReads(ctx, checkCall{repo: w.repo, sha: sha})
	if err != nil {
		return nil, "", err
	}
	for _, s := range sts {
		if state := pyGet(s, "state"); !isStr(state, "success") && !isStr(state, "pending") {
			return nil, fmt.Sprintf("the commit status %s is %s", Str(pyGet(s, "context")), Str(state)), nil
		}
	}
	var reds []requeueRed
	for _, r := range runs {
		concl := pyGet(r, "conclusion")
		if !isStr(pyGet(r, "status"), "completed") || slices.ContainsFunc(okConclusions, func(ok string) bool { return isStr(concl, ok) }) {
			continue
		}
		name := Str(pyGet(r, "name"))
		m := requeueJobURL.FindStringSubmatch(Str(pyGet(r, "html_url")))
		if m == nil {
			return nil, fmt.Sprintf("%s (%s) is not an Actions job", name, Str(concl)), nil
		}
		red := requeueRed{name: name, run: m[1], job: m[2]}
		log, err := w.log(ctx, red.job)
		if err != nil {
			return nil, "", err
		}
		tests, broken := requeueFailed(log)
		if broken {
			return nil, fmt.Sprintf("%s's log shows a Go package that did not build", name), nil
		}
		for _, t := range tests {
			w.add(t, requeueFamily(name))
			red.tests = append(red.tests, t.name)
		}
		reds = append(reds, red)
	}
	if len(reds) == 0 {
		return nil, "no check is red on the merge group's commit " + cutRunes(sha, shortSHA), nil
	}
	return reds, "", nil
}

// add records t, failing in a job of family, once by name.
func (w *requeueWait) add(t requeueTest, family string) {
	have, ok := w.tests[t.name]
	if !ok {
		have = &requeueTest{name: t.name, goPkg: t.goPkg}
		w.tests[t.name] = have
		w.order = append(w.order, t.name)
	}
	if !slices.Contains(have.families, family) {
		have.families = append(have.families, family)
	}
}

// rollUps passes each red job that names no failing test when its workflow, as it stands on sha, says
// it needs a job that is red in the same run and names one. Any other such job is why it is no flake.
func (w *requeueWait) rollUps(ctx context.Context, sha string, reds []requeueRed) (string, error) {
	jobs := map[string][]requeueJob{} // by run id
	for _, r := range reds {
		if len(r.tests) > 0 {
			continue
		}
		if _, ok := jobs[r.run]; !ok {
			text, err := w.workflow(ctx, r.run, sha)
			if err != nil {
				return "", err
			}
			jobs[r.run] = requeueJobs(text)
		}
		if !requeueRollsUp(jobs[r.run], r, reds) {
			return fmt.Sprintf("%s is red and names no failing test", r.name), nil
		}
	}
	return "", nil
}

// requeueRollsUp reports whether r, a red job that names no failing test, needs a job of its own run
// that is red and names one, as its workflow's jobs have it.
func requeueRollsUp(jobs []requeueJob, r requeueRed, reds []requeueRed) bool {
	j, ok := requeueJobFor(jobs, r.name)
	if !ok {
		return false
	}
	return slices.ContainsFunc(reds, func(o requeueRed) bool {
		if o.run != r.run || len(o.tests) == 0 {
			return false
		}
		k, ok := requeueJobFor(jobs, o.name)
		return ok && slices.Contains(j.needs, k.key)
	})
}

// files is the PR's files as the compare of base...head gives them, a renamed file's old path too, or
// why it is no flake: a compare that may have cut its list short.
func (w *requeueWait) files(ctx context.Context) ([]string, string, error) {
	list, err := w.h.filesCompare(ctx, filesCall{repo: w.repo, base: w.base, sha: w.head})
	if err != nil {
		return nil, "", err
	}
	if len(list) >= compareFiles {
		return nil, fmt.Sprintf("the compare of %s with %s lists %d files, so it may not list them all", w.base, cutRunes(w.head, shortSHA), len(list)), nil
	}
	var files []string
	for _, f := range list {
		if o, ok := f.(*Object); ok {
			for _, k := range []string{"filename", "previous_filename"} {
				if p, ok := pyGet(o, k).(string); ok && p != "" {
					files = append(files, p)
				}
			}
		}
	}
	return files, "", nil
}

// untouched is why it is no flake when one of the PR's files touches a failing test: the file itself,
// or a file in the folder of a Go package. It reads go.mod at the head for the module's path.
func (w *requeueWait) untouched(ctx context.Context, files []string) (string, error) {
	var err error
	module := ""
	for _, name := range w.order {
		t := w.tests[name]
		where := t.name
		if t.goPkg {
			if module == "" {
				if module, err = w.module(ctx); err != nil {
					return "", err
				}
				if module == "" {
					return fmt.Sprintf("go.mod at %s names no module, so %s cannot be placed", cutRunes(w.head, shortSHA), t.name), nil
				}
			}
			dir, ok := requeueDir(module, t.name)
			if !ok {
				return fmt.Sprintf("%s is not a package of %s", t.name, module), nil
			}
			where = dir
		}
		if slices.ContainsFunc(files, func(f string) bool { return requeueTouches(f, where, t.goPkg) }) {
			return fmt.Sprintf("#%s changes %s, which failed", w.n, where), nil
		}
	}
	return "", nil
}

// requeueBoardOnly reports whether the PR's files are all on the board: each on board's paths, as
// onBoard reads them, and none a README.md, which a test may check. With no file or no board it is
// false.
func requeueBoardOnly(files, board []string) bool {
	if len(files) == 0 || len(board) == 0 {
		return false
	}
	return !slices.ContainsFunc(files, func(f string) bool {
		return f[strings.LastIndexByte(f, '/')+1:] == behindReadme || !onBoard(f, board)
	})
}

// requeueDir is pkg's folder in the module: "" for the module's own root package, and false for a
// package outside it.
func requeueDir(module, pkg string) (string, bool) {
	if pkg == module {
		return "", true
	}
	dir, ok := strings.CutPrefix(pkg, module+"/")
	return dir, ok
}

// requeueTouches reports whether a change to file touches where: the test file itself, or for a Go
// package, any file under its folder (the root package's folder holds them all).
func requeueTouches(file, where string, goPkg bool) bool {
	if !goPkg {
		return file == where
	}
	return where == "" || strings.HasPrefix(file, where+"/")
}

// passedOnHead is why it is no flake when a failing test did not pass on the PR's head: no green job
// there has its ok line.
func (w *requeueWait) passedOnHead(ctx context.Context) (string, error) {
	runs, _, err := w.h.checkReads(ctx, checkCall{repo: w.repo, sha: w.head})
	if err != nil {
		return "", err
	}
	for _, name := range w.order {
		t := w.tests[name]
		passed, err := w.passed(ctx, runs, t)
		if err != nil {
			return "", err
		}
		if !passed {
			return fmt.Sprintf("%s did not pass on the head %s", t.name, cutRunes(w.head, shortSHA)), nil
		}
	}
	return "", nil
}

// passed reports whether a green Actions job among runs logs t as passed. It reads the jobs of a family
// t failed in first, then the rest: a Go package a macOS job failed passes in go-checks on the head.
func (w *requeueWait) passed(ctx context.Context, runs []*Object, t *requeueTest) (bool, error) {
	for _, same := range []bool{true, false} {
		for _, r := range runs {
			m := requeueJobURL.FindStringSubmatch(Str(pyGet(r, "html_url")))
			if m == nil || !isStr(pyGet(r, "conclusion"), "success") || slices.Contains(t.families, requeueFamily(Str(pyGet(r, "name")))) != same {
				continue
			}
			log, err := w.log(ctx, m[2])
			if err != nil {
				return false, err
			}
			if slices.Contains(requeuePassed(log, t.goPkg), t.name) {
				return true, nil
			}
		}
	}
	return false, nil
}

// log is the job's log, read once, each line with its timestamp and colour taken off.
func (w *requeueWait) log(ctx context.Context, job string) (string, error) {
	if log, ok := w.logs[job]; ok {
		return log, nil
	}
	// gh api refuses to print a log's colour codes without the flag, even into a pipe; a gh older
	// than the flag prints them anyway, and does not know it. Its refusal ends in usage text, and gh's
	// Err keeps only the last line, so any failed read is tried once without the flag. When that fails
	// too, the first read's error is the one to name.
	path := "repos/" + w.repo + "/actions/jobs/" + job + "/logs"
	out, err := w.h.gh(ctx, "api", "--allow-escape-sequences", path)
	var failed *Err
	if errors.As(err, &failed) {
		if plain, again := w.h.gh(ctx, "api", path); again == nil {
			out, err = plain, nil
		}
	}
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimPrefix(out, "\uFEFF"), "\n")
	for i, l := range lines {
		lines[i] = requeueStamp.ReplaceAllString(requeueColour.ReplaceAllString(l, ""), "")
	}
	w.logs[job] = strings.Join(lines, "\n")
	return w.logs[job], nil
}

// workflow is the text, at sha, of the workflow file that run ran.
func (w *requeueWait) workflow(ctx context.Context, id, sha string) (string, error) {
	run, err := w.run(ctx, id)
	if err != nil {
		return "", err
	}
	if run.Path == "" {
		return "", fmt.Errorf("run %s names no workflow file", id)
	}
	return w.h.gh(ctx, "api", "-H", "Accept: application/vnd.github.raw", "repos/"+w.repo+"/contents/"+run.Path+"?ref="+sha)
}

// module is the module path go.mod names at the head, "" when it names none.
func (w *requeueWait) module(ctx context.Context) (string, error) {
	out, err := w.h.gh(ctx, "api", "-H", "Accept: application/vnd.github.raw", "repos/"+w.repo+"/contents/go.mod?ref="+w.head)
	if err != nil {
		return "", err
	}
	if m := requeueModule.FindStringSubmatch(out); m != nil {
		return m[1], nil
	}
	return "", nil
}

// requeueFailed is the tests a job's log says failed, in the order it names them, and broken when it
// shows a Go package that did not build or set up.
func requeueFailed(log string) ([]requeueTest, bool) {
	var tests []requeueTest
	for _, l := range strings.Split(log, "\n") {
		if requeueGoBroken.MatchString(l) {
			return nil, true
		}
		if m := requeueShFail.FindStringSubmatch(l); m != nil {
			tests = append(tests, requeueTest{name: m[1] + m[2]}) // one of the two is empty
		} else if m := requeueGoFail.FindStringSubmatch(l); m != nil {
			tests = append(tests, requeueTest{name: m[1], goPkg: true})
		}
	}
	return tests, false
}

// requeuePassed is the test files, or with goPkg the Go packages, a job's log says passed.
func requeuePassed(log string, goPkg bool) []string {
	ok := requeueShOK
	if goPkg {
		ok = requeueGoOK
	}
	var names []string
	for _, l := range strings.Split(log, "\n") {
		if m := ok.FindStringSubmatch(l); m != nil {
			names = append(names, m[1])
		}
	}
	return names
}

// requeueFamily is a check's name with a matrix job's values taken off: "test-shard (3)" is
// "test-shard".
func requeueFamily(check string) string {
	if m := requeueMatrix.FindStringSubmatch(check); m != nil {
		return m[1]
	}
	return check
}

// requeueJob is one job of a workflow: its key under jobs:, its name: when it has one, and the keys
// of the jobs its needs: names.
type requeueJob struct {
	key, name string
	needs     []string
}

// requeueJobFor is the job whose check runs are named check: one named so, or with no name: one keyed
// so, either way with a matrix job's values after it. A name that GitHub fills in from an expression
// matches no check.
func requeueJobFor(jobs []requeueJob, check string) (requeueJob, bool) {
	for _, j := range jobs {
		shown := j.key
		if j.name != "" {
			shown = j.name
		}
		if strings.Contains(shown, "${{") {
			continue
		}
		if check == shown || requeueFamily(check) == shown {
			return j, true
		}
	}
	return requeueJob{}, false
}

// requeueJobs is the jobs a workflow's text holds, as far as requeue reads it: each key one level
// under a top-level jobs:, and the name: and needs: one level under that. needs: may be one key, a
// [a, b] list, or a - list on the lines after it. A form it does not read leaves the job no needs,
// so no red job rolls up into it.
func requeueJobs(text string) []requeueJob {
	var jobs []requeueJob
	in, keyAt, bodyAt, cur, listing := false, -1, -1, -1, false
	for _, raw := range strings.Split(text, "\n") {
		line := requeueUncomment(raw)
		body := strings.TrimLeft(line, " ")
		at := len(line) - len(body)
		if body == "" {
			continue
		}
		if at == 0 {
			in, keyAt, cur = body == "jobs:", -1, -1
			continue
		}
		if !in {
			continue
		}
		if keyAt < 0 {
			keyAt = at
		}
		if at <= keyAt {
			// A key line; one in a form this reader does not take starts no job, and its lines are skipped.
			cur, bodyAt, listing = -1, -1, false
			if key, ok := strings.CutSuffix(body, ":"); ok && at == keyAt {
				jobs, cur = append(jobs, requeueJob{key: requeueUnquote(key)}), len(jobs)
			}
			continue
		}
		if cur < 0 {
			continue
		}
		j := &jobs[cur]
		if bodyAt < 0 {
			bodyAt = at
		}
		if listing && at > bodyAt {
			if item, ok := strings.CutPrefix(body, "- "); ok {
				j.needs = append(j.needs, requeueUnquote(item))
			}
			continue
		}
		listing = false
		if at != bodyAt {
			continue
		}
		if v, ok := strings.CutPrefix(body, "name:"); ok {
			j.name = requeueUnquote(v)
		} else if v, ok := strings.CutPrefix(body, "needs:"); ok {
			v = strings.TrimSpace(v)
			j.needs, listing = requeueNeeds(v), v == ""
		}
	}
	return jobs
}

// requeueNeeds is the keys of a needs: value on its own line: one key, or a [a, b] list.
func requeueNeeds(v string) []string {
	if v == "" {
		return nil
	}
	inner, ok := strings.CutPrefix(v, "[")
	if !ok {
		return []string{requeueUnquote(v)}
	}
	inner, ok = strings.CutSuffix(inner, "]")
	if !ok {
		return nil
	}
	var keys []string
	for _, k := range strings.Split(inner, ",") {
		if k = requeueUnquote(k); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

// requeueUncomment is a workflow line with a trailing comment and spaces off: a # at the line's start
// or after a space starts one, as YAML has it, unless it is inside quotes.
func requeueUncomment(line string) string {
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return strings.TrimRight(line[:i], " \t")
		}
	}
	return strings.TrimRight(line, " \t\r")
}

// requeueUnquote is a YAML scalar with its spaces and one pair of quotes around it off.
func requeueUnquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
