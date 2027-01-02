package main

// swarm.sh work (work.go) run as a process of its own over a project in git, with a git, gh, herdr, claude and
// ps in front of the real ones. Each answers from a file under the root, so a case changes files alone.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/work"
)

const (
	workTestPR   = "https://github.com/o/r/pull/7"
	workTestHead = "1111111111111111111111111111111111111111"
	workTestSID  = "55555555-4444-5555-6666-777777777777"
	// workTestInfo is herdr's answer about a pane whose shell runs nothing.
	workTestInfo = `{"result":{"process_info":{"shell_pid":4242}}}`
)

// workTestStub logs its call and answers from files named after it: <name>.fail holds words, and a call that
// holds them fails and says so; one that holds <name>.hang's words sleeps past any deadline here. The %s is
// what else it does.
const workTestStub = `#!/bin/bash
name=${0##*/} root=${0%%/bin/*}
all=" ${*//$'\n'/ } "
echo "$name$all" >> "$root/calls.log"
[ ! -e "$root/$name.hang" ] || case "$all" in *"$(cat "$root/$name.hang")"*) exec sleep 60 ;; esac
[ ! -e "$root/$name.fail" ] || case "$all" in *"$(cat "$root/$name.fail")"*) echo "$name broke" >&2; exit 3 ;; esac
%s
`

// workTestFx is one project, its stubs and the time its board's ages count from.
type workTestFx struct {
	nextArmsFx
	t   *testing.T
	now time.Time
}

// workTestNew makes a project on branch main with an empty board, merge = agent and a GitHub origin with no
// open PR.
func workTestNew(t *testing.T) *workTestFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	checkout, err := filepath.Abs("../..")
	tellMust(t, err)
	f := &workTestFx{nextArmsFx: nextArmsFx{root: root, proj: root + "/proj", swarm: checkout + "/bin/swarm.sh"}, t: t, now: clock.Real()}
	git, err := exec.LookPath("git")
	tellMust(t, err)
	for name, does := range map[string]string{
		"git":    "exec '" + git + `' "$@"`,
		"gh":     `case "$all" in *"pullRequest(number"*) cat "$root/ended.json" ;; *" r=other "*) cat "$root/other.json" ;; *) cat "$root/open.json" ;; esac`,
		"herdr":  `case "$1 $2" in "agent list") cat "$root/agents.json" ;; "pane process-info") cat "$root/info.json" ;; *) exit 1 ;; esac`,
		"claude": "exit 1",
		"ps":     `cat "$root/ps.txt"`,
	} {
		closeTestWrite(t, root+"/bin/"+name, fmt.Sprintf(workTestStub, does))
	}
	f.write("info.json", workTestInfo)
	f.write("ps.txt", "4242 1 10:00 zsh\n")
	f.write("tmp/keep", "")
	f.agents()
	f.open()
	f.write("proj/.claude/swarm/config", "merge = agent\n")
	f.write("proj/.swarm/events.tsv", "")
	f.git("init", "-q", "-b", "main")
	f.git("remote", "add", "origin", "https://github.com/o/r")
	f.write("proj/docs/epics/README.md", "# Epics\n")
	f.write("proj/docs/stories/README.md", "# Stories\n")
	f.commit(90 * 24 * time.Hour)
	f.git("update-ref", "refs/remotes/origin/main", "HEAD")
	return f
}

// write writes rel under the root.
func (f *workTestFx) write(rel, text string) {
	f.t.Helper()
	nextArmsWrite(f.t, f.root+"/"+rel, text)
}

// remove takes rel away.
func (f *workTestFx) remove(rel string) {
	f.t.Helper()
	tellMust(f.t, os.RemoveAll(f.root+"/"+rel))
}

// git runs git in the project.
func (f *workTestFx) git(args ...string) {
	f.t.Helper()
	nextArmsRun(f.t, f.nextArmsFx, "git", args...)
}

// item writes a story or an epic ("stories/a") with front-matter lines and commits the board as made ago.
func (f *workTestFx) item(name string, ago time.Duration, lines ...string) {
	f.t.Helper()
	f.write("proj/docs/"+name+".md", "---\n"+strings.Join(lines, "\n")+"\n---\n\n# "+filepath.Base(name)+"\n")
	f.commit(ago)
}

// commit commits the board as made ago.
func (f *workTestFx) commit(ago time.Duration) {
	f.t.Helper()
	f.git("add", "-A", "docs")
	at := f.at(ago)
	nextArmsRun(f.t, f.nextArmsFx, "env", "GIT_COMMITTER_DATE="+at, "git", "-c", "user.name=t", "-c", "user.email=t@example.com",
		"-c", "commit.gpgsign=false", "-c", "maintenance.auto=false", "commit", "-q", "-m", "the board", "--date", at)
}

// at is the time ago, as git, GitHub and events.tsv write it.
func (f *workTestFx) at(ago time.Duration) string { return f.now.Add(-ago).UTC().Format(time.RFC3339) }

// agents makes herdr list each "<name> <status>", in a pane of this project's that is named after it.
func (f *workTestFx) agents(agents ...string) {
	f.t.Helper()
	list, tab := []map[string]string{}, ""
	for i, a := range agents {
		name, status, _ := strings.Cut(a, " ")
		pane := fmt.Sprintf("w:p%d", i+1)
		list = append(list, map[string]string{"name": name, "agent_status": status, "pane_id": pane})
		tab += pane + " " + name + "\n"
	}
	b, err := json.Marshal(map[string]any{"result": map[string]any{"agents": list}})
	tellMust(f.t, err)
	f.write("agents.json", string(b))
	f.write("proj/.swarm/state/tab-1", tab)
}

// open makes GitHub list prs as the repo's open PRs, each a JSON object.
func (f *workTestFx) open(prs ...string) {
	f.t.Helper()
	f.write("open.json", `{"data":{"repository":{"nameWithOwner":"o/r","pullRequests":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[`+
		strings.Join(prs, ",")+`]}}}}`)
}

// pr is PR 7, on story s's branch, opened 6 hours ago, with one check of the given status and conclusion that
// ended 5 hours ago.
func (f *workTestFx) pr(queued bool, status, conclusion string) string {
	return fmt.Sprintf(`{"url":%q,"headRefName":"story/s","headRefOid":%q,"isInMergeQueue":%t,"createdAt":%q,"author":{"login":"me"},`+
		`"commits":{"nodes":[{"commit":{"oid":%q,"committedDate":%q,"statusCheckRollup":{"contexts":{"totalCount":1,"nodes":[`+
		`{"__typename":"CheckRun","databaseId":1,"name":"test","status":%q,"conclusion":%q,"completedAt":%q,"checkSuite":{"status":"COMPLETED"}}]}}}}]},`+
		`"reviews":{"totalCount":0,"nodes":[]}}`, workTestPR, workTestHead, queued, f.at(6*time.Hour+time.Minute), workTestHead,
		f.at(7*time.Hour), status, conclusion, f.at(5*time.Hour+time.Minute))
}

// run runs swarm.sh with args in the project, inside herdr unless env says not, and gives all it printed.
func (f *workTestFx) run(env []string, args ...string) (string, int) {
	f.t.Helper()
	cmd := exec.Command("bash", append([]string{f.swarm}, args...)...)
	cmd.Dir = f.proj
	cmd.Env = nextArmsEnv(f.nextArmsFx, append([]string{"SWARMDEV_BIN=" + os.Args[0], runMainEnv + "=1", "HERDR_ENV=1", "TMPDIR=" + f.root + "/tmp"}, env...)...)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		f.t.Fatalf("swarm.sh %q: %v", args, err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

// workTestNoRequest is what work prints above the board's rows in a project with no store.
const workTestNoRequest = workRequestsHeading + "\n  " + workRequestsNone + "\n\n"

// work is the rows swarm.sh work prints, and its last line when it names a cut read. Another exit than 0, or a
// line that is no row, such as one on stderr, fails the test. So does a request, as no store is there.
func (f *workTestFx) work(env ...string) (rows []string, skipped string) {
	f.t.Helper()
	out, code := f.run(env, "work")
	for strings.HasPrefix(out, "swarm: read "+f.proj+"/") { // the reads of what waits on the user say it on stderr too
		_, out, _ = strings.Cut(out, "\n")
	}
	body, ok := strings.CutPrefix(out, workTestNoRequest+workHeading+"\n")
	if body, skipped, _ = strings.Cut(body, "\n\n"); code != 0 || !ok {
		f.t.Fatalf("work exited %d and printed\n%s\nwant 0 and its list", code, out)
	}
	for l := range strings.Lines(body) {
		if !strings.HasPrefix(l, "  story ") && !strings.HasPrefix(l, "  epic ") {
			f.t.Fatalf("work printed\n%s\nwant rows alone", out)
		}
		rows = append(rows, strings.TrimSpace(l))
	}
	return rows, strings.TrimSpace(skipped)
}

// row is the one row of item ("story s").
func (f *workTestFx) row(item string, env ...string) string {
	f.t.Helper()
	rows, _ := f.work(env...)
	return workTestRow(f.t, rows, item)
}

func workTestRow(t *testing.T, rows []string, item string) string {
	t.Helper()
	got := ""
	for _, r := range rows {
		if strings.HasPrefix(r, item+": ") {
			if got != "" {
				t.Errorf("%s has two rows in\n%s", item, strings.Join(rows, "\n"))
			}
			got = r
		}
	}
	if got == "" {
		t.Errorf("no row for %s in\n%s", item, strings.Join(rows, "\n"))
	}
	return got
}

// workTestBoard is a board with an item of each status: see TestWorkCommand's rows.
func workTestBoard(t *testing.T) *workTestFx {
	t.Helper()
	f := workTestNew(t)
	day := 24 * time.Hour
	f.item("epics/split", 20*day+time.Hour, "status: split")
	f.item("epics/both", 18*day+time.Hour, "status: later")
	f.item("epics/new", 16*day+time.Hour, "status: draft", "parent: split")
	f.item("epics/mine", 15*day+time.Hour, "status: draft")
	f.item("stories/both", 14*day+time.Hour, "status: later", "kind: code")
	f.item("stories/done", 13*day+time.Hour, "status: done", "kind: code")
	f.item("epics/old", 12*day+time.Hour, "status: done")
	f.item("epics/e", 11*day+time.Hour, "status: active")
	f.item("stories/a", 10*day+time.Hour, "status: ready", "kind: code", "epic: e")
	f.item("stories/b", 8*day+time.Hour, "status: blocked", "kind: code", "epic: e", "depends_on: [a]")
	f.write("proj/docs/stories/fresh.md", "---\nstatus: draft\nkind: code\n---\n") // in no commit, so it never moved
	return f
}

// Each open story and epic has one whole row, a later, draft and split one too, the longest quiet first and
// one that never moved before them all. A story and an epic may share a slug. If an item were left out, a
// done one or the README listed, or the order reversed, this goes red.
func TestWorkCommand(t *testing.T) {
	t.Parallel()
	f := workTestBoard(t)
	moved := func(days int) string {
		return fmt.Sprintf("last moved %d d ago (%s, board commit)", days, f.at(time.Duration(days)*24*time.Hour+time.Hour))
	}
	want := []string{
		"story fresh: owner lead, waits on builder: fresh; last moved not known: no counted event was found",
		"epic split: owner lead, waits on child epics: new; " + moved(20),
		"epic both: owner user, waits on the user: later epic; " + moved(18),
		"epic new: owner lead, waits on going active: new; " + moved(16),
		"epic mine: owner user, waits on the user: draft epic; " + moved(15),
		"story both: owner user, waits on the user: later story; " + moved(14),
		"story a: owner lead, waits on builder: a; " + moved(10),
		"story b: owner lead, waits on dependency: a; " + moved(8),
		"epic e: owner lead, waits on stories: a, b; " + moved(8),
	}
	rows, skipped := f.work()
	if got := strings.Join(rows, "\n"); got != strings.Join(want, "\n") || skipped != "" {
		t.Errorf("work printed\n%s\n%s\nwant\n%s", got, skipped, strings.Join(want, "\n"))
	}
	if calls, err := os.ReadFile(f.root + "/calls.log"); err != nil || strings.Contains(string(calls), "claude ") || strings.Contains(string(calls), "\ngh ") {
		t.Errorf("work called\n%s(%v)\nwant no claude, and no gh with no story that may have a PR", calls, err)
	}
	if out, code := f.run(nil, "work", "--all"); code != exitUsage || out != "swarm: "+workUsage+"\n" {
		t.Errorf("work --all exited %d and printed %q; want %d and the usage", code, out, exitUsage)
	}
	for _, name := range []string{"stories", "epics"} {
		f.remove("proj/docs/" + name)
		f.write("proj/docs/"+name, "")
		if out, code := f.run(nil, "work"); code != 1 || !strings.HasSuffix(out, "/docs/"+name+": not a directory\n") {
			t.Errorf("with docs/%s no folder work exited %d and printed %q; want 1 and why", name, code, out)
		}
		f.remove("proj/docs/" + name)
	}
	if out, code := f.run(nil, "work"); code != 0 || out != workTestNoRequest+workHeading+"\n  "+workNone+"\n" {
		t.Errorf("with an empty board work exited %d and printed %q; want it to say none is open", code, out)
	}
}

// workTestStory is story s of epic e, whose conductor runs, built by an agent that worked 2 hours ago, with its
// worktree beside the project and PR 7 open and green.
func workTestStory(t *testing.T) *workTestFx {
	t.Helper()
	f := workTestNew(t)
	f.item("epics/e", 11*24*time.Hour, "status: active")
	f.item("stories/s", 10*24*time.Hour, "status: ready", "kind: code", "epic: e")
	f.write("proj/.swarm/events.tsv", f.at(9*24*time.Hour)+"\tconduct\te\tw:1\tok\n")
	f.build()
	f.open(f.pr(false, "COMPLETED", "SUCCESS"))
	return f
}

// build starts s's build: its worktree, its agent and its session.
func (f *workTestFx) build() {
	f.t.Helper()
	f.git("worktree", "add", "-q", "-b", "story/s", f.root+"/proj-wt/s")
	f.write("proj/.swarm/agents.tsv", "2026-12-01\tcode\ts\tclaude\topus\thigh\t"+workTestSID+"\n")
	f.write(workTestLog, `{"type":"assistant","timestamp":"`+f.at(2*time.Hour+time.Minute)+`","message":{"model":"claude-opus","content":[]}}`+"\n")
	f.agents("conduct-e idle", "s idle")
}

// workTestLog is the log of s's builder's session.
const workTestLog = "claude/projects/p/" + workTestSID + ".jsonl"

// workTestPass is a findings file that passed on PR 7's head.
const workTestPass = "head: " + workTestHead + "\n\n## Findings\n\nnone\n"

// One story goes from ready to merged by changes of files and of the stubs' answers alone, and its row names
// the right owner and wait at each step. If a fact were read from the wrong place, or not at all, a step goes
// red.
func TestWorkWalk(t *testing.T) {
	t.Parallel()
	f := workTestNew(t)
	f.item("epics/e", 11*24*time.Hour, "status: active")
	f.item("stories/review-s", 11*24*time.Hour, "status: later", "kind: code") // its builder would be named as s's review agent is
	f.item("stories/s", 10*24*time.Hour, "status: ready", "kind: code", "epic: e")
	f.write("proj/.swarm/events.tsv", f.at(9*24*time.Hour)+"\tconduct\te\tw:1\tok\n")
	f.agents("conduct-e idle")
	for _, step := range []struct {
		name   string
		change func()
		want   string
	}{
		{"ready", func() {}, "conductor, waits on builder: s"},
		{"held for a wave", func() {
			f.write("proj/.swarm/events.tsv", f.at(9*24*time.Hour)+"\tconduct\te\tw:1\tok\n"+f.at(8*24*time.Hour)+"\thold\ts\tw:1\tok (next wave)\n")
		}, "conductor, waits on hold: next wave"},
		{"building", f.build, "builder, waits on builder: s"},
		{"its builder on a prompt", func() { f.agents("conduct-e idle", "s blocked") }, "user, waits on a prompt: s"},
		{"PR open, CI running", func() { f.agents("conduct-e idle", "s idle"); f.open(f.pr(false, "IN_PROGRESS", "")) }, "conductor, waits on CI: " + workTestPR},
		{"a red check", func() { f.open(f.pr(false, "COMPLETED", "FAILURE")) }, "builder, waits on failed check: " + workTestPR},
		{"PR open with no review agent", func() { f.open(f.pr(false, "COMPLETED", "SUCCESS")) }, "conductor, waits on review agent: review-s"},
		{"under review", func() {
			f.write("proj/.swarm/briefs/review-s.md", "Review "+workTestPR+", the PR of story s\n")
			f.write("proj/.swarm/agents.tsv", "2026-12-01\tcode\ts\tclaude\topus\thigh\t"+workTestSID+"\n2026-12-01\treview\treview-s\tclaude\topus\thigh\n")
			f.agents("conduct-e idle", "s idle", "review-s working")
		}, "review agent, waits on review agent: review-s"},
		{"findings sent", func() {
			f.write("proj/.swarm/reviews/s.md", "head: "+workTestHead+"\n\n## Findings\n\n- fix it\n")
		}, "builder, waits on builder: s"},
		{"passed", func() { f.write("proj/.swarm/reviews/s.md", workTestPass) }, "review agent, waits on merge: " + workTestPR},
		{"in the merge queue", func() { f.open(f.pr(true, "COMPLETED", "SUCCESS")) }, "review agent, waits on merge queue: " + workTestPR},
		{"the user's to merge", func() {
			f.open(f.pr(false, "COMPLETED", "SUCCESS"))
			f.write("proj/.claude/swarm/config", "merge = human\n")
			f.item("stories/s", 9*24*time.Hour, "status: review", "kind: code", "epic: e", "prs: "+workTestPR)
		}, "user, waits on the user: merge"},
		{"merged by hand", func() {
			f.open()
			f.write("ended.json", `{"data":{"repository":{"p7":{"state":"MERGED","mergedAt":"`+f.at(time.Hour+time.Minute)+`"}}}}`)
		}, "lead, waits on reconcile: " + workTestPR},
	} {
		step.change()
		if got := f.row("story s"); !strings.HasPrefix(got, "story s: owner "+step.want+"; last moved ") || strings.Contains(got, "not read") {
			t.Errorf("%s: %s\nwant owner %s, and every read made", step.name, got, step.want)
		}
	}
	if got, want := f.row("story s"), "; last moved 1 h ago ("+f.at(time.Hour+time.Minute)+", merge)"; !strings.HasSuffix(got, want) {
		t.Errorf("%s\nwant it to end %q", got, want)
	}
}

// workTestZero matches what a row may never hold: a count of none, or nothing where a value goes.
var workTestZero = regexp.MustCompile(`(^|[ ,(])0([ ,)]|$)|owner ,|waits on ;|last moved ;|: ;|: $`)

// Each read fails in turn, and the row it touches says which and why, with a row still there for every item.
// If a failed read gave a row with 0, a blank or an owner it cannot know, or took a row away, this goes red.
// It is also red if one of a builder's session, pane and worktree reads failed with no word while the others
// answered.
func TestWorkUnread(t *testing.T) {
	t.Parallel()
	const notKnown = "owner not known, waits on "
	const builder = "owner builder, waits on builder: s; last moved "
	later := clock.Real().Add(time.Hour).Unix()
	for _, c := range []struct {
		name   string
		change func(f *workTestFx)
		env    []string
		want   []string // all in the row of s
		cut    string   // the read named in the last line, "" for none
		others bool     // the row of a too, which no build started
		epic   string   // in the row of e, "" for anything
	}{
		{name: "gh fails", change: func(f *workTestFx) { f.write("gh.fail", "graphql") },
			want: []string{notKnown + "not known; last moved 2 h ago or less (", "builder's tool activity); not read: its PR: o/r: gh failed (exit 3): gh broke"}},
		{name: "budgets spent", change: func(f *workTestFx) {
			f.write("proj/.swarm/gh-rate", fmt.Sprintf("10 5000 %d\ngraphql 0 5000 %d\n", later, later))
		}, want: []string{notKnown, "not read: its PR: o/r: GitHub's API budgets are both spent until "}},
		{name: "gh cut", change: func(f *workTestFx) { f.write("gh.hang", "graphql") }, env: []string{"SWARM_REPORT_SECONDS=6"},
			want: []string{notKnown, "its PR: o/r: gh was cut short: " + errWaitsReadyCut.Error(), "the builder, its session: s: " + errWaitsReadyCut.Error()},
			cut:  "skipped (over 6 s): " + workPRsRead + ", " + workBuildersRead},
		{name: "a PR of the board's not read", change: func(f *workTestFx) {
			f.open()
			f.item("stories/s", 9*24*time.Hour, "status: review", "kind: code", "epic: e", "prs: "+workTestPR)
			f.write("ended.json", `{"data":{"repository":{"p7":null}}}`)
		}, want: []string{notKnown, "not read: o/r: " + workTestPR + ": unreadable answer: no such PR in it"}},
		{name: "herdr fails", change: func(f *workTestFx) { f.write("herdr.fail", "agent list") },
			want: []string{notKnown, "not read: " + workNoList + "; the builder, its pane's tests: s: " + workNoList}},
		{name: "herdr answers no list", change: func(f *workTestFx) { f.write("agents.json", "oops") },
			want: []string{notKnown, "not read: herdr agent list gave no agent list: "}},
		{name: "herdr's answer has no list", change: func(f *workTestFx) { f.write("agents.json", `{"error":{"message":"busy"}}`) },
			want: []string{notKnown, "not read: " + workNoList}},
		{name: "a tab record fails", change: func(f *workTestFx) {
			if os.Geteuid() == 0 {
				f.t.Skip("root reads every file")
			}
			tellMust(f.t, os.Chmod(f.proj+"/.swarm/state/tab-1", 0))
		}, want: []string{notKnown, "not read: which of herdr's panes are this project's: ", "permission denied"}},
		{name: "outside herdr", env: []string{"HERDR_ENV="}, want: []string{notKnown, "not read: " + workOutside}},
		{name: "git log fails", change: func(f *workTestFx) { f.write("git.fail", " log ") }, others: true,
			want: []string{"last moved 2 h ago or less (", "the board's commits: git exited 3: git broke"}},
		{name: "git log cut", change: func(f *workTestFx) { f.write("git.hang", " -U0 ") }, env: []string{"SWARM_REPORT_SECONDS=6"}, others: true,
			want: []string{notKnown, "the board's commits: git could not run: " + errWaitsReadyCut.Error()}, cut: "skipped (over 6 s): " + workBoardRead + ", " + workBranchesRead + ", " + workBuildersRead},
		{name: "the branches fail", change: func(f *workTestFx) { f.write("git.fail", " for-each-ref --no-merged") }, others: true,
			want: []string{" or less (", "the story branches in ", ": git exited 3: git broke"}},
		{name: "the branches fail and only a branch says it has a PR", change: func(f *workTestFx) {
			f.remove("proj-wt/s")
			f.agents("conduct-e idle")
			f.open(f.pr(false, "COMPLETED", "FAILURE"))
			f.write("git.fail", " for-each-ref --no-merged")
		}, others: true, want: []string{"owner conductor, waits on failed check: " + workTestPR, "the story branches in "}},
		{name: "events.tsv fails", change: func(f *workTestFx) { f.remove("proj/.swarm/events.tsv"); f.write("proj/.swarm/events.tsv/x", "") }, others: true,
			want: []string{notKnown, "last moved 2 h ago or less (", "not read: events.tsv: "}},
		{name: "its board file fails", change: func(f *workTestFx) { f.remove("proj/docs/stories/s.md"); f.write("proj/docs/stories/s.md/x", "") }, others: true, epic: notKnown + "not known; last moved 10 d ago or less (",
			want: []string{notKnown, "not read: its board file: "}},
		{name: "the HLDs fail", change: func(f *workTestFx) { f.write("proj/docs/hld", "") }, others: true,
			want: []string{notKnown, "not read: the HLDs: "}},
		{name: "an HLD fails", change: func(f *workTestFx) { f.write("proj/docs/hld/h.md/x", "") }, others: true,
			want: []string{notKnown, "not read: the HLD h.md: "}},
		{name: "what waits on the user fails", change: func(f *workTestFx) {
			f.item("stories/s", 9*24*time.Hour, "status: review", "kind: code", "epic: e", "prs: "+workTestPR)
			f.write("proj/.swarm/reviews/s.md", workTestPass)
			f.write("proj/.swarm/reviews/s.stop.md/x", "")
		}, others: true, epic: notKnown, want: []string{notKnown, "not read: all that waits on the user: "}},
		{name: "the origin fails", change: func(f *workTestFx) { f.write("git.fail", " remote get-url ") },
			want: []string{notKnown, "its PR: ", "/proj has no origin git could read"}},
		{name: "the session fails", change: func(f *workTestFx) { f.remove(workTestLog); f.write(workTestLog+"/x", "") },
			want: []string{"owner conductor, waits on review agent: review-s", " or less (", "not read: the builder, its session: s: ", "is a directory"}},
		{name: "the session's side logs fail", change: func(f *workTestFx) { f.write(strings.TrimSuffix(workTestLog, ".jsonl")+"/subagents", "") },
			want: []string{"last moved 2 h ago or less (", "not read: the builder, its session: s: ", "subagents: not a directory"}},
		{name: "no log of the session", change: func(f *workTestFx) { f.remove(workTestLog) },
			want: []string{"not read: the builder, its session: s: no log of its session " + workTestSID + " is under "}},
		{name: "the pane fails", change: func(f *workTestFx) { f.write("herdr.fail", "process-info") },
			want: []string{"last moved 2 h ago or less (", "not read: the builder, its pane's tests: s: herdr pane process-info: "}},
		{name: "the pane names no shell", change: func(f *workTestFx) { f.write("info.json", "{}") },
			want: []string{"not read: the builder, its pane's tests: s: herdr pane process-info named no shell"}},
		{name: "ps fails", change: func(f *workTestFx) { f.write("ps.fail", "pid=") },
			want: []string{"not read: the builder, its pane's tests: s: ps: "}},
		{name: "the worktree fails", change: func(f *workTestFx) { f.write("git.fail", " status --porcelain -z ") },
			want: []string{"last moved 2 h ago or less (", "not read: the builder, its worktree's edits: s: git status exited 3: git broke"}},
		{name: "a task's output file is gone", change: func(f *workTestFx) {
			f.write(workTestLog, `{"type":"assistant","timestamp":"`+f.at(2*time.Hour+time.Minute)+`","message":{"model":"claude-opus","content":[]}}`+"\n"+
				`{"type":"assistant","timestamp":"`+f.at(5*time.Minute)+`","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make check","run_in_background":true}}]}}`+"\n"+
				`{"type":"user","timestamp":"`+f.at(5*time.Minute)+`","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1. Output is being written to: `+
				f.root+`/tasks/b1.output. You will be notified"}]},"toolUseResult":{"backgroundTaskId":"b1"}}`+"\n")
		}, want: []string{"last moved 5 min ago or less (", "not read: the builder, its background tasks: s: whether a task still runs: ", "no such file"}},
		{name: "whether it has a worktree fails", change: func(f *workTestFx) {
			if os.Geteuid() == 0 {
				f.t.Skip("root reads every folder")
			}
			tellMust(f.t, os.Chmod(f.root+"/proj-wt", 0))
			f.t.Cleanup(func() { _ = os.Chmod(f.root+"/proj-wt", 0o755) })
		}, others: true, want: []string{notKnown, "last moved 2 h ago or less (", "the builder, its worktree's edits: s: its worktree: ", "permission denied"}},
		{name: "whether it has a review brief fails", change: func(f *workTestFx) {
			f.remove("proj/.swarm/briefs")
			f.write("proj/.swarm/briefs", "")
			f.write("proj/.swarm/reviews/s.md/x", "")
		}, others: true, want: []string{notKnown, "not read: its review brief: ", "; its findings file: "}},
		{name: "the findings file fails", change: func(f *workTestFx) { f.write("proj/.swarm/reviews/s.md/x", "") },
			want: []string{notKnown, "not read: its findings file: "}},
		{name: "another story's builder has its name", change: func(f *workTestFx) {
			f.write("proj/.swarm/agents.tsv", "2026-12-01\treview\ts\tclaude\topus\thigh\t"+workTestSID+"\n")
		}, want: []string{"the builder, its session: s: the last agent of that name was a review agent"}},
		{name: "no PR yet", change: func(f *workTestFx) { f.open() }, want: []string{builder + "2 h ago ("}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := workTestStory(t)
			f.item("stories/a", 9*24*time.Hour, "status: blocked", "kind: code", "depends_on: [s]")
			if c.change != nil {
				c.change(f)
			}
			rows, skipped := f.work(c.env...)
			s := workTestRow(t, rows, "story s")
			for _, want := range c.want {
				if !strings.Contains(s, want) {
					t.Errorf("%s\nwant in it %q", s, want)
				}
			}
			a := workTestRow(t, rows, "story a")
			if strings.Contains(a, "not read: ") != c.others {
				t.Errorf("%s\nwant a read of it missing: %t", a, c.others)
			}
			if e := workTestRow(t, rows, "epic e"); !strings.Contains(e, c.epic) {
				t.Errorf("%s\nwant in it %q", e, c.epic)
			}
			for _, r := range rows {
				if said, _, _ := strings.Cut(r, "; not read: "); workTestZero.MatchString(said) {
					t.Errorf("a row with a 0 or a blank: %s", r)
				}
			}
			if skipped != c.cut || len(rows) != 3 {
				t.Errorf("%d rows, then %q; want 3, then %q", len(rows), skipped, c.cut)
			}
		})
	}
}

// A PR on another repo's story/s branch is not story s's, though that repo is read for a story of its own,
// unless s's prs: lists it. If PRs were matched by slug alone, s would be given the other repo's red PR.
func TestWorkOtherRepo(t *testing.T) {
	t.Parallel()
	f := workTestStory(t)
	f.write("repos/keep", "")
	f.write("proj/.claude/swarm/config", "merge = agent\nrepos_dir = "+f.root+"/repos\n")
	nextArmsRun(t, f.nextArmsFx, "git", "clone", "-q", f.proj, f.root+"/repos/other")
	nextArmsRun(t, f.nextArmsFx, "git", "-C", f.root+"/repos/other", "remote", "set-url", "origin", "https://github.com/o/other")
	f.item("stories/x", 9*24*time.Hour, "status: review", "kind: code", "repo: other")
	f.open()
	theirs := strings.ReplaceAll(f.pr(false, "COMPLETED", "FAILURE"), "/r/pull/", "/other/pull/")
	f.write("other.json", `{"data":{"repository":{"nameWithOwner":"o/other","pullRequests":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[`+
		theirs+","+strings.NewReplacer("story/s", "story/x", "pull/7", "pull/8").Replace(theirs)+`]}}}}`)
	rows, _ := f.work()
	if got := workTestRow(t, rows, "story s"); !strings.HasPrefix(got, "story s: owner builder, waits on builder: s; ") {
		t.Errorf("%s\nwant no PR of the other repo's", got)
	}
	if got := workTestRow(t, rows, "story x"); !strings.Contains(got, "waits on failed check: https://github.com/o/other/pull/8; ") {
		t.Errorf("%s\nwant its own repo's PR", got)
	}
	f.item("stories/s", 9*24*time.Hour, "status: ready", "kind: code", "epic: e", "prs: https://github.com/o/other/pull/7")
	if got := f.row("story s"); !strings.Contains(got, "waits on failed check: https://github.com/o/other/pull/7; ") {
		t.Errorf("%s\nwant the PR its prs: lists", got)
	}
}

// What makes work's reads say more leaves stalls as it was: with the README among the epics, a findings file
// that cannot be read and git with no branch list, stalls says what it said before. If either of work's
// changes to board reached stalls, this goes red.
func TestWorkLeavesStalls(t *testing.T) {
	t.Parallel()
	f := workTestStory(t)
	f.write("proj/.swarm/reviews/s.md/x", "")
	f.write("git.fail", " status --porcelain -z ")
	f.write("herdr.fail", "process-info")
	f.item("stories/free", 9*24*time.Hour, "status: ready", "kind: code")
	past := f.now.Add(-5*time.Hour - time.Minute)
	tellMust(t, os.Chtimes(f.proj+"/docs/stories/free.md", past, past))
	f.git("branch", "story/free") // a ready story with a branch is no stall
	if out, code := f.run(nil, "stalls"); code != 0 || out != "" {
		t.Errorf("stalls exited %d and printed %q; want 0 and nothing", code, out)
	}
	f.git("branch", "-D", "-q", "story/free")
	want := "idle: free is ready with no build, for 5h01m, exit: swarm.sh story --strict free\n"
	if out, code := f.run(nil, "stalls"); code != 0 || !strings.HasPrefix(out, "idle: free is ready with no build, for 5h0") || strings.Count(out, "\n") != 1 {
		t.Errorf("stalls exited %d and printed %q; want 0 and about %q", code, out, want)
	}
}

// A run changes no file of the project but the log of its gh calls, and adds no line to events.tsv. If it had
// no bin/readonly/work, were timed, refreshed a git index, or left a temp file, this goes red.
func TestWorkReadOnly(t *testing.T) {
	t.Parallel()
	f := workTestStory(t)
	f.write("proj-wt/s/new.txt", "x")
	before, tmp := waitsTestFiles(t, f.proj), waitsTestFiles(t, f.root+"/tmp")
	if got := f.row("story s"); !strings.Contains(got, work.MovedActivity) {
		t.Errorf("%s\nwant its worktree's edit", got)
	}
	if diff := waitsTestDiff(before, waitsTestFiles(t, f.proj)); !strings.HasPrefix(diff, "+ "+f.proj+"/.swarm/gh-calls.tsv ") || strings.Count(diff, "\n") != 1 {
		t.Errorf("work changed the project's files:\n%swant the log of its gh calls alone", diff)
	}
	if diff := waitsTestDiff(tmp, waitsTestFiles(t, f.root+"/tmp")); diff != "" {
		t.Errorf("work left in TMPDIR:\n%s", diff)
	}
}

// A story that agents of an older version built, whose lines name that version or none and lack the newer
// fields, or that left no line at all, has a whole row. If a row needed a field of this version's, or an
// agents.tsv line, this goes red.
func TestWorkOlderVersion(t *testing.T) {
	t.Parallel()
	at := func(f *workTestFx) string { return f.at(3*time.Hour + time.Minute) }
	for name, c := range map[string]struct {
		events func(f *workTestFx) string
		moved  string
	}{
		"an older version": {func(f *workTestFx) string {
			return at(f) + "\treview-finished\ts\tw:1\tok ~~ version=0.30.0 round=1\n"
		}, "3 h ago (%s, review)"},
		"no version": {func(f *workTestFx) string { return at(f) + "\treview-finished\ts\tw:1\tok\n" }, "3 h ago (%s, review)"},
		"no line":    {func(*workTestFx) string { return "" }, "5 h ago (%s, check's result)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := workTestStory(t)
			f.write("proj/.swarm/events.tsv", c.events(f))
			f.remove("proj/.swarm/agents.tsv")
			moved := fmt.Sprintf(c.moved, map[bool]string{true: f.at(5*time.Hour + time.Minute), false: at(f)}[name == "no line"])
			if got, want := f.row("story s"), "story s: owner lead, waits on review agent: review-s; last moved "+moved; got != want {
				t.Errorf("%s\nwant\n%s", got, want)
			}
		})
	}
}

// Every kind of wait `waits` lists for a story or an epic is the user's but the four users leaves out. If
// next gains a kind, this goes red until someone says whose it is.
func TestWorkUserKinds(t *testing.T) {
	kinds := []next.WaitKind{next.WaitReady, next.WaitBlocked, next.WaitLaterStory, next.WaitKept, next.WaitMerge, next.WaitMergeUnread,
		next.WaitRefused, next.WaitLaterEpic, next.WaitStagedEpic, next.WaitDraftEpic, next.WaitStagePR, next.WaitDraftHLD,
		next.WaitPlanPR, next.WaitFinishPR, next.WaitUnplannedHLD}
	src, err := os.ReadFile("../../internal/next/waititem.go")
	tellMust(t, err)
	if n := len(regexp.MustCompile(`(?m)^\tWait\w+ +WaitKind = "`).FindAll(src, -1)); n != len(kinds) {
		t.Errorf("next has %d kinds of wait, and work's users knows %d: say in users whose the new one is", n, len(kinds))
	}
}
