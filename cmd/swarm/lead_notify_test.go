package main

// wait --lead's desktop notification (lead_notify.go), one step at a time: leadNotifyFixture is a poll's herdr list
// and the step alone, run as a process of its own, so a test counts the calls of one step. The whole command's
// tests are in moved_lead_notify_test.go.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// leadNotifyFixture is the entry a test runs the step through: lead-notify-fixture [<how long its reads may take>].
const leadNotifyFixture = "lead-notify-fixture"

func init() {
	register(leadNotifyFixture, entry{needsFrame: true, fixture: true, run: func(c *call) int {
		w, err := newLeadWaitWire(c, nil)
		if err != nil {
			return c.die(1, err.Error())
		}
		w.agents()
		bound := 20 * time.Second
		if len(c.args) > 0 {
			if bound, err = time.ParseDuration(c.args[0]); err != nil {
				return c.die(1, err.Error())
			}
		}
		if err := w.notify(context.Background(), bound); err != nil {
			return c.die(1, err.Error())
		}
		return 0
	}})
}

// leadNotifyStub is osascript and notify-send: it adds the notification's text, a line each, to <its folder's
// parent>/posts. osascript gets the text before the title, and notify-send after it. While posts.hang exists it
// writes its pid to posts.pid and hangs.
const leadNotifyStub = `#!/bin/sh
root="${0%/*}/.."
[ ! -e "$root/posts.hang" ] || { echo $$ > "$root/posts.pid"; exec /bin/sleep 60; }
while [ "$1" != -- ]; do shift; done
case "$0" in *osascript) text=$2 ;; *) text=$3 ;; esac
printf '%s\n' "$text" >> "$root/posts"
`

// leadNotifyStubs puts leadNotifyStub in bin under both names, and gives the environment that lets a notification
// show. A Mac whose screen another user has shows none, so the test is skipped there.
func leadNotifyStubs(t *testing.T, bin string) []string {
	t.Helper()
	if runtime.GOOS == "darwin" {
		info, err := os.Stat("/dev/console")
		if err != nil || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
			t.Skip("another user owns this Mac's screen")
		}
	}
	for _, name := range []string{"osascript", "notify-send"} {
		writeExecutable(t, bin+"/"+name, leadNotifyStub)
	}
	return []string{"SWARM_NOTIFY=", "DISPLAY=:0"}
}

// leadNotifyFix is waitsReadyTestFix's project inside herdr, where a notification can show. Its git and its herdr log
// each call to the files git-calls and herdr-calls. Its gh logs each check of its login to login-calls, apart from
// its other calls, and answers it with the sh in the file gh.login, or as it does offline with none.
func leadNotifyFix(t *testing.T) *movedMergeGatesFix {
	t.Helper()
	f := waitsReadyTestFix(t)
	f.extra = append(f.extra, append(leadNotifyStubs(t, f.bin), leadWaitHerdrEnv+"=1")...)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, f.bin+"/git", "#!/bin/sh\necho \"$*\" >> '"+f.root+"/git-calls'\nexec '"+git+"' \"$@\"\n")
	if err := os.Rename(f.bin+"/gh", f.bin+"/gh-reads"); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, f.bin+"/gh", "#!/bin/bash\nif [ \"$*\" = '"+strings.Join(storyLoginsGh, " ")+"' ]; then\n  echo check >> '"+f.root+
		"/login-calls'\n  [ ! -e '"+f.root+"/gh.login' ] || . '"+f.root+"/gh.login'\n  exit 1\nfi\nexec '"+f.bin+"/gh-reads' \"$@\"\n")
	writeExecutable(t, f.bin+"/herdr", "#!/bin/sh\necho \"$*\" >> '"+f.root+"/herdr-calls'\n"+
		"[ \"$1 $2\" != 'agent list' ] || cat '"+f.root+"/agents' 2>/dev/null || echo '{\"result\":{\"agents\":[]}}'\n")
	return f
}

// leadNotifyStep runs one step and gives what it posted, a line each. A step that fails or says anything fails the
// test.
func leadNotifyStep(f *movedMergeGatesFix) string {
	f.t.Helper()
	if code, out := f.run(leadNotifyFixture); code != 0 || out != "" {
		f.t.Errorf("the step exited %d and said %q; want 0 and nothing", code, out)
	}
	posts := f.read("posts")
	_ = os.Remove(f.root + "/posts")
	return posts
}

// leadNotifyWant fails the test unless the next step posts want, "" for no post, and makes graphql GraphQL calls.
func leadNotifyWant(f *movedMergeGatesFix, what, want string, graphql int) {
	f.t.Helper()
	if want != "" {
		want = "proj: " + want + "\n"
	}
	if got := leadNotifyStep(f); got != want {
		f.t.Errorf("%s: the step posted %q, want %q", what, got, want)
	}
	f.write("waits-calls", f.read("waits-calls")) // there, if gh got no call
	calls := f.read("waits-calls")
	if got, rest := waitsReadyTestCalls(f); got != graphql || graphql == 0 && rest != 0 {
		f.t.Errorf("%s: the step made %d GraphQL and %d REST calls, want %d, and no REST call with none:\n%s", what, got, rest, graphql, calls)
	}
}

// leadNotifyAge makes each row of notified.tsv by older, as if the steps before had run that long ago.
func leadNotifyAge(f *movedMergeGatesFix, by time.Duration) {
	f.t.Helper()
	const file = "proj/.swarm/notified.tsv"
	var b strings.Builder
	for l := range strings.Lines(f.read(file)) {
		c := strings.SplitN(strings.TrimSuffix(l, "\n"), "\t", 3)
		at, err := time.Parse(time.RFC3339Nano, c[1])
		if err != nil {
			f.t.Fatalf("%s: row %q has no time: %v", file, l, err)
		}
		c[1] = at.Add(-by).Format(time.RFC3339Nano)
		b.WriteString(strings.Join(c, "\t") + "\n")
	}
	f.write(file, b.String())
}

// leadNotifyMerge is the one item of slug's PR n.
func leadNotifyMerge(slug string, n int) string { return "merge " + slug + " " + waitsReadyTestURL(n) }

// Ten new PRs cost the calls docs/reference-lead.md states once, and one that is not ready costs its own again every
// 5 minutes. If a poll asked about a PR it has sent or held back just now, this goes red.
func TestNotifyReads(t *testing.T) {
	t.Parallel()
	docs, err := os.ReadFile("../../docs/reference-lead.md")
	if err != nil {
		t.Fatal(err)
	}
	stated := regexp.MustCompile(`A new PR costs ([0-9]+) GraphQL calls once, and one that is not ready ([0-9]+) more every 5 minutes: ([0-9]+) an hour, and ([0-9]+) with 10 such PRs\.
A row that has only a branch adds ([0-9]+) `).FindSubmatch(docs)
	if stated == nil {
		t.Fatal("docs/reference-lead.md does not state the reads")
	}
	n := make([]int, len(stated))
	for i := range n[1:] {
		n[i+1], _ = strconv.Atoi(string(stated[i+1])) // the pattern takes digits alone
	}
	if want := []int{0, 3, 3, 36, 360, 1}; !slices.Equal(n, want) {
		t.Errorf("docs/reference-lead.md states %v, want %v", n[1:], want[1:])
	}
	f := leadNotifyFix(t)
	for i := range 10 {
		waitsReadyTestStory(f, fmt.Sprintf("s%02d", i), 20+i)
	}
	leadNotifyWant(f, "ten new PRs", "10 new: 10 merge. See swarm.sh waits", 30)
	leadNotifyWant(f, "nothing new", "", 0)
	waitsReadyTestStory(f, "late", 40)
	f.write("threads.40", waitsReadyTestThreads("", true))
	leadNotifyWant(f, "one that is not ready", "", 3)
	leadNotifyWant(f, "the next poll", "", 0)
	leadNotifyAge(f, 5*time.Minute)
	leadNotifyWant(f, "5 minutes on", "", 3)
	f.write("threads.40", waitsReadyTestThreads("", false))
	leadNotifyWant(f, "its thread closed just now", "", 0)
	leadNotifyAge(f, 5*time.Minute)
	leadNotifyWant(f, "5 minutes after that", leadNotifyMerge("late", 40), 3)
	leadNotifyAge(f, 5*time.Minute)
	leadNotifyWant(f, "once sent", "", 0)
}

// A PR that merged is not sent, one whose check could not run is sent as not checked, and a kept PR, which nothing has
// reviewed, is not asked about. If the step sent without the check, or took a failed read as an answer, this goes red.
func TestNotifyUnchecked(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	waitsReadyTestStory(f, "gone", 7)
	f.set("state.7", "MERGED")
	leadNotifyWant(f, "a merged PR", "", 1)
	waitsReadyTestStory(f, "unread", 8)
	f.write("threads.8", "no answer")
	leadNotifyWant(f, "threads that cannot be read", leadNotifyMerge("unread", 8)+" (not checked)", 3)
	waitsReadyTestStory(f, "both", 9)
	f.write("threads.9", "no answer")
	f.write("proj/.swarm/reviews/both.md", "")
	leadNotifyWant(f, "a failed read beside a reason", "", 3)
	f.story("kept", "status: review", "kind: code", "prs: "+waitsReadyTestURL(10), "kept: 2026-12-31")
	_ = os.Remove(f.root + "/waits-calls")
	if got := leadNotifyStep(f); got != "proj: kept PR kept "+waitsReadyTestURL(10)+"\n" {
		t.Errorf("a kept PR: the step posted %q", got)
	}
	if calls := f.read("waits-calls"); calls != "" {
		t.Errorf("a kept PR: the step asked gh\n%s", calls)
	}
}

// A check that hangs is cut at the step's bound, and its PR sent as not checked, with a word of the cut. If the reads had
// no deadline, or the cut PR were held back as not ready, this goes red.
func TestNotifyCut(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	waitsReadyTestStory(f, "s1", 7)
	f.write("threads.7.hang", "")
	began := time.Now()
	code, out := f.run(leadNotifyFixture, "6s")
	if took := time.Since(began); took > 25*time.Second { // under a thread read's own bound
		t.Errorf("the step took %v, want it cut at 6 s", took)
	}
	if code != 1 || !strings.Contains(out, "the notification's reads were cut at 6s") {
		t.Errorf("the step exited %d and said %q; want a word of the cut", code, out)
	}
	if got, want := f.read("posts"), "proj: "+leadNotifyMerge("s1", 7)+" (not checked)\n"; got != want {
		t.Errorf("the step posted %q, want %q", got, want)
	}
}

// A PR is new again at each head its review passes or merge holds it at, and a story's second PR has none, as its
// review's file may be of the first. If the head were left out of the key, or a second PR took the first's, a push
// would be told never or twice: this goes red.
func TestNotifyHead(t *testing.T) {
	t.Parallel()
	later := strings.Repeat("3", 40)
	f := leadNotifyFix(t)
	waitsReadyTestStory(f, "s1", 7)
	leadNotifyWant(f, "a reviewed PR", leadNotifyMerge("s1", 7), 3)
	f.set("head.7", later, later+".checks", movedMergeGatesGreen, "workflows."+later, "[]")
	f.write("threads.7", strings.ReplaceAll(waitsReadyTestThreads("", false), movedMergeGatesHead, later))
	leadNotifyWant(f, "a push with no review", "", 0)
	f.write("proj/.swarm/reviews/s1.md", "head: "+later+"\n\n## Findings\n\nnone\n")
	leadNotifyWant(f, "its review passed", leadNotifyMerge("s1", 7), 3)
	f.write("proj/.swarm/board-state/stories/s1", "protected: "+waitsReadyTestURL(7)+" "+movedMergeGatesHead+" 1 .github/x\n")
	leadNotifyWant(f, "a hold at another head", leadNotifyMerge("s1", 7), 3)
	_ = os.Remove(f.proj + "/.swarm/board-state/stories/s1")
	leadNotifyWant(f, "the hold gone", leadNotifyMerge("s1", 7), 3)
	waitsReadyTestStory(f, "s2", 8, 9)
	leadNotifyWant(f, "a story of two PRs", "2 new: 2 merge. See swarm.sh waits", 6)
	if rows := f.read("proj/.swarm/notified.tsv"); !strings.Contains(rows, waitsReadyTestURL(8)+"\t\n") || !strings.Contains(rows, waitsReadyTestURL(9)+"\t\n") {
		t.Errorf("notified.tsv is\n%s\nwant no head for s2's PRs", rows)
	}
}

// leadNotifyBoardPR gives the project a board PR open on branch board/x, which only its branch names.
func leadNotifyBoardPR(f *movedMergeGatesFix) { f.t.Helper(); leadNotifyPR(f, "board/x") }

// leadNotifyPR gives the project a PR open on branch, whose worktree is wt.
func leadNotifyPR(f *movedMergeGatesFix, branch string) {
	f.t.Helper()
	f.git(f.proj, "remote", "set-url", "origin", "https://github.com/o/r")
	f.git(f.proj, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start")
	f.git(f.proj, "worktree", "add", "-q", "-b", branch, f.root+"/wt")
	f.git(f.proj, "update-ref", "refs/remotes/origin/"+branch, "HEAD")
}

// Two repos' PRs of one number cost a later poll no call. If the board's read asked gh whether the two names are one
// repo, each poll would: this goes red.
func TestNotifyTwoRepos(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	f.git(f.proj, "remote", "set-url", "origin", "https://github.com/o/r")
	waitsReadyTestStory(f, "s1", 7)
	f.story("s2", "status: review", "kind: code", "prs: https://github.com/o/x/pull/7")
	if got := leadNotifyStep(f); !strings.HasPrefix(got, "proj: 2 new: 2 merge.") {
		t.Errorf("the first step posted %q, want both PRs", got)
	}
	_ = os.Remove(f.root + "/waits-calls")
	leadNotifyWant(f, "the next poll", "", 0)
}

// A board PR, known by its branch, is checked and sent once, with one gh pr view more to find it. A step that cannot
// list the branches drops no record. If its link were the search of a repo that could not be named, or a failed read
// were an empty list, the PR would be sent again: this goes red.
func TestNotifyBranch(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	leadNotifyBoardPR(f)
	f.write("branch.o_r", `{"url":"`+waitsReadyTestURL(7)+`","headRefName":"board/x"}`)
	leadNotifyWant(f, "a board PR", "board PR x board/x", 4)
	leadNotifyWant(f, "the next poll", "", 0)
	git := f.read("bin/git")
	writeExecutable(t, f.bin+"/git", "#!/bin/sh\nexit 128\n")
	if code, out := f.run(leadNotifyFixture); code != 0 || f.read("posts") != "" {
		t.Errorf("with git failing the step exited %d, said %q and posted %q; want no post", code, out, f.read("posts"))
	}
	writeExecutable(t, f.bin+"/git", git)
	leadNotifyWant(f, "git back", "", 0)
}

// A PR merge held for the user, and a release an HLD's grant may make the swarm's, are told from git's history only when
// they are about to be sent: the next poll runs no git log. If the board PRs' rows read it, as waits' do, this goes red.
func TestNotifyReadsNoHistory(t *testing.T) {
	t.Parallel()
	const human, held = "merge = human\nbase_branches = main\n", "2026-12-31T11:00:00Z\tmerge\t%s\tw:p\theld: changes .github/x\n"
	for _, c := range []struct{ name, config, branch, log, want string }{
		{"a held board PR", "merge = agent\n", "board/x", held, waitsReadyTestURL(7)},
		{"a release a grant may cover", human, "release/v1.0.1", "", "release/v1.0.1"},
		{"a release its grant covers, the swarm's", human, "release/v1.0.1", "", ""},
		{"a held release", human, "release/v1.0.1", held, waitsReadyTestURL(7)}, // once, not by its branch too
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := leadNotifyFix(t)
			f.write("proj/.claude/swarm/config", c.config)
			f.write("proj/docs/hld/h.md", "---\nstatus: agreed\ngrants: [release]\n---\n\n# h\n\n## Epics\n\n- [e](../epics/e.md)\n")
			f.write("proj/docs/epics/e.md", "---\nstatus: active\nhld: h\n---\n\n# e\n")
			f.story("merged", "status: ready", "kind: code", "epic: e")
			f.write("proj/.claude-plugin/plugin.json", `{"name":"p","version":"1.0.0"}`)
			f.git(f.proj, "add", "-A")
			leadNotifyPR(f, c.branch)
			f.git(f.proj, "tag", "v1.0.0")
			f.git(f.proj, "rm", "-q", "docs/stories/merged.md")
			if c.want == "" { // a story under the grant has merged since the tag
				f.git(f.proj, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "Build merged (#2)")
			}
			f.git(f.proj, "update-ref", "refs/remotes/origin/main", "HEAD")
			f.git(f.proj, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
			f.write("branch.o_r", `{"url":"`+waitsReadyTestURL(7)+`","headRefName":"`+c.branch+`"}`)
			f.write("proj/.swarm/events.tsv", strings.ReplaceAll(c.log, "%s", waitsReadyTestURL(7)))
			history := func() bool {
				calls := f.read("git-calls")
				_ = os.Remove(f.root + "/git-calls")
				return regexp.MustCompile(`(?m)(^| )(log|rev-list)( |$)`).MatchString(calls)
			}
			_ = history()
			if _, rows := f.run("waits"); strings.Contains(rows, "board PR open: ") == (c.want == "") || !history() {
				t.Fatalf("waits printed\n%s\nwant the PR only where it is the user's, told by a git log", rows)
			}
			_ = os.Remove(f.root + "/waits-calls")
			_ = leadNotifyStep(f)
			sent := []string{}
			for l := range strings.Lines(f.read("proj/.swarm/notified.tsv")) {
				if r := strings.Split(l, "\t"); r[0] == "sent" && r[2] == "board PR" {
					sent = append(sent, r[4])
				}
			}
			if !slices.Equal(sent, strings.Fields(c.want)) {
				t.Errorf("the first step sent board PRs %q, want %s", sent, c.want)
			}
			_, _ = os.Remove(f.root+"/waits-calls"), history()
			leadNotifyWant(f, "the next poll", "", 0)
			if history() {
				t.Error("the next poll read git's history")
			}
		})
	}
}

// What is no PR is sent with the others, at most once in notify_minutes. If the step did not read the setting, or a
// board item had no row, this goes red.
func TestNotifyGrouped(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	f.write("proj/.claude/swarm/config", "merge = human\nnotify_minutes = 10\n")
	f.story("l1", "status: ready", "kind: lead")
	leadNotifyWant(f, "a lead story", "ready story l1 docs/stories/l1.md", 0)
	f.story("l2", "status: ready", "kind: lead")
	leadNotifyWant(f, "another", "", 0)
	leadNotifyAge(f, 9*time.Minute)
	leadNotifyWant(f, "9 minutes on", "", 0)
	leadNotifyAge(f, time.Minute)
	leadNotifyWant(f, "10 minutes on", "ready story l2 docs/stories/l2.md", 0)
}

// Where no notification may show, no stub starts, no gh is asked and no file is made; the same step without the
// setting posts once. If the step did not pass the reason on, or did not read quiet_hours, this goes red.
func TestNotifyHidden(t *testing.T) {
	t.Parallel()
	for name, hide := range map[string]func(f *movedMergeGatesFix){
		"SWARM_NOTIFY=off": func(f *movedMergeGatesFix) { f.extra = append(f.extra, "SWARM_NOTIFY=off") },
		"quiet hours": func(f *movedMergeGatesFix) {
			now := time.Now()
			f.write("proj/.claude/swarm/config", "merge = human\nquiet_hours = "+now.Add(-time.Hour).Format("15:04")+"-"+now.Add(time.Hour).Format("15:04")+"\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := leadNotifyFix(t)
			waitsReadyTestStory(f, "s1", 7)
			shown := slices.Clone(f.extra)
			hide(f)
			leadNotifyWant(f, "hidden", "", 0)
			if _, err := os.Stat(f.proj + "/.swarm/notified.tsv"); !os.IsNotExist(err) {
				t.Errorf("notified.tsv is there (%v)", err)
			}
			f.extra = shown
			f.write("proj/.claude/swarm/config", "merge = human\n")
			leadNotifyWant(f, "shown", leadNotifyMerge("s1", 7), 3)
		})
	}
}

// A poll with nothing new starts no claude and no git log, and reads herdr's list once, the poll's own. If the step
// took waitsRows whole, whose ages and logins those give, this goes red.
func TestNotifyNothingNewIsCheap(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	waitsReadyTestStory(f, "s1", 7)
	f.story("l1", "status: ready", "kind: lead")
	f.git(f.proj, "add", "-A")
	f.git(f.proj, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "the board")
	leadNotifyWant(f, "two new", "2 new: 1 ready story, 1 merge. See swarm.sh waits", 3)
	for _, file := range []string{"git-calls", "herdr-calls", "claude.log"} {
		_ = os.Remove(f.root + "/" + file)
	}
	leadNotifyWant(f, "nothing new", "", 0)
	if calls := f.read("herdr-calls"); calls != "agent list\n" {
		t.Errorf("herdr was called with\n%s\nwant its list once", calls)
	}
	if calls := f.read("claude.log"); calls != "" {
		t.Errorf("claude was called with\n%s", calls)
	}
	if calls := f.read("git-calls"); regexp.MustCompile(`(?m)(^| )log( |$)`).MatchString(calls) {
		t.Errorf("git was called with\n%s\nwant no git log", calls)
	}
}

// A stuck file that cannot be read for one poll, or a herdr that gives no list, sends the question once in all. If the
// failed read were taken as no question, its record would go and the next poll would send it again: this goes red.
func TestNotifyUnreadStuck(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	const agents = `{"result":{"agents":[{"name":"b1","agent_status":"blocked","pane_id":"w:p1"}]}}`
	f.write("agents", agents)
	f.write("proj/.swarm/state/tab", "w:p1 b1\n")
	stuck := f.proj + "/.swarm/lead/stuck"
	f.write("proj/.swarm/lead/stuck", "b1\tw:p1\tblocked:-\tprompt\t1\t1767225600\n")
	leadNotifyWant(f, "a question", "question b1 w:p1", 0)
	if err := os.Rename(stuck, stuck+".was"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(stuck, 0o755); err != nil { // a read of it fails, for root too
		t.Fatal(err)
	}
	if code, out := f.run(leadNotifyFixture); code != 0 || !strings.Contains(out, "stuck") || f.read("posts") != "" {
		t.Errorf("with no stuck file to read the step exited %d, said %q and posted %q; want 0, a warning and no post", code, out, f.read("posts"))
	}
	if err := os.Remove(stuck); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(stuck+".was", stuck); err != nil {
		t.Fatal(err)
	}
	leadNotifyWant(f, "the file back", "", 0)
	f.write("agents", "")
	_, _ = f.run(leadNotifyFixture)
	f.write("agents", agents)
	leadNotifyWant(f, "herdr's list back", "", 0)
	f.write("proj/.swarm/lead/stuck", "")
	leadNotifyWant(f, "the question answered", "", 0)
	f.write("proj/.swarm/lead/stuck", "b1\tw:p1\tblocked:-\tprompt\t1\t1767225660\n")
	leadNotifyWant(f, "its next question", "question b1 w:p1", 0)
}

// A login that stopped a build is sent at once and once for each line of .swarm/logins: its refusal tried again adds no
// line, and the line of its next expiry is a new wait even when no poll ran between the two. If its key had no time,
// this goes red.
func TestNotifyLoginFile(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	f.write("proj/.swarm/logins", "gh\t2026-12-31T10:00:00Z\n")
	leadNotifyWant(f, "a refused build", "login gh exit: gh auth login", 0)
	leadNotifyWant(f, "the next poll", "", 0)
	f.write("proj/.swarm/logins", "gh\t2026-12-31T12:00:00Z\n")
	leadNotifyWant(f, "expired again", "login gh exit: gh auth login", 0)
	leadNotifyWant(f, "the poll after", "", 0)
	if calls := f.read("claude.log"); calls != "" {
		t.Errorf("claude was called with\n%s", calls)
	}
}

// A poll checks a standing row's login again at most once a minute, however often polls come, so 60 times an hour. The
// first check that passes takes the row out, and a later refusal is a new wait. With no row no poll checks. If each
// poll checked, or none did, this goes red.
func TestNotifyLoginChecks(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	const stamp = "proj/.swarm/logins.checked"
	checks := func(what string, want int) {
		t.Helper()
		if got := strings.Count(f.read("login-calls"), "check\n"); got != want {
			t.Errorf("%s: gh's login was checked %d times in all, want %d", what, got, want)
		}
	}
	age := func(by time.Duration) {
		t.Helper()
		at, err := time.Parse(time.RFC3339Nano, f.read(stamp))
		if err != nil {
			t.Fatal(err)
		}
		f.write(stamp, at.Add(-by).Format(time.RFC3339Nano))
	}
	leadNotifyWant(f, "no row", "", 0)
	checks("no row", 0)
	f.write("gh.login", storyLoginsGhBad)
	f.write("proj/.swarm/logins", "gh\t2026-12-31T10:00:00Z\n")
	leadNotifyWant(f, "a refused build", "login gh exit: gh auth login", 0)
	for range 3 {
		leadNotifyWant(f, "a poll in the same minute", "", 0)
	}
	checks("four polls in a minute", 1)
	age(leadNotifyLoginsEvery)
	leadNotifyWant(f, "a minute on", "", 0)
	leadNotifyWant(f, "the poll after", "", 0)
	checks("a minute on", 2)
	f.write("gh.login", storyLoginsGhFine)
	leadNotifyWant(f, "logged in, in the same minute", "", 0)
	checks("logged in, in the same minute", 2)
	age(leadNotifyLoginsEvery)
	if code, out := f.run(leadNotifyFixture); code != 0 || out != "swarm: the gh login works again, so it is off the list\n" || f.read("posts") != "" {
		t.Errorf("once logged in the step exited %d, said %q and posted %q", code, out, f.read("posts"))
	}
	if got := f.read("proj/.swarm/logins"); got != "" {
		t.Errorf(".swarm/logins holds %q, want nothing", got)
	}
	age(leadNotifyLoginsEvery)
	leadNotifyWant(f, "no row left", "", 0)
	checks("no row left", 3)
	f.write("proj/.swarm/logins", "gh\t2026-12-31T12:00:00Z\n")
	f.write(stamp, clock.Real().Add(time.Hour).Format(time.RFC3339Nano)) // a clock that was set back
	f.write("gh.login", storyLoginsGhBad)
	leadNotifyWant(f, "expired again", "login gh exit: gh auth login", 0)
	checks("expired again", 4)
}

// Logins that one of their two sources could not give for a poll keep their record, and the other source's are still
// sent. If a file that cannot be read were taken as empty, or herdr's list as the only source, a login would be sent
// twice or not at all: this goes red.
func TestNotifyLoginFileUnread(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	const line = "gh\t2026-12-31T10:00:00Z\n"
	f.write("proj/.swarm/logins", line)
	leadNotifyWant(f, "a refused build", "login gh exit: gh auth login", 0)
	f.write("proj/.swarm/logins", "gh\n")
	if code, out := f.run(leadNotifyFixture); code != 0 || !strings.Contains(out, "wait --lead: .swarm/logins cannot be read: ") || f.read("posts") != "" {
		t.Errorf("with a file it cannot read the step exited %d, said %q and posted %q; want 0, a warning and no post", code, out, f.read("posts"))
	}
	f.write("proj/.swarm/logins", line)
	leadNotifyWant(f, "the file back", "", 0)
	writeExecutable(t, f.bin+"/herdr", "#!/bin/sh\nexit 1\n")
	leadNotifyWant(f, "herdr gives no list", "", 0)
	f.write("proj/.swarm/logins", line+"Claude\t2026-12-31T11:00:00Z\n")
	leadNotifyWant(f, "a new line with no list", "login Claude exit: /login", 0)
}

// Each kind of next's has its source, so a record of it goes once its item has. If a new kind were left out of
// leadNotifyBoardKinds, its record would stay for ever: this goes red.
func TestNotifyBoardKinds(t *testing.T) {
	src, err := os.ReadFile("../../internal/next/waititem.go")
	if err != nil {
		t.Fatal(err)
	}
	var want []next.WaitKind
	for _, m := range regexp.MustCompile(`WaitKind += "([^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		want = append(want, next.WaitKind(m[1]))
	}
	if len(want) == 0 || !slices.Equal(leadNotifyBoardKinds, want) {
		t.Errorf("leadNotifyBoardKinds is %q, want waititem.go's %q", leadNotifyBoardKinds, want)
	}
}

// A refused merge is sent once and at once, with no gh call, and not again when the builder merges the base in and a
// later review passes at the new head. If it waited until the PR is ready, this goes red.
func TestNotifyRefusedMerge(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	waitsReadyTestStory(f, "s1", 7)
	f.write("threads.7", waitsReadyTestThreads("", true)) // not ready
	f.write("proj/.swarm/reviews/s1.stop.md", "review-s1 stopped on x: denied\n"+next.WaitRefusedLine+" its words\n")
	leadNotifyWant(f, "a refused merge", "refused merge s1 "+waitsReadyTestURL(7), 0)
	f.write("proj/.swarm/reviews/s1.md", "head: "+strings.Repeat("3", 40)+"\n\n## Findings\n\nnone\n")
	leadNotifyWant(f, "at another head", "", 0)
}
