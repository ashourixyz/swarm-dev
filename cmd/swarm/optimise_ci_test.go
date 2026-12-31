package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The gh calls optimise makes on the fixture, each its arguments joined with spaces. A graphql call goes by
// the field its query reads.
const (
	optimiseCIRules      = "api repos/o/r/rules/branches/main"
	optimiseCIProtection = "api repos/o/r/branches/main/protection"
	optimiseCIQueue      = "mergeQueue"
	optimiseCIReviews    = "pullRequests"
	optimiseCIJobs       = "api repos/o/r/actions/runs/101/jobs?per_page=100&page="
	optimiseCILog        = "api repos/o/r/actions/jobs/11/logs"
	optimiseCILogFlag    = optimiseCILog + " --allow-escape-sequences"
	optimiseCIOldRepo    = "api repos/old/r"
)

// The lines a run on the fixture prints, less their numbers.
const (
	optimiseCINeverRuns = `ci: required check "test" comes from .github/workflows/ci.yml, which does not run on merge_group`
	optimiseCINeverFail = `ci: required check "shellcheck" (.github/workflows/lint.yml): its workflow passed 20 of the last runs and failed none`
	optimiseCINothing   = "no finding: the records read show nothing that slows the swarm\n"
)

// optimiseCIHost is gh: each answer by its key, and a failure that says so for any other call.
type optimiseCIHost map[string]iface.GhResult

func (h optimiseCIHost) Run(_ context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	for _, field := range []string{optimiseCIQueue, optimiseCIReviews} {
		if strings.HasPrefix(key, "api graphql ") && strings.Contains(key, field) {
			key = field
		}
	}
	if strings.HasPrefix(key, "run list -R o/r ") {
		key = "run list"
	}
	if r, ok := h[key]; ok {
		return r
	}
	return optimiseCIFail("no answer for: " + key)
}

func optimiseCISays(body string) iface.GhResult { return iface.GhResult{Stdout: []byte(body)} }

func optimiseCIFail(line string) iface.GhResult {
	return iface.GhResult{Exit: 1, Stderr: []byte(line + "\n")}
}

// optimiseCIJob is one job as the jobs API gives it, seconds long.
func optimiseCIJob(id int, name, conclusion string, seconds int) string {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	return fmt.Sprintf(`{"id":%d,"name":%q,"conclusion":%q,"started_at":%q,"completed_at":%q}`, id, name, conclusion,
		at.Format(time.RFC3339), at.Add(time.Duration(seconds)*time.Second).Format(time.RFC3339))
}

func optimiseCIJobList(jobs ...string) iface.GhResult {
	return optimiseCISays(`{"jobs":[` + strings.Join(jobs, ",") + `]}`)
}

// optimiseCIFx is a project on o/r, and what gh says of it.
type optimiseCIFx struct {
	t             *testing.T
	home, project string
	host          optimiseCIHost
}

// optimiseCINew is a project with no records and no workflow, whose gh knows of no run and no rule.
func optimiseCINew(t *testing.T) *optimiseCIFx {
	t.Helper()
	fx := &optimiseCIFx{t: t, home: t.TempDir(), project: t.TempDir()}
	t.Setenv(envUserHome, fx.home) // no test cap of the machine's
	t.Setenv(envClaudeConfig, "")
	t.Setenv(envProjectsDir, fx.home+"/projects")
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	nextArmsWrite(t, fx.home+"/.claude-plugin/plugin.json", `{"version":"1.2.3"}`)
	fx.host = optimiseCIHost{
		"repo view o/r --json defaultBranchRef": optimiseCISays(`{"defaultBranchRef":{"name":"main"}}`),
		"run list":                              optimiseCISays(`[]`),
		optimiseCIRules:                         optimiseCISays(`[]`),
		optimiseCIProtection:                    optimiseCIFail("gh: Branch not protected (HTTP 404)"),
		optimiseCIQueue:                         optimiseCISays(`{"data":{"repository":{"mergeQueue":null}}}`),
		optimiseCIReviews:                       optimiseCISays(`{"data":{"repository":{"pullRequests":{"nodes":[]}}}}`),
	}
	return fx
}

// optimiseCIRuns is optimiseCINew with CI to read. CI's workflow never runs in the merge queue, and lint's
// does, 20 times green. test is required by classic protection and shellcheck by a ruleset, which has the
// queue. Run 101 is CI's newest green run, after one still going and one of another workflow named CI: its
// jobs fill two pages, the first all skipped, the second with two jobs named shard 1. Run 102 is green on its
// second attempt, where shard 2 was red on the first and shard 3 was red, then skipped.
func optimiseCIRuns(t *testing.T) *optimiseCIFx {
	t.Helper()
	fx := optimiseCINew(t)
	nextArmsWrite(t, fx.project+"/.github/workflows/ci.yml", "name: CI\non:\n  pull_request:\njobs:\n  test:\n    runs-on: x\n")
	nextArmsWrite(t, fx.project+"/.github/workflows/lint.yml", "name: lint\non: [pull_request, merge_group]\njobs:\n  sc:\n    name: shellcheck\n")
	run := func(id int, workflow string, workflowID int, event string, attempt int) string {
		return fmt.Sprintf(`{"databaseId":%d,"headSha":"h%d","workflowName":%q,"workflowDatabaseId":%d,"event":%q,"status":"completed",`+
			`"conclusion":"success","attempt":%d,"startedAt":"2026-12-01T10:00:00Z","updatedAt":"2026-12-01T10:10:00Z"}`, id, id, workflow, workflowID, event, attempt)
	}
	short := func(run string) string { return strings.ReplaceAll(run, "10:10:00", "10:01:00") }
	runs := []string{strings.ReplaceAll(run(100, "CI", 1, "pull_request", 1), `"completed"`, `"in_progress"`),
		short(run(99, "CI", 3, "merge_group", 1)), run(101, "CI", 1, "pull_request", 1), run(102, "CI", 1, "pull_request", 2)}
	for i := range 20 {
		runs = append(runs, short(run(201+i, "lint", 2, "merge_group", 1)))
	}
	var skipped []string
	for i := range 100 {
		skipped = append(skipped, optimiseCIJob(1000+i, fmt.Sprintf("quick %d", i), "skipped", 0))
	}
	attempt := func(n string) string {
		return "api repos/o/r/actions/runs/102/attempts/" + n + "/jobs?per_page=100&page=1"
	}
	maps.Copy(fx.host, optimiseCIHost{
		"run list": optimiseCISays("[" + strings.Join(runs, ",") + "]"),
		optimiseCIRules: optimiseCISays(`[{"type":"merge_queue"},{"type":"required_status_checks",` +
			`"parameters":{"required_status_checks":[{"context":"shellcheck"}]}}]`),
		optimiseCIProtection: optimiseCISays(`{"required_status_checks":{"contexts":["test"],"checks":[]}}`),
		optimiseCIJobs + "1": optimiseCIJobList(skipped...),
		optimiseCIJobs + "2": optimiseCIJobList(optimiseCIJob(11, "shard 1", "success", 300), optimiseCIJob(12, "lint", "success", 30),
			optimiseCIJob(13, "shard 1", "success", 20)),
		attempt("1"):      optimiseCIJobList(optimiseCIJob(22, "shard 2", "failure", 200), optimiseCIJob(23, "shard 3", "failure", 10)),
		attempt("2"):      optimiseCIJobList(optimiseCIJob(32, "shard 2", "success", 200), optimiseCIJob(33, "shard 3", "skipped", 0)),
		optimiseCILogFlag: optimiseCISays("2026-12-01T10:01:00.1Z ok  \texample.com/m/cmd/swarm\t280.4s\n"),
		optimiseCILog:     optimiseCIFail("the response contains terminal escape sequences"),
	})
	for _, id := range []string{"12", "13"} { // a log that times no package
		fx.host[strings.ReplaceAll(optimiseCILog, "11", id)] = optimiseCISays("")
		fx.host[strings.ReplaceAll(optimiseCILogFlag, "11", id)] = optimiseCISays("")
	}
	return fx
}

// run runs optimise with args on fx, and gives its exit code, stdout and stderr.
func (fx *optimiseCIFx) run(args ...string) (int, string, string) {
	fx.t.Helper()
	var stdout, stderr bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, store: store.Files{},
		frame: frame{home: fx.home, project: fx.project, board: fx.project + "/docs", settings: []setting{{key: "codex", value: "on"}}}}
	code := optimiseCmd(c, fx.host, grantsTestGit{origin: "https://github.com/o/r.git", calls: &[]string{}})
	return code, stdout.String(), stderr.String()
}

// want fails the test when a run with no arguments does not print each line of has once, by its start past
// the number, or prints one of hasNot.
func (fx *optimiseCIFx) want(name string, has, hasNot []string) {
	fx.t.Helper()
	code, out, errs := fx.run()
	if code != 0 || errs != "" {
		fx.t.Errorf("%s: code %d, stderr %q; want 0 and nothing", name, code, errs)
	}
	for _, l := range has {
		if n := strings.Count("\n"+out, optimiseCIAt(l)); n != 1 {
			fx.t.Errorf("%s: printed %q %d times, want once, in:\n%s", name, l, n, out)
		}
	}
	for _, l := range hasNot {
		if strings.Contains("\n"+out, optimiseCIAt(l)) {
			fx.t.Errorf("%s: printed %q, want no such line, in:\n%s", name, l, out)
		}
	}
}

// optimiseCIAt is l as it starts in a run's output: a skipped: line at a line's start, a finding after its
// number.
func optimiseCIAt(l string) string {
	if strings.HasPrefix(l, "skipped:") {
		return "\n" + l
	}
	return ". " + l
}

// tree is each file under the project and its text.
func (fx *optimiseCIFx) tree() map[string]string {
	fx.t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(fx.project, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		got[path] = string(data)
		return err
	})
	if err != nil {
		fx.t.Fatal(err)
	}
	return got
}

// If optimise read the required checks of a ruleset or of classic protection alone, or let protection it
// cannot read take the ruleset's checks with it or go by unsaid, this goes red.
func TestOptimiseCIRequiredChecks(t *testing.T) {
	fx := optimiseCIRuns(t)
	fx.want("both", []string{optimiseCINeverRuns, optimiseCINeverFail}, []string{"skipped:"})
	fx.host[optimiseCIProtection] = optimiseCIFail("gh: Resource not accessible by integration (HTTP 403)")
	fx.want("protection answers 403", []string{optimiseCINeverFail,
		"skipped: ci required checks: gh " + optimiseCIProtection + ": gh: Resource not accessible by integration (HTTP 403)\n"},
		[]string{optimiseCINeverRuns})
}

// If optimise read the first page of a run's jobs alone, one attempt of a rerun alone, took a job the rerun
// skipped for a flaky one, or read no log through a gh that does not know --allow-escape-sequences, this
// goes red.
func TestOptimiseCIJobs(t *testing.T) {
	fx := optimiseCIRuns(t)
	has := []string{
		`ci: job "shard 1" took 300 s in run 101 (CI), one of its 2 jobs`,
		`ci: check "shard 2" was red, then green on a rerun of the same head, 1 time in the last 23 runs`,
		"ci: the tests of package example.com/m/cmd/swarm took 280 s in run 101 (CI)",
	}
	hasNot := []string{`ci: check "shard 3"`, `ci: job "quick`, "skipped:"}
	fx.want("a gh with the flag", has, hasNot)
	fx.host[optimiseCILog], fx.host[optimiseCILogFlag] = fx.host[optimiseCILogFlag], optimiseCIFail("unknown flag: --allow-escape-sequences")
	fx.want("an older gh", has, hasNot)
}

// If optimise knew a merge queue from a ruleset alone, or called a check blocked while a workflow file it
// could not read may give it in the queue, this goes red.
func TestOptimiseCIQueue(t *testing.T) {
	fx := optimiseCIRuns(t)
	fx.host[optimiseCIRules] = optimiseCISays(`[]`)
	fx.want("no queue", nil, []string{optimiseCINeverRuns, "skipped:"})
	fx.host[optimiseCIQueue] = optimiseCISays(`{"data":{"repository":{"mergeQueue":{"id":"q"}}}}`)
	fx.want("a queue GraphQL alone knows", []string{optimiseCINeverRuns}, []string{"skipped:"})
	lint := fx.project + "/.github/workflows/lint.yml"
	if err := os.Remove(lint); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lint, 0o755); err != nil { // no read of a folder works, for root too
		t.Fatal(err)
	}
	fx.want("an unreadable workflow file", []string{"skipped: ci workflow files: .github/workflows/lint.yml: "}, []string{optimiseCINeverRuns})
}

// If optimise took two real repos' PRs of one number for one, it would call a hold false on the commits of a
// PR that may not be the held one; if it took a moved repo's old and new name for two, it would miss a false
// hold. Either way this goes red.
func TestOptimiseCIMovedRepo(t *testing.T) {
	fx := optimiseCINew(t)
	ago := func(minutes int) string {
		return time.Now().Add(-time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339)
	}
	nextArmsWrite(t, fx.project+"/.swarm/events.tsv",
		ago(310)+"\treview\tc\tw:p\tok (https://github.com/o/r/pull/3 https://github.com/old/r/pull/3) ~~ round=1\n"+
			ago(300)+"\tmerge\tc\tw:p\theld: c (dropped base lines: 1, first f: x); the user reads the PR's answer and merges by hand ~~ hold=dropped-lines version=1\n"+
			ago(190)+"\treconcile\tc\tw:p\tok (finished by its PR) ~~ version=1\n")
	commit := func(minutes int) string { return `{"commit":{"committer":{"date":"` + ago(minutes) + `"}}}` }
	commits := "api repos/o/r/pulls/3/commits?per_page=100"
	fx.host[commits] = optimiseCISays("[" + commit(320) + "]")
	fx.host["api repos/o/r"] = optimiseCISays(`{"full_name":"o/r"}`)
	fx.host[optimiseCIOldRepo] = optimiseCISays(`{"full_name":"o/r"}`)
	hold := "holds: 1 of 1 dropped-lines hold"
	fx.want("old/r moved to o/r", []string{hold}, []string{"skipped:"})
	fx.host[optimiseCIOldRepo] = optimiseCISays(`{"full_name":"old/r"}`)
	fx.want("two repos", nil, []string{hold, "skipped:"})
	fx.host[optimiseCIOldRepo] = optimiseCISays(`{"full_name":"o/r"}`)
	fx.host[commits] = optimiseCISays("[" + commit(120) + "," + commit(320) + "]")
	fx.want("a commit after the hold, listed first, as a rebase leaves it", nil, []string{hold, "skipped:"})
}

// If optimise counted a person's review as a bot's, or missed a bot's after it, its codex line would go by
// the wrong count; if it lost the names of the root's files, a clash on Makefile would read as no file and
// count nothing: this goes red.
func TestOptimiseCIReviewsAndRootFiles(t *testing.T) {
	fx := optimiseCINew(t)
	const person, bot = `{"author":{"__typename":"User"}}`, `{"author":{"__typename":"Bot"}}`
	pr := func(reviews string) string { return `{"reviews":{"nodes":[` + reviews + `]}}` }
	both, alone := pr(person+","+bot), pr(person)
	fx.host[optimiseCIReviews] = optimiseCISays(`{"data":{"repository":{"pullRequests":{"nodes":[` +
		strings.Join([]string{both, both, both, both, alone, alone}, ",") + `]}}}}`)
	at := time.Now().Add(-time.Hour).UTC()
	nextArmsWrite(t, fx.project+"/.swarm/events.tsv",
		at.Format(time.RFC3339)+"\thold\tz\tw:p\tok (clashes with y (building) on Makefile; starts once that PR merges)\n"+
			at.Add(30*time.Minute).Format(time.RFC3339)+"\tstory\tz\tw:p\tok\n")
	clash := "clashes: Makefile held 1 story 30 min in 1 clash hold"
	fx.want("no Makefile", []string{"settings: codex is on, but a review bot reviewed 4 of 6 recent merged PRs"}, []string{clash, "skipped:"})
	nextArmsWrite(t, fx.project+"/Makefile", "")
	fx.want("a Makefile", []string{clash}, []string{"skipped:"})
}

// If optimise printed a finding, or a skipped: line, for a project with no records, or wrote a file with no
// --file given, this goes red.
func TestOptimiseCIWritesNothing(t *testing.T) {
	code, out, errs := optimiseCINew(t).run()
	if code != 0 || out != optimiseCINothing || errs != "" {
		t.Errorf("no records: code %d, stdout %q, stderr %q; want 0 and %q alone", code, out, errs, optimiseCINothing)
	}
	fx := optimiseCIRuns(t)
	before := fx.tree()
	if _, out, _ := fx.run(); !strings.Contains(out, optimiseCINeverRuns) {
		t.Errorf("the run printed no finding: %q", out)
	}
	if after := fx.tree(); !maps.Equal(after, before) {
		t.Errorf("a run without --file left %v, want the project as it was, %v", after, before)
	}
}

// optimiseCIStub is a bin/swarm.sh whose board-pr start makes the folder wt beside it and names it on its last
// line, and whose board-pr open prints the PR; each call's arguments go in the file calls, one a line.
const optimiseCIStub = `#!/usr/bin/env bash
d="$(cd "$(dirname "$0")" && pwd)"
printf '%s\n' "$*" >> "$d/calls"
case "$1 $2" in
  "board-pr start") mkdir -p "$d/wt"; echo "a line before it"; echo "$d/wt" ;;
  "board-pr open") cp "$5" "$d/body"; echo https://github.com/o/r/pull/9 ;;
  *) exit 9 ;;
esac
`

// If --file filed another finding than the numbers name, filed one as ready, so a build starts unasked,
// opened a PR for each, or took a number past the last finding, this goes red.
func TestOptimiseCIFile(t *testing.T) {
	fx := optimiseCIRuns(t)
	bin := fx.home + "/bin"
	closeTestWrite(t, bin+"/swarm.sh", optimiseCIStub)
	calls := func() []string {
		data, err := os.ReadFile(bin + "/calls")
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	code, out, errs := fx.run("--file", "99")
	n := strings.Count(out, "\n")
	if want := fmt.Sprintf("swarm: optimise: there is no finding 99: it printed %d\n", n); code != exitUsage || errs != want || len(calls()[0]) != 0 {
		t.Errorf("--file 99: code %d, stderr %q, swarm.sh ran %q; want %d, %q and no run", code, errs, calls(), exitUsage, want)
	}
	code, out, errs = fx.run("--file", "3,4")
	if code != 0 || errs != "" || !strings.HasSuffix(out, "\nhttps://github.com/o/r/pull/9\n") || strings.Count(out, "\nfiled: ") != 2 {
		t.Errorf("--file 3,4: code %d, stderr %q, stdout %q; want 0, nothing, and two filed: lines, then the PR", code, errs, out)
	}
	ran := calls()
	name, _ := strings.CutPrefix(ran[0], "board-pr start ")
	if len(ran) != 2 || !strings.HasPrefix(ran[1], "board-pr open "+name+" Add 2 later stories from swarm.sh optimise ") {
		t.Errorf("--file 3,4 ran swarm.sh with %q; want one board-pr start, then one open of its name", ran)
	}
	body, err := os.ReadFile(bin + "/body")
	if err != nil {
		t.Fatal(err)
	}
	stories, err := filepath.Glob(bin + "/wt/docs/stories/*")
	if err != nil || len(stories) != 2 {
		t.Fatalf("the board PR's worktree holds the stories %q, %v; want two", stories, err)
	}
	var texts string
	for _, s := range stories {
		data, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "\nstatus: later\n") {
			t.Errorf("%s is not later: %q", filepath.Base(s), data)
		}
		texts += string(data)
	}
	for _, l := range strings.Split(out, "\n") {
		num, finding, _ := strings.Cut(l, ". ")
		_, what, _ := strings.Cut(finding, ": ")
		what, _, _ = strings.Cut(what, ". Fix: ")
		if picked := num == "3" || num == "4"; picked && (!strings.Contains(texts, what) || !strings.Contains(string(body), l)) {
			t.Errorf("finding %q is in no story, or not in the PR's body %q", l, body)
		} else if !picked && what != "" && strings.Contains(finding, ". Fix: ") && strings.Contains(texts, what) {
			t.Errorf("finding %q was filed, and it was not picked", l)
		}
	}
}

// If optimise did not read the project's go.mod for the folder of a slow package, or gave a package a folder
// with no go.mod to say where its module is, the finding, or the story --file writes of it, changes and this
// goes red. A go.mod it cannot read is said.
func TestOptimiseCIPackage(t *testing.T) {
	fx := optimiseCIRuns(t)
	bin := fx.home + "/bin"
	closeTestWrite(t, bin+"/swarm.sh", optimiseCIStub)
	check := func(name, pkg, touches string) {
		t.Helper()
		_, out, _ := fx.run()
		before, _, found := strings.Cut(out, ". ci: the tests of package "+pkg+" took 280 s in run 101 (CI)")
		if !found {
			t.Fatalf("%s: no finding names the package %s, in:\n%s", name, pkg, out)
		}
		if err := os.RemoveAll(bin + "/wt"); err != nil {
			t.Fatal(err)
		}
		if code, _, errs := fx.run("--file", before[strings.LastIndex(before, "\n")+1:]); code != 0 {
			t.Fatalf("%s: --file exited %d: %s", name, code, errs)
		}
		stories, err := filepath.Glob(bin + "/wt/docs/stories/*")
		if err != nil || len(stories) != 1 {
			t.Fatalf("%s: the stories filed: %q, %v; want one", name, stories, err)
		}
		story, err := os.ReadFile(stories[0])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(story), "\ntouches: ["+touches+"]\n") {
			t.Errorf("%s: the story's touches are not [%s]:\n%s", name, touches, story)
		}
	}
	check("no go.mod", "example.com/m/cmd/swarm", "")
	mod := fx.project + "/go.mod"
	nextArmsWrite(t, mod, "module example.com/m\n\ngo 1.27\n")
	check("in the module", "cmd/swarm", "cmd/swarm")
	nextArmsWrite(t, mod, "module example.com/other\n")
	check("of another module", "example.com/m/cmd/swarm", "")
	if err := os.Remove(mod); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(mod, 0o755); err != nil { // no read of a folder works, for root too
		t.Fatal(err)
	}
	fx.want("a go.mod no read opens", []string{"skipped: the folders of the slowest packages: "}, nil)
}
