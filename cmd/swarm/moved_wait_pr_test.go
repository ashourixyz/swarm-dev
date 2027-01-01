package main

// The cases that only wait-pr's bash tests, and those of its GraphQL polls and gh budget, checked at the
// command: which head it waits on, what each poll asks gh, and what it keeps between polls and between
// waits. Each runs the real entry over movedWaitSetup's stubs. The rules themselves are internal/waitpr's
// and internal/ghrate's tests.

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// movedWaitPrGh is a gh whose nth read of each kind answers the file <kind>.<n>, else <kind>, and fails with
// <kind>.<n>.err or <kind>.err as its stderr. A read with no file is a 404, and one with <kind>.hang hangs.
// checks is the check runs of a head by its first digit, and a workflow file's kind is its name.
const movedWaitPrGh = `a="$*"
case "$a" in
  "api graphql"*) k=graphql ;;
  "api rate_limit"*) k=budget ;;
  "repo view"*) k=repo ;;
  "pr view"*) k=view ;;
  *check-runs*) k="${a#*commits/}"; k="checks${k%"${k#?}"}" ;;
  */status*) k=status ;;
  *actions/runs*) k=runs ;;
  *actions/workflows*) k=states ;;
  *refs/pull/*) k=merge ;;
  *"workflows?ref="*) k=listing ;;
  *contents/.github/workflows/*) k="${a##*workflows/}"; k="${k%%\?*}" ;;
  *compare*) k=files ;;
  *"pulls?state=open"*) k=prs ;;
  */pulls/3*) k=pull ;;
  *) k=other ;;
esac
echo x >> "$R/reads.$k"; n=$(($(wc -l < "$R/reads.$k")))
if [ -e "$R/$k.hang" ]; then exec sleep 60; fi
for f in "$R/$k.$n" "$R/$k"; do
  if [ -e "$f.err" ]; then cat "$f.err" >&2; exit 1; fi
  if [ -e "$f" ]; then cat "$f"; exit 0; fi
done
echo "gh: Not Found (HTTP 404)" >&2; exit 1
`

const (
	movedWaitPrURL = "https://github.com/o/svc/pull/3"
	// movedWaitPrOld is the head before the push; movedWaitHead is the one pushed.
	movedWaitPrOld     = "0000000000000000000000000000000000000000"
	movedWaitPrDown    = "gh: GraphQL: Something went wrong"
	movedWaitPrLimited = "GraphQL: API rate limit exceeded for user ID 1."
	movedWaitPrCI      = "name: ci\non: pull_request\njobs: {}\n"
	// movedWaitPrStop is a sleep that logs its pause and ends the loop that paused.
	movedWaitPrStop = `echo "$*" >> "$R/sleeps"; kill -TERM "$PPID"`
)

// movedWaitPrRun is one check or workflow run, "<name> <state>": in_progress, queued or a conclusion.
func movedWaitPrRun(run string) (name, status, conclusion string) {
	name, state, _ := strings.Cut(run, " ")
	if state == "in_progress" || state == "queued" {
		return name, state, "null"
	}
	return name, "completed", `"` + state + `"`
}

// movedWaitPrChecks is REST's page of check runs.
func movedWaitPrChecks(runs ...string) string {
	var list []string
	for _, r := range runs {
		name, status, conclusion := movedWaitPrRun(r)
		list = append(list, fmt.Sprintf(`{"name":%q,"status":%q,"conclusion":%s}`, name, status, conclusion))
	}
	return fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`, len(list), strings.Join(list, ","))
}

// movedWaitPrRuns is REST's page of pull_request runs, each of the workflow file its name gives.
func movedWaitPrRuns(runs ...string) string {
	var list []string
	for i, r := range runs {
		name, status, conclusion := movedWaitPrRun(r)
		list = append(list, fmt.Sprintf(`{"id":%d,"path":".github/workflows/%s","event":"pull_request","head_sha":%q,"status":%q,"conclusion":%s}`,
			i+1, name, movedWaitHead, status, conclusion))
	}
	return fmt.Sprintf(`{"total_count":%d,"workflow_runs":[%s]}`, len(list), strings.Join(list, ","))
}

// movedWaitPrReply is GraphQL's answer for a poll: the PR at head, with left of 5000 points, count check
// runs of which it lists the one check, and ci.yml's run, none for "".
func movedWaitPrReply(head string, left, count int, check, ci string) string {
	name, status, conclusion := movedWaitPrRun(check)
	node := fmt.Sprintf(`{"__typename":"CheckRun","databaseId":1,"name":%q,"status":%q,"conclusion":%s,"permalink":"https://x/1"}`,
		name, strings.ToUpper(status), strings.ToUpper(strings.ReplaceAll(conclusion, "null", "NULL")))
	suites := `{"totalCount":0,"nodes":[]}`
	if ci != "" {
		_, st, end := movedWaitPrRun("ci " + ci)
		suites = fmt.Sprintf(`{"totalCount":1,"nodes":[{"status":%q,"conclusion":%s,"workflowRun":{"databaseId":5,"event":"pull_request","url":"https://x/5","file":{"path":".github/workflows/ci.yml"}}}]}`,
			strings.ToUpper(st), strings.ToUpper(end))
	}
	commit := strings.ReplaceAll(fmt.Sprintf(`{"oid":%q,"statusCheckRollup":{"contexts":{"totalCount":%d,"nodes":[%s]}},"checkSuites":%s}`, head, count, node, suites), "NULL", "null")
	return fmt.Sprintf(`{"data":{"rateLimit":{"remaining":%d,"limit":5000,"resetAt":"2100-01-01T00:00:00Z"},"repository":{"pullRequest":{"headRefOid":%q,"mergeable":"MERGEABLE",`+
		`"baseRefName":"main","state":"OPEN","changedFiles":1,"headRefName":"story/s1","commits":{"nodes":[{"commit":%s}]}},"object":%s}}}`, left, head, commit, commit)
}

// movedWaitPrBase is the PR at movedWaitHead, green on test, its one file changed, in a repo with no workflow and
// a gh that answers no GraphQL.
func movedWaitPrBase() map[string]string {
	return map[string]string{
		"on/gh": movedWaitPrGh, "on/sleep": `echo "$*" >> "$R/sleeps"`, "repo": "o/svc\n", "prs": "",
		"graphql.err": movedWaitPrDown + "\n", "view": movedWaitHead + " MERGEABLE main OPEN 1 story/s1\n",
		"pull": movedWaitHead + " MERGEABLE main OPEN 1 story/s1\n", "checks1": movedWaitPrChecks("test success"),
		"status": `{"total_count":0,"statuses":[]}`, "states": `{"total_count":0,"workflows":[]}`,
		"files": `{"files":[{"filename":"a.txt","status":"modified"}]}`, "runs": movedWaitPrRuns(),
	}
}

// movedWaitPrFx is a fixture over movedWaitPrBase and files, its sleep a stub.
func movedWaitPrFx(t *testing.T, stub string, files map[string]string) movedWaitFx {
	t.Helper()
	f := movedWaitSetup(t, stub, movedWaitPrBase(), files)
	tellMust(t, os.Symlink(stub, f.root+"/bin/sleep"))
	return f
}

// movedWaitPrReads fails t unless the stub gh made each count of its reads, by kind.
func (f movedWaitFx) movedWaitPrReads(t *testing.T, want map[string]int) {
	t.Helper()
	for _, k := range slices.Sorted(maps.Keys(want)) {
		if got := strings.Count(f.read("reads."+k), "x"); got != want[k] {
			t.Errorf("%d %s reads, want %d", got, k, want[k])
		}
	}
}

// movedWaitPrGraphQL is a config whose polls stay on GraphQL while it has room, whatever REST has: under auto,
// the default, they leave a budget 10 points behind REST's.
var movedWaitPrGraphQL = map[string]string{"proj/.claude/swarm/config": "gh_api = graphql\n"}

// movedWaitPrGit makes the project a clone of o/svc, which watch and wait --lead read their repo from.
func movedWaitPrGit(t *testing.T, f movedWaitFx) {
	t.Helper()
	movedWaitGit(t, f, f.proj, "init", "-q")
	movedWaitGit(t, f, f.proj, "remote", "add", "origin", "https://github.com/o/svc")
}

// Right after a push GitHub can still name the old head. With no --head the wait is on the first read's
// head, green already. With --head it reads the PR again each poll until it names the pushed head, and
// reads that head's checks alone, by REST and by GraphQL. If --head did not reach the judge of a head
// read, the REST case goes red; if it did not reach the GraphQL poll, that poll judges the old head and
// reads its workflows, and the last case goes red.
func TestMovedWaitPrHeads(t *testing.T) {
	t.Parallel()
	stub := movedWaitStubFile(t)
	old := map[string]string{"view.1": movedWaitPrOld + " MERGEABLE main OPEN 1 story/s1\n", "checks0": movedWaitPrChecks("test success"),
		"checks1.1": movedWaitPrChecks("test in_progress")}
	const waited = "pending: head 0000000, not " + movedWaitHead + "\nhead " + movedWaitHead + "\npending: test (in_progress)\ngreen:\n  test (success)\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		args  []string
		out   string
		reads map[string]int
	}{
		{"no --head", nil, nil, "head " + movedWaitPrOld + "\ngreen:\n  test (success)\n", map[string]int{"view": 1, "checks0": 1, "checks1": 0}},
		{"--head", nil, []string{"--head", movedWaitHead}, waited, map[string]int{"view": 2, "checks0": 0, "checks1": 2}},
		{"--head by GraphQL", map[string]string{"graphql.err": "-", "graphql.1": movedWaitPrReply(movedWaitPrOld, 4000, 1, "test success", ""),
			"graphql.2": movedWaitPrReply(movedWaitHead, 4000, 1, "test in_progress", ""), "graphql": movedWaitPrReply(movedWaitHead, 4000, 1, "test success", "")},
			[]string{"--head", movedWaitHead}, waited, map[string]int{"graphql": 3, "view": 0, "checks0": 0, "checks1": 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitPrFx(t, stub, old)
			f.write(t, movedWaitPrGraphQL)
			f.write(t, c.files)
			code, out, errs := f.run(t, []string{"SWARM_MERGE_POLL=0", "SWARM_WAIT_PR_RETRY=0"}, append(append([]string{"wait-pr"}, c.args...), movedWaitPrURL)...)
			if code != 0 || out != c.out {
				t.Errorf("exit %d and %q, want 0 and %q; stderr %q", code, out, c.out, errs)
			}
			f.movedWaitPrReads(t, c.reads)
			if len(c.args) > 0 && strings.Contains(f.read("calls"), movedWaitPrOld) {
				t.Errorf("a call named the old head:\n%s", f.read("calls"))
			}
		})
	}
}

// Each poll of a gh that answers GraphQL is one GraphQL call, and the PR's workflows are read once a wait.
// One that fails it is read by REST, said once. A nearly spent GraphQL budget sends the polls, and the head
// read, to REST, said once. Each reply's budget is kept beside REST's line. If the poll lost its memo, its
// budget, what it has said or the queued back-off's cap on the way to the loop, a case goes red.
func TestMovedWaitPrGraphQL(t *testing.T) {
	t.Parallel()
	stub := movedWaitStubFile(t)
	const failed = "swarm: wait-pr: the GraphQL read of o/svc failed (%s), so polls read it by REST until one succeeds\n"
	const head, green, rest = "head " + movedWaitHead + "\n", "green:\n  test (success)\n", "4500 5000 4102444800\n"
	reply := func(left, count int, check, ci string) string {
		return movedWaitPrReply(movedWaitHead, left, count, check, ci)
	}
	workflow := map[string]string{"graphql.err": "-", "listing": `[{"type":"file","name":"ci.yml","path":".github/workflows/ci.yml"}]`, "ci.yml": movedWaitPrCI,
		"proj/.swarm/gh-rate": rest}
	for _, c := range []struct {
		name   string
		files  []map[string]string
		env    []string
		code   int
		out    string
		err    string // all of stderr
		reads  map[string]int
		sleeps string
		rate   string // .swarm/gh-rate after, "" for any
	}{
		{name: "one GraphQL call a poll", files: []map[string]string{workflow, {"graphql.1": reply(4000, 1, "test in_progress", ""), "graphql.2": reply(3999, 1, "test success", "in_progress"),
			"graphql": reply(3998, 1, "test success", "success")}},
			out:   head + "pending: test (in_progress); .github/workflows/ci.yml (no run on 1111111)\npending: .github/workflows/ci.yml (in_progress)\n" + green,
			reads: map[string]int{"graphql": 3, "merge": 1, "listing": 1, "ci.yml": 1, "states": 1, "files": 1, "view": 0, "checks1": 0, "status": 0, "runs": 0, "other": 0},
			rate:  rest + "graphql 3998 5000 4102444800\n", sleeps: "7\n7\n"},
		{name: "a red workflow run", files: []map[string]string{workflow, {"graphql": reply(4000, 1, "test success", "failure")}}, code: 1,
			out: head + "red: .github/workflows/ci.yml (failure) https://x/5\n", reads: map[string]int{"graphql": 1, "checks1": 0, "runs": 0}},
		{name: "a conflict", files: []map[string]string{workflow, {"graphql": strings.Replace(reply(4000, 1, "test success", ""), "MERGEABLE", "CONFLICTING", 1)}}, code: 2,
			err: "swarm: wait-pr: conflicts with main: merge origin/main in, then push\n", reads: map[string]int{"graphql": 1, "view": 0, "merge": 0, "checks1": 0}},
		{name: "GraphQL fails", files: []map[string]string{{"checks1.1": movedWaitPrChecks("test queued"), "checks1.2": movedWaitPrChecks("test queued"), "checks1.3": movedWaitPrChecks("test queued")}},
			env: []string{"SWARM_MERGE_POLL=2", "SWARM_WAIT_PR_POLL_MAX=4"}, out: head + "pending: test (queued)\n" + green, err: fmt.Sprintf(failed, movedWaitPrDown),
			reads: map[string]int{"graphql": 5, "view": 1, "checks1": 4}, sleeps: "2\n4\n4\n"},
		{name: "GraphQL hits a rate limit", files: []map[string]string{{"graphql.err": movedWaitPrLimited + "\n"}},
			out: head + green, err: fmt.Sprintf(failed, movedWaitPrLimited), reads: map[string]int{"view": 0, "pull": 1, "checks1": 1}},
		{name: "GraphQL's budget at 1%", files: []map[string]string{{"proj/.swarm/gh-rate": "graphql 50 5000 4102444800\n", "checks1.1": movedWaitPrChecks("test in_progress")}},
			out: head + "pending: test (in_progress)\n" + green, reads: map[string]int{"graphql": 0, "view": 0, "pull": 1, "checks1": 2}, sleeps: "7\n",
			err: "swarm: wait-pr: GitHub's GraphQL budget is nearly spent (50 of 5000 points left), so polls read by REST until it resets at 2100-01-01T00:00:00Z\n" +
				"GitHub's GraphQL budget is spent until 2100-01-01T00:00:00Z, so reads go by REST until then\n"}, // mainNotice, as it ends
		{name: "a reply past one page", files: []map[string]string{{"graphql.err": "-", "graphql": reply(250, 101, "test success", ""), "checks1.1": movedWaitPrChecks("test in_progress")}},
			out: head + "pending: test (in_progress)\n" + green, err: fmt.Sprintf(failed, "101 checks or check suites on 1111111, past one page"),
			reads: map[string]int{"view": 1, "checks1": 2}, sleeps: "28\n", rate: "graphql 250 5000 4102444800\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitPrFx(t, stub, movedWaitPrGraphQL)
			for _, m := range c.files {
				f.write(t, m)
			}
			code, out, errs := f.run(t, append([]string{"SWARM_MERGE_POLL=7", "SWARM_WAIT_PR_RETRY=1"}, c.env...), "wait-pr", movedWaitPrURL)
			if code != c.code || out != c.out || errs != c.err {
				t.Errorf("exit %d, stdout %q, stderr %q;\nwant %d, %q, %q", code, out, errs, c.code, c.out, c.err)
			}
			f.movedWaitPrReads(t, c.reads)
			if got := f.read("sleeps"); got != c.sleeps {
				t.Errorf("it paused %q, want %q", got, c.sleeps)
			}
			if got := f.read("proj/.swarm/gh-rate"); c.rate != "" && got != c.rate {
				t.Errorf("gh-rate holds %q, want %q", got, c.rate)
			}
		})
	}
}

// movedWaitPrUncached runs wait-pr with the workflow cache's variable unset, as a user's shell has it, and
// gives its exit and output. f.run sets it empty, which is the cache off.
func movedWaitPrUncached(t *testing.T, f movedWaitFx) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), movedWaitAtOnce)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "wait-pr", movedWaitPrURL)
	env := append(watchTestEnv(watchTestFx{root: f.root}), envHome+"="+tellRepo(t), envDispatched+"=1", "HOME="+f.root+"/home", "TMPDIR="+f.root+"/tmp",
		"SWARM_MERGE_POLL=0", "SWARM_WAIT_PR_RETRY=0")
	cmd.Env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, mainWorkflowCacheVar+"=") })
	var out bytes.Buffer
	cmd.Dir, cmd.Stdout, cmd.Stderr = f.proj, &out, &out
	_ = cmd.Run()
	return cmd.ProcessState.ExitCode(), out.String()
}

// One wait reads the PR's merge commit, its workflows' listing and each file once over its polls, and a
// second wait in the project reads the listing and the files not at all: .swarm/workflow-cache keeps them,
// with no setting. If the check read lost its memo, the first wait reads the merge commit again; with no
// default folder, the second reads the workflows again.
func TestMovedWaitPrWorkflowsOnce(t *testing.T) {
	t.Parallel()
	gitleaks := "gitleaks.yml success"
	f := movedWaitPrFx(t, movedWaitStubFile(t), map[string]string{
		"merge":   `{"sha":"2222222222222222222222222222222222222222","parents":[{"sha":"b"},{"sha":"` + movedWaitHead + `"}]}`,
		"listing": `[{"type":"file","name":"ci.yml","path":".github/workflows/ci.yml"},{"type":"file","name":"gitleaks.yml","path":".github/workflows/gitleaks.yml"}]`,
		"ci.yml":  movedWaitPrCI, "gitleaks.yml": "name: gitleaks\non: [push, pull_request]\njobs: {}\n",
		"runs.1": movedWaitPrRuns(gitleaks), "runs": movedWaitPrRuns(gitleaks, "ci.yml success"),
	})
	code, out := movedWaitPrUncached(t, f)
	if code != 0 || !strings.Contains(out, "pending: .github/workflows/ci.yml (no run on 1111111)\ngreen:\n") {
		t.Errorf("the first wait: exit %d, output %q; want green after ci.yml's run came", code, out)
	}
	f.movedWaitPrReads(t, map[string]int{"checks1": 2, "merge": 1, "listing": 1, "ci.yml": 1, "gitleaks.yml": 1})
	if code, out := movedWaitPrUncached(t, f); code != 0 {
		t.Errorf("the second wait: exit %d, output %q; want green", code, out)
	}
	f.movedWaitPrReads(t, map[string]int{"checks1": 3, "merge": 2, "listing": 1, "ci.yml": 1, "gitleaks.yml": 1})
}

// wait-pr, watch and wait --lead each read the project's .swarm/gh-rate before a pause: at 15% of REST's
// budget it is twice their interval, but for merge's own wait (WAIT_PR_FRESH). A budget the poll's own
// reply names counts at once. If one of them read another file, its case goes red.
func TestMovedWaitPrBudgetFile(t *testing.T) {
	t.Parallel()
	stub := movedWaitStubFile(t)
	const low = "750 5000 4102444800\n"
	kept := map[string]string{"proj/.swarm/gh-rate": low, "checks1.1": movedWaitPrChecks("test in_progress")}
	stopped := map[string]string{"proj/.swarm/gh-rate": low, "on/sleep": movedWaitPrStop}
	for _, c := range []struct {
		name  string
		files map[string]string
		env   []string
		args  []string
		sleep string
	}{
		{"wait-pr", kept, nil, []string{"wait-pr", movedWaitPrURL}, "14\n"},
		{"merge's own wait", kept, []string{"WAIT_PR_FRESH=1"}, []string{"wait-pr", movedWaitPrURL}, "7\n"},
		{"wait-pr, by its reply's headers", map[string]string{"checks1.1": "HTTP/2.0 200 OK\r\nX-Ratelimit-Limit: 5000\r\nX-Ratelimit-Remaining: 750\r\nX-Ratelimit-Reset: 4102444800\r\nX-Ratelimit-Resource: core\r\n\r\n" +
			movedWaitPrChecks("test in_progress")}, nil, []string{"wait-pr", movedWaitPrURL}, "14\n"},
		{"watch", stopped, nil, []string{"watch"}, "1.200\n"},
		{"wait --lead", stopped, []string{"SWARM_LEAD_POLL=7", "SWARM_LEAD_DRIVE=off"}, []string{"wait", "--lead"}, "14\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitPrFx(t, stub, c.files)
			movedWaitPrGit(t, f)
			_, out, errs := f.run(t, append([]string{"SWARM_MERGE_POLL=7", "SWARM_WAIT_PR_RETRY=1"}, c.env...), c.args...)
			if got := f.read("sleeps"); got != c.sleep {
				t.Errorf("it paused %q, want %q; output %q", got, c.sleep, out+errs)
			}
			if got := f.read("proj/.swarm/gh-rate"); got != low {
				t.Errorf("gh-rate holds %q, want %q", got, low)
			}
		})
	}
}

// The read of when a spent budget resets is bounded by --timeout too: one that hangs ends the wait there. REST
// is refused as well, or the gh shim would read the PR by it and the wait go on. If
// the reset read got a longer bound than the time left, this goes red. The context it is given makes no
// difference: ghrate.Reset adds the bound to any, and the wait's host (watchHost) ends every gh with the wait.
func TestMovedWaitPrHungReset(t *testing.T) {
	t.Parallel()
	f := movedWaitPrFx(t, movedWaitStubFile(t), map[string]string{"view.err": movedWaitPrLimited + "\n", "pull.err": movedWaitPrLimited + "\n", "budget.hang": ""})
	began := time.Now()
	code, out, errs := f.run(t, []string{"SWARM_MERGE_POLL=7", "SWARM_WAIT_PR_RETRY=1"}, "wait-pr", "--timeout", "3", movedWaitPrURL)
	if took := time.Since(began); code != waitPrEnd || took < 2*time.Second || took > 3*time.Second+movedWaitLate {
		t.Errorf("exit %d after %s, want %d at its 3 s deadline; output %q", code, took, waitPrEnd, out+errs)
	}
	f.movedWaitPrReads(t, map[string]int{"budget": 1})
}
