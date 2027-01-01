package main

// These tests run the four reads of a repo's open PRs (next's queued: and unlisted: lines, stalls --ready and
// wait --lead's heads pass), each through its own entry, over one gh stub that answers both forms from the
// same PRs: gh pr list, and REST's list, pulls/<n>, check-runs and status.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// openPRsRestSpent is .swarm/gh-rate with GraphQL spent and REST full until 2100; ghAPITestFull has both full.
const openPRsRestSpent = "5000 5000 4102444800\ngraphql 0 5000 4102444800\n"

// openPRsRestGh answers a gh pr list of open PRs, and each api path that has a file, with the caller's own jq
// filter over the file. Every other call goes to the fixture's own gh, $OPEN_PRS_NEXT. Each call is logged to
// gh.log, after the word etag when its reads are conditional.
const openPRsRestGh = `#!/bin/sh
R="$OPEN_PRS_ROOT"
echo "${SWARM_GH_ETAG:+etag }$*" >> "$R/gh.log"
prev= path= filter=.
for a; do
  case "$prev" in --jq|-q) filter="$a" ;; esac
  case "$a" in repos/*|user) path="$a" ;; esac
  prev="$a"
done
case "$*" in
  "pr list"*"--author @me"*"--state open"*) doc=mine ;;
  "pr list"*"--state open"*) doc=list ;;
  api*) doc="$(printf %s "${path%%\?*}" | tr / _)" ;;
  *) doc=none ;;
esac
[ -e "$R/$doc.json" ] || exec "$OPEN_PRS_NEXT" "$@"
exec jq -rc "$filter" "$R/$doc.json"
`

// openPRsRestPR is one open PR: its branch, its check run's conclusion ("" while it runs), its status's state,
// REST's mergeable and who opened it. opened is when it was opened and its checks ended, a default when empty.
type openPRsRestPR struct {
	n             int
	branch        string
	run, status   string
	mergeable     any
	fork          bool
	login, opened string
}

func (p openPRsRestPR) head() string { return fmt.Sprintf("%040d", p.n) }

// openPRsRestPRs are a PR for each way a list can go wrong: a green one, one whose status alone is red, one
// still running, one that conflicts, one GitHub has not worked out, a fork's, and two on no story's branch.
func openPRsRestPRs() []openPRsRestPR {
	return []openPRsRestPR{
		{n: 1, branch: "story/green", run: "success", status: "success", mergeable: true, login: "me"},
		{n: 2, branch: "story/status", run: "success", status: "failure", mergeable: true, login: "me"},
		{n: 3, branch: "story/running", status: "success", mergeable: true, login: "me"},
		{n: 4, branch: "story/conflict", run: "success", status: "success", mergeable: false, login: "me"},
		{n: 5, branch: "story/unknown", run: "success", status: "success", login: "me"},
		{n: 6, branch: "story/fork", run: "success", status: "success", mergeable: true, fork: true, login: "other"},
		{n: 7, branch: "docs/mine", run: "success", status: "success", mergeable: true, login: "me"},
		{n: 8, branch: "docs/other", run: "success", status: "success", mergeable: true, login: "other"},
	}
}

// openPRsRestFx is the stub's folder, which holds its answers and its log, and the stub's own bin.
type openPRsRestFx struct {
	t    *testing.T
	root string
}

// openPRsRestNew writes both forms' answers for repo's prs. jq on PATH reads them, as gh's own jq would.
func openPRsRestNew(t *testing.T, repo string, prs []openPRsRestPR) openPRsRestFx {
	t.Helper()
	f := openPRsRestFx{t: t, root: t.TempDir()}
	tellMust(t, os.Mkdir(filepath.Join(f.root, "bin"), 0o755))
	writeExecutable(t, filepath.Join(f.root, "bin/gh"), openPRsRestGh)
	type obj = map[string]any
	mergeable := map[any]string{true: "MERGEABLE", false: "CONFLICTING", nil: "UNKNOWN"}
	var list, mine, rest []obj
	for _, p := range prs {
		url, from, status := fmt.Sprintf("https://github.com/%s/pull/%d", repo, p.n), repo, "completed"
		if p.fork {
			from = "fork/r"
		}
		opened := p.opened
		if opened == "" {
			opened = "2026-01-01T00:00:00Z"
		}
		run := obj{"name": "test", "conclusion": p.run, "html_url": "u", "completed_at": opened}
		if p.run == "" {
			status, run["conclusion"], run["completed_at"] = "in_progress", nil, nil
		}
		run["status"] = status
		graphQL := obj{"number": p.n, "url": url, "headRefName": p.branch, "headRefOid": p.head(), "isCrossRepository": p.fork, "isDraft": false,
			"mergeable": mergeable[p.mergeable], "createdAt": opened, "baseRefName": "main", "statusCheckRollup": []obj{
				{"__typename": "CheckRun", "name": "test", "status": strings.ToUpper(status), "conclusion": strings.ToUpper(p.run)},
				{"__typename": "StatusContext", "context": "ci", "state": strings.ToUpper(p.status)}}}
		list = append(list, graphQL)
		if p.login == "me" {
			mine = append(mine, graphQL)
		}
		row := obj{"number": p.n, "html_url": url, "state": "open", "draft": false, "created_at": opened, "user": obj{"login": p.login},
			"base": obj{"ref": "main", "repo": obj{"full_name": repo}}, "head": obj{"ref": p.branch, "sha": p.head(), "repo": obj{"full_name": from}}}
		rest = append(rest, row)
		one := obj{"mergeable": p.mergeable}
		for k, v := range row {
			one[k] = v
		}
		f.json("repos/"+repo+"/pulls/"+fmt.Sprint(p.n), one)
		f.json("repos/"+repo+"/commits/"+p.head()+"/check-runs", obj{"total_count": 1, "check_runs": []obj{run}})
		f.json("repos/"+repo+"/commits/"+p.head()+"/status", obj{"total_count": 1, "statuses": []obj{
			{"context": "ci", "state": p.status, "updated_at": opened, "created_at": opened, "target_url": "u"}}})
	}
	f.json("list", list)
	f.json("mine", mine)
	f.json("repos/"+repo+"/pulls", rest)
	f.json("user", obj{"login": "me"})
	return f
}

func (f openPRsRestFx) put(name, text string) string {
	f.t.Helper()
	path := filepath.Join(f.root, name)
	nextTestWrite(f.t, path, text)
	return path
}

// json is the stub's answer to an api path, or to a list by its name.
func (f openPRsRestFx) json(name string, doc any) {
	f.t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		f.t.Fatal(err)
	}
	f.put(strings.ReplaceAll(name, "/", "_")+".json", string(b))
}

// env is what puts the stub before next, the fixture's own gh, on a PATH that ends in rest.
func (f openPRsRestFx) env(next, rest string) []string {
	return []string{"PATH=" + filepath.Join(f.root, "bin") + ":" + rest, "OPEN_PRS_ROOT=" + f.root, "OPEN_PRS_NEXT=" + next}
}

// before sets env in this process.
func (f openPRsRestFx) before(next string) {
	for _, kv := range f.env(next, os.Getenv("PATH")) {
		k, v, _ := strings.Cut(kv, "=")
		f.t.Setenv(k, v)
	}
}

// calls is the logged calls that start with one of starts, the word etag cut off.
func (f openPRsRestFx) calls(starts ...string) []string {
	b, _ := os.ReadFile(filepath.Join(f.root, "gh.log")) // none when no call was made
	return slices.DeleteFunc(strings.Split(string(b), "\n"), func(l string) bool {
		return !slices.ContainsFunc(starts, func(s string) bool { return strings.HasPrefix(strings.TrimPrefix(l, "etag "), s) })
	})
}

// openPRsRestStories are the stories of openPRsRestPRs' story branches.
var openPRsRestStories = []string{"green", "status", "running", "conflict", "unknown", "fork"}

// openPRsRestSites are the four reads. Each runs once over a project whose .swarm/gh-rate is rate and gives
// what it printed.
var openPRsRestSites = map[string]struct {
	repo string
	run  func(t *testing.T, f openPRsRestFx, rate string) string
	want []string // the parts the output must have
	not  []string // and must not
}{
	"queued": {"o/svc", openPRsRestQueued, []string{"o/svc #1 story/green green ", "o/svc #6 story/fork green "},
		[]string{"story/status", "story/running", "story/conflict", "story/unknown"}},
	"unlisted":     {"o/r", openPRsRestUnlisted, []string{"pull/7 (docs/mine)"}, []string{"docs/other", "story/"}},
	"stalls ready": {"o/r", openPRsRestReady, []string{"ready: green ", "ready: unknown "}, []string{"status", "running", "conflict", "fork"}},
	"heads": {"o/r", openPRsRestHeads, []string{"unmerged: green ", "conflict: conflict "},
		[]string{"unmerged: status", "unmerged: running", "unmerged: unknown", "unmerged: fork"}},
}

func openPRsRestQueued(t *testing.T, f openPRsRestFx, rate string) string {
	fx, _, w, errs := nextQueuedWire(t, "120")
	f.before(fx.root + "/bin/gh")
	nextArmsWrite(t, fx.proj+"/.swarm/gh-rate", rate)
	for _, s := range openPRsRestStories {
		nextArmsWrite(t, fx.proj+"/docs/stories/"+s+".md", "---\nstatus: review\nkind: code\nepic: e1\n---\n")
	}
	return strings.Join(nextQueuedLines(w, w.c, []string{"conduct-e1"})[0], "\n") + "\n" + errs.String()
}

func openPRsRestUnlisted(t *testing.T, f openPRsRestFx, rate string) string {
	fx := nextLinesTestSetup(t, false)
	f.before(fx.root + "/bin/gh")
	readerReleaseGit(t, fx.proj, "remote", "set-url", "origin", "git@github.com:o/r.git")
	nextArmsWrite(t, fx.proj+"/.swarm/gh-rate", rate)
	lines, errs, _ := nextLinesTestRun(t, fx, "next")
	return strings.Join(nextLinesTestWith(lines, "unlisted:"), "\n") + "\n" + errs
}

func openPRsRestReady(t *testing.T, f openPRsRestFx, rate string) string {
	f.before("/usr/bin/false")
	fr := stallsProject(t, rate)
	fr.settings = append(fr.settings, setting{key: mergeKey, value: "agent"})
	for i, s := range openPRsRestStories {
		stallsPast(t, fr, "docs/stories/"+s+".md", "---\nstatus: ready\nkind: code\n---\n")
		stallsPast(t, fr, ".swarm/reviews/"+s+".md", "head: "+openPRsRestPR{n: i + 1}.head()+"\n\n## Findings\n\nnone\n")
	}
	var out, errs bytes.Buffer
	c := &call{args: []string{readyFlag}, stdout: &out, stderr: &errs, frame: fr, store: store.Files{}}
	if code := stallsCmd(c, gh.Host{}, stallsRepo{}, stallsRunner{t: t}); code != 0 {
		t.Errorf("stalls --ready: exit %d", code)
	}
	return out.String() + errs.String()
}

func openPRsRestHeads(t *testing.T, f openPRsRestFx, rate string) string {
	m := movedLeadQueueNew(t, mergeKey+"=agent", movedLeadQueueMins)
	bin, err := movedLeadQueueBin()
	if err != nil {
		t.Fatal(err)
	}
	m.put(".swarm/gh-rate", rate)
	var seen strings.Builder
	old := strconv.FormatInt(time.Now().Add(-movedLeadQueueOld).Unix(), 10)
	for i, s := range openPRsRestStories {
		head := openPRsRestPR{n: i + 1}.head()
		m.item(s, "kind: code", "status: ready")
		m.reviewed(s, head, movedLeadQueueOld, "none")
		seen.WriteString(s + " " + head + " " + old + " " + old + "\n")
	}
	m.put(".swarm/lead/pr-heads", seen.String())
	m.poll(f.env(bin+"/gh", bin+":"+os.Getenv("PATH"))...)
	return m.out
}

// openPRsRestAge is the age a queued: line holds, in minutes. The two runs of a case can fall either side of a
// minute turn, so the lines are compared with it taken out.
var openPRsRestAge = regexp.MustCompile(`\d+m with no review`)

// openPRsRestSameLines says whether two runs' lines are the same but for the age in a queued: line.
func openPRsRestSameLines(got, want string) bool {
	const noAge = "Nm with no review"
	return openPRsRestAge.ReplaceAllLiteralString(got, noAge) == openPRsRestAge.ReplaceAllLiteralString(want, noAge)
}

// A minute turning between a case's two runs leaves its lines the same, and a line that lost its state or its
// head, or whose age has lost its unit, is not.
func TestOpenPRsRestSameLinesIgnoresOnlyTheAge(t *testing.T) {
	const line = "queued: o/svc #1 story/green green 525852m with no review on 0000001\n"
	for name, c := range map[string]struct {
		got  string
		same bool
	}{
		"the same":     {line, true},
		"a minute on":  {strings.Replace(line, "525852m", "525853m", 1), true},
		"no state":     {strings.Replace(line, " green ", " ", 1), false},
		"another head": {strings.Replace(line, "0000001", "0000002", 1), false},
		"another PR":   {strings.Replace(line, "#1", "#2", 1), false},
	} {
		if got := openPRsRestSameLines(c.got, line); got != c.same {
			t.Errorf("%s: %q against %q said %v, want %v", name, c.got, line, got, c.same)
		}
	}
}

// Each of the four reads gives the same lines from GraphQL with room and, once .swarm/gh-rate says GraphQL is
// spent, from REST, with no gh pr list and each REST read conditional. If one went back to gh pr list, or
// REST's rows lost a status, a run in progress, a conflict or a fork, its case goes red.
func TestOpenPRsRestGivesTheSameLines(t *testing.T) {
	for name, site := range openPRsRestSites {
		t.Run(name, func(t *testing.T) {
			graphQL := openPRsRestNew(t, site.repo, openPRsRestPRs())
			want := site.run(t, graphQL, ghAPITestFull)
			for _, part := range site.want {
				if !strings.Contains(want, part) {
					t.Errorf("by GraphQL it printed %q, want %q in it", want, part)
				}
			}
			for _, part := range append(site.not, "not checked", "gh cannot") {
				if strings.Contains(want, part) {
					t.Errorf("by GraphQL it printed %q, want no %q in it", want, part)
				}
			}
			if n := len(graphQL.calls("pr list -R")); n != 1 {
				t.Errorf("with both budgets full it made %d gh pr list calls, want 1", n)
			}
			// The REST run's PRs have their checks end a minute later, so a queued: line's age is a minute less than
			// the GraphQL run's, as when the minute turns between the two runs.
			later := openPRsRestPRs()
			for i := range later {
				later[i].opened = "2026-01-01T00:01:00Z"
			}
			rest := openPRsRestNew(t, site.repo, later)
			if got := site.run(t, rest, openPRsRestSpent); !openPRsRestSameLines(got, want) {
				t.Errorf("by REST it printed\n%q\nand by GraphQL\n%q", got, want)
			}
			if got := rest.calls("pr list -R"); len(got) != 0 {
				t.Errorf("with GraphQL spent it still ran %q", got)
			}
			reads := rest.calls("api repos/"+site.repo+"/pulls", "api user")
			if len(reads) == 0 || slices.ContainsFunc(reads, func(l string) bool { return !strings.HasPrefix(l, "etag ") }) {
				t.Errorf("the REST reads %q; want some, each conditional", reads)
			}
		})
	}
}

// .swarm/gh-rate can lack GraphQL's line, so the first word of a spent budget is the refusal of gh pr list: each
// read then goes on by REST, and says nothing of it.
func TestOpenPRsRestAfterARefusal(t *testing.T) {
	for name, site := range openPRsRestSites {
		t.Run(name, func(t *testing.T) {
			f := openPRsRestNew(t, site.repo, openPRsRestPRs())
			writeExecutable(t, f.root+"/bin/gh", strings.Replace(openPRsRestGh, "[ -e ", `case "$doc" in mine|list) echo "GraphQL: API rate limit already exceeded for user ID 1." >&2; exit 1 ;; esac
[ -e `, 1))
			got := site.run(t, f, "")
			for _, part := range site.want {
				if !strings.Contains(got, part) {
					t.Errorf("it printed %q, want %q in it", got, part)
				}
			}
			if strings.Contains(got, "rate limit") || strings.Contains(got, "not checked") || len(f.calls("pr list -R")) != 1 {
				t.Errorf("it printed %q after the calls %q; want one refused list and no word of it", got, f.calls("pr list -R"))
			}
		})
	}
}

// A head's 101st check run can be a red one. If the list took the first 100 for all of them, wait --lead would
// tell the lead to merge the PR. With 100 runs, the same pass gives the line.
func TestOpenPRsRestManyCheckRuns(t *testing.T) {
	for total, line := range map[int]bool{100: true, 101: false} {
		f := openPRsRestNew(t, "o/r", openPRsRestPRs()[:1])
		runs := slices.Repeat([]map[string]any{{"name": "test", "status": "completed", "conclusion": "success", "html_url": "u"}}, 100)
		f.json("repos/o/r/commits/"+openPRsRestPR{n: 1}.head()+"/check-runs", map[string]any{"total_count": total, "check_runs": runs})
		out := openPRsRestHeads(t, f, openPRsRestSpent)
		if got := strings.Contains(out, "merge: ") || strings.Contains(out, "unmerged: "); got != line {
			t.Errorf("%d check runs: wait --lead printed %q; want a line for the PR: %v", total, out, line)
		}
	}
}

// By REST the list comes from the report cache on a second next, and its conditional reads run in the cache's
// detached copy. The mergeable read is made afresh, as a kept answer would hide a new conflict: if it were
// kept, the second next would still name the PR.
func TestOpenPRsRestQueuedCache(t *testing.T) {
	f := openPRsRestNew(t, "o/svc", openPRsRestPRs()[:1])
	fx, _, w, errs := nextQueuedWire(t, "120")
	f.before(fx.root + "/bin/gh")
	t.Setenv(nextCacheEnv, "90")
	t.Setenv(runMainEnv, "1") // the detached copy is this test binary, and must run as the command
	nextArmsWrite(t, fx.proj+"/.swarm/gh-rate", openPRsRestSpent)
	nextArmsWrite(t, fx.proj+"/docs/stories/green.md", "---\nstatus: review\nkind: code\nepic: e1\n---\n")
	redScanKeep(w.c, "https://github.com/o/svc", "o/svc")
	if got := nextQueuedLines(w, w.c, []string{"conduct-e1"})[0]; len(got) != 1 || !strings.Contains(got[0], "#1 story/green green ") {
		t.Fatalf("queued lines %q, stderr %q; want the green PR's", got, errs)
	}
	conflict := openPRsRestPRs()[:1]
	conflict[0].mergeable = false
	f.json("repos/o/svc/pulls/1", map[string]any{"number": 1, "mergeable": false, "head": map[string]any{"sha": conflict[0].head(), "ref": "story/green"}})
	if got := nextQueuedLines(w, w.c, []string{"conduct-e1"})[0]; len(got) != 0 {
		t.Errorf("queued lines %q once the PR conflicts; want none", got)
	}
	// A PR whose head moved since the kept list is not waiting at the head the list names.
	f.json("repos/o/svc/pulls/1", map[string]any{"number": 1, "mergeable": true, "head": map[string]any{"sha": "new", "ref": "story/green"}})
	if got := nextQueuedLines(w, w.c, []string{"conduct-e1"})[0]; len(got) != 0 || errs.Len() != 0 {
		t.Errorf("queued lines %q, stderr %q once the PR has a new head; want none", got, errs)
	}
	if lists := f.calls("api repos/o/svc/pulls?"); len(lists) != 1 || !strings.HasPrefix(lists[0], "etag ") {
		t.Errorf("three runs listed the PRs by %q; want one conditional read, then the kept answer", lists)
	}
}

// By REST a read the deadline cuts, or one that fails, is said and named, as gh pr list's is.
func TestOpenPRsRestQueuedFailures(t *testing.T) {
	for _, c := range []struct{ path, want string }{
		{"pulls", "warning: gh cannot list o/svc's open PRs, so which of them wait for a review is unknown\n"},
		{"pulls/1", "warning: gh cannot read whether o/svc #1 story/green has a conflict, so whether it waits for a review is unknown\n"},
	} {
		f := openPRsRestNew(t, "o/svc", openPRsRestPRs()[:1])
		tellMust(t, os.Remove(filepath.Join(f.root, "repos_o_svc_"+strings.ReplaceAll(c.path, "/", "_")+".json")))
		if got := openPRsRestQueued(t, f, openPRsRestSpent); !strings.HasSuffix(got, c.want) || strings.Contains(got, "queued:") {
			t.Errorf("%s fails: %q, want it to end %q with no queued: line", c.path, got, c.want)
		}
	}
	for _, c := range []struct{ path, want string }{
		{"*pulls\\?*", "not checked: o/svc's open PRs waiting for a review (gh api cut at 2 s)"},
		{"*pulls/1*", "not checked: whether o/svc #1 story/green waits for a review (gh api cut at 2 s)"},
	} {
		f := openPRsRestNew(t, "o/svc", openPRsRestPRs()[:1])
		writeExecutable(t, f.root+"/bin/gh", strings.Replace(openPRsRestGh, "prev= ", `case "$*" in `+c.path+`) exec sleep 30 ;; esac
prev= `, 1))
		fx, _, w, _ := nextQueuedWire(t, "120")
		f.before(fx.root + "/bin/gh")
		nextArmsWrite(t, fx.proj+"/.swarm/gh-rate", openPRsRestSpent)
		nextArmsWrite(t, fx.proj+"/docs/stories/green.md", "---\nstatus: review\nkind: code\nepic: e1\n---\n")
		w.window.Seconds = 2 // what the lines say; the window itself is wider, so a loaded machine reaches the read
		w.window.End = strconv.FormatFloat(float64(time.Now().Add(5*time.Second).UnixMilli())/1000, 'f', 3, 64)
		if got := nextQueuedLines(w, w.c, []string{"conduct-e1"})[0]; !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s hangs: lines %q, want %q", c.path, got, c.want)
		}
		if names := strings.Split(nextAgentsSkipped(t, w), "\n"); !slices.Contains(names, nextQueuedREST) {
			t.Errorf("%s hangs: the skip file names %q, want %q", c.path, names, nextQueuedREST)
		}
	}
}
