package main

// _outside-check (outside_check.go) as a process of its own, outside any herdr pane, over lead_notify_test.go's
// fixture. moved_outside_check_test.go holds the miss it is for.

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// The lead of the fixture, and its pane.
const (
	outsideCheckTestSession = "11111111-4444-5555-6666-777777777777"
	outsideCheckTestPane    = "w:p9"
)

// outsideCheckTestGone is what a run posts of a lead that is gone, alone.
const outsideCheckTestGone = "proj: the lead's session has ended: open it again and run /swarm-dev:swarm\n"

// outsideCheckTestFix is leadNotifyFix's project outside any pane, named in SWARM_PROJECT, as the job has it. herdr
// lists its panes too, and the workflow-file cache is on, as it is for a user.
func outsideCheckTestFix(t *testing.T) *movedMergeGatesFix {
	t.Helper()
	f := leadNotifyFix(t)
	f.extra = append(f.extra, leadWaitHerdrEnv+"=", "SWARM_PROJECT="+f.proj, mainWorkflowCacheVar+"="+f.root+"/workflows")
	f.set("workflows", movedMergeGatesListing("ci"))
	herdr := f.read("bin/herdr")
	writeExecutable(t, f.bin+"/herdr", herdr+"[ \"$1 $2\" != 'pane list' ] || cat '"+f.root+"/panes' 2>/dev/null || echo '{\"result\":{\"panes\":[]}}'\n")
	return f
}

// outsideCheckTestProc starts a process that sleeps, whose command line starts with name, and gives its pid. It ends
// with the test, or when end is called.
func outsideCheckTestProc(t *testing.T, name string) (pid int, end func()) {
	t.Helper()
	cmd := exec.Command("sleep", "600")
	cmd.Args[0] = name
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := false
	end = func() {
		if !ended {
			ended = true
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}
	t.Cleanup(end)
	return cmd.Process.Pid, end
}

// outsideCheckTestLead gives the project a lead whose process runs, in a pane herdr lists, and gives its end.
func outsideCheckTestLead(f *movedMergeGatesFix) (end func()) {
	f.t.Helper()
	pid, end := outsideCheckTestProc(f.t, "claude")
	ps, err := herdr.Runner{}.Processes(leadfile.PsColumns, time.Minute)
	if err != nil {
		f.t.Fatal(err)
	}
	start, ok := leadfile.StartOf(ps, pid)
	if !ok {
		f.t.Fatalf("ps lists no start for %d", pid)
	}
	f.write("proj/.swarm/lead/leads.tsv", leadfile.Row{Kind: leadfile.KindClaim, Session: outsideCheckTestSession, Pid: pid, Start: start, At: time.Date(2026, 12, 31, 13, 50, 0, 0, time.UTC)}.Line()+"\n")
	f.write("agents", `{"result":{"agents":[{"name":"lead","agent_status":"idle","pane_id":"`+outsideCheckTestPane+`","agent_session":{"value":"`+outsideCheckTestSession+`"}}]}}`)
	return end
}

// outsideCheckTestPolled makes wait --lead's last poll ago old.
func outsideCheckTestPolled(f *movedMergeGatesFix, ago time.Duration) {
	f.t.Helper()
	f.write("proj/.swarm/lead/seen", "")
	at := time.Now().Add(-ago)
	if err := os.Chtimes(f.proj+"/.swarm/lead/seen", at, at); err != nil {
		f.t.Fatal(err)
	}
}

// outsideCheckTestWatcher gives the project a wait --lead that runs and has just polled.
func outsideCheckTestWatcher(f *movedMergeGatesFix) {
	f.t.Helper()
	pid, _ := outsideCheckTestProc(f.t, "swarm.sh wait --lead")
	f.write("proj/.swarm/lead/pid", strconv.Itoa(pid)+"\n")
	outsideCheckTestPolled(f, 0)
}

// outsideCheckTestRun is one run, which must exit 0 and say nothing. It gives what the run posted, a line each.
func outsideCheckTestRun(f *movedMergeGatesFix) string {
	f.t.Helper()
	if code, out := f.run(outsideCheckEntry); code != 0 || out != "" {
		f.t.Errorf("the run exited %d and said %q; want 0 and nothing", code, out)
	}
	posts := f.read("posts")
	_ = os.Remove(f.root + "/posts")
	return posts
}

// outsideCheckTestCalls is how many GraphQL and REST calls gh got since the last ask.
func outsideCheckTestCalls(f *movedMergeGatesFix) (graphql, rest int) {
	f.t.Helper()
	f.write("waits-calls", f.read("waits-calls")) // there, if gh got no call
	return waitsReadyTestCalls(f)
}

// outsideCheckTestTree is every file and folder under dir: its mode, its size, its time and what it holds.
func outsideCheckTestTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		text := ""
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			text = string(b)
		}
		got[p] = fmt.Sprint(info.Mode(), info.Size(), info.ModTime(), text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// outsideCheckTestStated is the numbers docs/reference-lead.md gives for the check's reads.
func outsideCheckTestStated(t *testing.T) []int {
	t.Helper()
	docs, err := os.ReadFile("../../docs/reference-lead.md")
	if err != nil {
		t.Fatal(err)
	}
	stated := regexp.MustCompile(`With none running, each new PR costs ([0-9]+) GraphQL calls once, and each one that is not ready up to ([0-9]+) in each run: ([0-9]+) an hour, and ([0-9]+) with 10 such PRs\.
Each check of a PR on a green head adds ([0-9]+) REST calls, and the first on a merge commit ([0-9]+) for the list of its workflow files and ([0-9]+) for each file\.
Each more page of review threads adds ([0-9]+) GraphQL call to a check, and a row that has only a branch ([0-9]+) ` + "`gh pr view`" + `\.
`).FindSubmatch(docs)
	if stated == nil {
		t.Fatal("docs/reference-lead.md does not state the check's reads")
	}
	var n []int
	for _, m := range stated[1:] {
		v, _ := strconv.Atoi(string(m)) // the pattern takes digits alone
		n = append(n, v)
	}
	return n
}

// An hour of runs, 5 minutes apart, asks GitHub what docs/reference-lead.md states: of a new PR once, of one that is
// not ready in each run, and nothing while a wait --lead runs, beside which a run sends the lead's item alone. If a run
// asked again about a PR it has sent, or asked or sent the list beside a wait --lead, this goes red.
func TestOutsideReads(t *testing.T) {
	t.Parallel()
	const runs, prs = 12, 10
	n := outsideCheckTestStated(t)
	if want := []int{3, 3, 36, 360, 3, 1, 1, 1, 1}; !slices.Equal(n, want) {
		t.Fatalf("docs/reference-lead.md states %v, want %v", n, want)
	}
	first := n[4] + n[5] + n[6] // a PR's REST calls in its first check, whose merge commit has one workflow file
	ten := func(open bool) func(f *movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) {
			for i := range prs {
				waitsReadyTestStory(f, fmt.Sprintf("s%02d", i), 20+i)
				f.write(fmt.Sprintf("threads.%d", 20+i), waitsReadyTestThreads("", open))
			}
		}
	}
	for _, c := range []struct {
		name                    string
		set                     func(f *movedMergeGatesFix)
		graphql, rest           int // in the first run
		laterGraphql, laterREST int // in all the others
		posted                  string
		later                   string // what the others post
	}{
		{name: "ten new ready PRs", set: ten(false), graphql: prs * n[0], rest: prs * first, posted: "proj: 10 new: 10 merge. See swarm.sh waits\n"},
		{name: "ten that are not ready", set: ten(true), graphql: prs * n[1], rest: prs * first,
			laterGraphql: n[3] - prs*n[1], laterREST: (runs - 1) * prs * n[4]},
		{name: "two pages of threads, the second with an open one", set: func(f *movedMergeGatesFix) {
			waitsReadyTestStory(f, "s1", 7)
			f.write("threads.7", waitsReadyTestThreads("p2", false))
			f.write("threads.7.p2", waitsReadyTestThreads("", true))
		}, graphql: n[1] + n[7], rest: first, laterGraphql: (runs - 1) * (n[1] + n[7]), laterREST: (runs - 1) * n[4]},
		{name: "a board branch with no PR", set: leadNotifyBoardPR, graphql: n[8], posted: "proj: board PR x board/x (not checked)\n"},
		{name: "a wait --lead that runs", set: func(f *movedMergeGatesFix) {
			ten(false)(f)
			outsideCheckTestLead(f)
			outsideCheckTestWatcher(f)
		}},
		{name: "a wait --lead that runs, and the lead gone", set: func(f *movedMergeGatesFix) {
			ten(false)(f)
			outsideCheckTestLead(f)()
			outsideCheckTestWatcher(f)
		}, later: outsideCheckTestGone},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := outsideCheckTestFix(t)
			c.set(f)
			posted := outsideCheckTestRun(f)
			graphql, rest := outsideCheckTestCalls(f)
			if graphql != c.graphql || rest != c.rest || posted != c.posted {
				t.Errorf("the first run made %d GraphQL and %d REST calls and posted %q; want %d, %d and %q", graphql, rest, posted, c.graphql, c.rest, c.posted)
			}
			later := ""
			for range runs - 1 {
				if rows := f.read("proj/.swarm/notified.tsv"); rows != "" && !strings.Contains(rows, "lead-gone:") { // whose time is part of a stop's key
					leadNotifyAge(f, 5*time.Minute)
				}
				later += outsideCheckTestRun(f)
			}
			if later != c.later {
				t.Errorf("the later runs posted %q, want %q", later, c.later)
			}
			if graphql, rest := outsideCheckTestCalls(f); graphql != c.laterGraphql || rest != c.laterREST {
				t.Errorf("the other %d runs made %d GraphQL and %d REST calls; want %d and %d", runs-1, graphql, rest, c.laterGraphql, c.laterREST)
			}
		})
	}
}

// With the lead alive and a wait --lead running, a run starts no program but ps and changes nothing in the project,
// whatever waits. If it made the list before it looked for the wait --lead, this goes red.
func TestOutsideCheckBesideAWatcher(t *testing.T) {
	t.Parallel()
	f := outsideCheckTestFix(t)
	outsideCheckTestLead(f)
	outsideCheckTestWatcher(f)
	waitsReadyTestStory(f, "s1", 7)
	f.story("l1", "status: ready", "kind: lead")
	_ = os.Remove(f.root + "/git-calls") // the fixture's own
	was := outsideCheckTestTree(t, f.proj)
	if got := outsideCheckTestRun(f); got != "" {
		t.Errorf("the run posted %q, want nothing", got)
	}
	for _, log := range []string{"waits-calls", "git-calls", "herdr-calls", "claude.log"} {
		if calls := f.read(log); calls != "" {
			t.Errorf("%s holds\n%s\nwant no call", log, calls)
		}
	}
	if is := outsideCheckTestTree(t, f.proj); !maps.Equal(is, was) {
		t.Errorf("the project is\n%v\nwant it as it was\n%v", is, was)
	}
}

// A run that posts adds one outside-check line that says what it named, and one that posts nothing adds none. If
// bin/readonly had no _outside-check, each run would log a line of its own: this goes red.
func TestOutsideCheckEvent(t *testing.T) {
	t.Parallel()
	f := outsideCheckTestFix(t)
	waitsReadyTestStory(f, "s1", 7)
	f.story("l1", "status: ready", "kind: lead")
	run := func(what, posted, events string) {
		t.Helper()
		if got := outsideCheckTestRun(f); got != posted {
			t.Errorf("%s: the run posted %q, want %q", what, got, posted)
		}
		if got := f.events(); got != events {
			t.Errorf("%s: events.tsv holds %q, want %q", what, got, events)
		}
	}
	run("two new", "proj: 2 new: 1 ready story, 1 merge. See swarm.sh waits\n", "outside-check - ok (waits 2)")
	run("nothing new", "", "outside-check - ok (waits 2)")
	outsideCheckTestLead(f)
	outsideCheckTestPolled(f, 20*time.Minute)
	waitsReadyTestStory(f, "s2", 8)
	run("a quiet lead and a new PR", "proj: the lead has been quiet for 20 min: in its session, run swarm.sh wait --lead. 3 waiting on you, 1 new: 1 merge. See swarm.sh waits\n",
		"outside-check - ok (waits 2)|outside-check - ok (lead-quiet 1, waits 1)")
}

// outsideCheckTestStops gives the project agent a1, stopped on an expired login, and b1, on a question the last wait
// --lead recorded.
func outsideCheckTestStops(f *movedMergeGatesFix) {
	f.t.Helper()
	expired, err := os.ReadFile("../../tests/fixtures/login-expired.jsonl")
	if err != nil {
		f.t.Fatal(err)
	}
	f.write("claude/projects/p/"+statusWaitsSession+".jsonl", string(expired))
	writeExecutable(f.t, f.bin+"/claude", "#!/bin/sh\necho '[{\"sessionId\":\""+statusWaitsSession+"\",\"status\":\"idle\"}]'\n")
	f.write("proj/.swarm/agents.tsv", "2026-12-01\tconduct\ta1\tclaude\topus\thigh\t"+statusWaitsSession+"\n")
	f.write("agents", `{"result":{"agents":[{"name":"a1","agent_status":"idle","pane_id":"w:p1"},{"name":"b1","agent_status":"blocked","pane_id":"w:p2"}]}}`)
	f.write("panes", `{"result":{"panes":[{"pane_id":"w:p1"},{"pane_id":"w:p2"}]}}`)
	f.write("proj/.swarm/state/tab", "w:p1 a1\nw:p2 b1\n")
	f.write("proj/.swarm/lead/stuck", "b1\tw:p2\tblocked:-\tprompt\t1\t1767225600\n")
}

// With no wait --lead, an expired login and a question its last poll recorded are both sent, once. A record, a herdr or
// a claude that cannot be read for one run keeps what was sent of it. If a run sent neither kind, or took a failed read
// as no question or no login, this goes red.
func TestOutsideCheckStops(t *testing.T) {
	t.Parallel()
	f := outsideCheckTestFix(t)
	outsideCheckTestStops(f)
	const posted = "proj: 2 new: 1 question, 1 login. Questions: b1 in pane w:p2. See swarm.sh waits\n"
	if got := outsideCheckTestRun(f); got != posted {
		t.Errorf("the run posted %q, want %q", got, posted)
	}
	rows := func() (out []string) {
		for l := range strings.Lines(f.read("proj/.swarm/notified.tsv")) {
			if c := strings.Split(l, "\t"); c[0] == "sent" {
				out = append(out, c[2]+" "+c[3]+" "+c[4])
			}
		}
		slices.Sort(out)
		return out
	}
	want := []string{"login a1 w:p1", "question b1 w:p2"}
	if got := rows(); !slices.Equal(got, want) {
		t.Fatalf("notified.tsv has sent %q, want %q", got, want)
	}
	stuck := f.proj + "/.swarm/lead/stuck"
	herdr, claude := f.read("bin/herdr"), f.read("bin/claude")
	for _, c := range []struct {
		name        string
		spoil, mend func()
		said        string
	}{
		{"the record is a folder", func() {
			if err := os.Rename(stuck, stuck+".was"); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(stuck, 0o755); err != nil { // a read of it fails, for root too
				t.Fatal(err)
			}
		}, func() {
			if err := os.Remove(stuck); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(stuck+".was", stuck); err != nil {
				t.Fatal(err)
			}
		}, outsideCheckEntry + ": questionwaits: "},
		{"herdr fails", func() { writeExecutable(t, f.bin+"/herdr", "#!/bin/sh\nexit 1\n") },
			func() { writeExecutable(t, f.bin+"/herdr", herdr) }, ""},
		{"claude fails", func() { writeExecutable(t, f.bin+"/claude", "#!/bin/sh\nexit 1\n") },
			func() { writeExecutable(t, f.bin+"/claude", claude) }, ""},
	} {
		c.spoil()
		code, out := f.run(outsideCheckEntry)
		if got := rows(); code != 0 || !strings.Contains(out, c.said) || f.read("posts") != "" || !slices.Equal(got, want) {
			t.Errorf("%s: the run exited %d, said %q, posted %q and left %q; want 0, %q, no post and %q", c.name, code, out, f.read("posts"), got, c.said, want)
		}
		c.mend()
		if got := outsideCheckTestRun(f); got != "" {
			t.Errorf("once %s no more, the run posted %q, want nothing", c.name, got)
		}
	}
	f.write("proj/.swarm/lead/stuck", "")
	writeExecutable(t, f.bin+"/claude", "#!/bin/sh\necho '[]'\n")
	f.write("claude/projects/p/"+statusWaitsSession+".jsonl", statusWaitsAnswered)
	if got := outsideCheckTestRun(f); got != "" || rows() != nil {
		t.Errorf("with both answered the run posted %q and left %q, want nothing", got, rows())
	}
}

// A login that stopped a build is sent once whichever sender finds it, and a run that cannot read .swarm/logins keeps
// its record. It runs no check of the login, since the scheduler's environment is no builder's. If the check left the
// file out, it would drop the record of a login that a poll has sent, or send none itself: this goes red.
func TestOutsideCheckLoginFile(t *testing.T) {
	t.Parallel()
	f := outsideCheckTestFix(t)
	writeExecutable(t, f.bin+"/claude", "#!/bin/sh\necho '[]'\n") // the agents' logins are read, so only the file's can be missing
	const line, sent = "gh\t2026-12-31T10:00:00Z\n", "proj: login gh exit: gh auth login\n"
	f.write("proj/.swarm/logins", line)
	if got := leadNotifyStep(f); got != sent {
		t.Fatalf("the poll posted %q, want %q", got, sent)
	}
	if got := outsideCheckTestRun(f) + leadNotifyStep(f); got != "" {
		t.Errorf("after a poll sent it, the check and the next poll posted %q, want nothing", got)
	}
	f.write("proj/.swarm/logins", "gh\n")
	if code, out := f.run(outsideCheckEntry); code != 0 || !strings.Contains(out, outsideCheckEntry+": .swarm/logins cannot be read: ") || f.read("posts") != "" {
		t.Errorf("with a file it cannot read the run exited %d, said %q and posted %q; want 0, a warning and no post", code, out, f.read("posts"))
	}
	f.write("proj/.swarm/logins", line)
	if got := outsideCheckTestRun(f); got != "" {
		t.Errorf("with the file back the run posted %q, want nothing", got)
	}
	f.write("proj/.swarm/logins", "gh\t2026-12-31T12:00:00Z\n")
	if got := outsideCheckTestRun(f); got != sent {
		t.Errorf("for the next expiry the run posted %q, want %q", got, sent)
	}
	if got := leadNotifyStep(f) + outsideCheckTestRun(f); got != "" {
		t.Errorf("after the check sent it, a poll and the next check posted %q, want nothing", got)
	}
	if got := f.read("login-calls"); got != "check\n" {
		t.Errorf("gh's login was checked with\n%s\nwant the first poll's check alone", got)
	}
}

// A machine with no herdr server has no agent at work, so a lead that is gone with nothing waiting is nothing to tell.
// A herdr that fails otherwise may hold one, so it is told. If no server were a failed read, or any failure were no
// server, this goes red.
func TestOutsideCheckNoServer(t *testing.T) {
	t.Parallel()
	f := outsideCheckTestFix(t)
	outsideCheckTestLead(f)()
	for _, c := range []struct{ name, herdr, want string }{
		{"no server", `echo '{"error":{"code":"server_not_running"}}' >&2; exit 1`, ""},
		{"another failure", "exit 1", outsideCheckTestGone},
	} {
		_ = os.Remove(f.proj + "/.swarm/notified.tsv")
		writeExecutable(t, f.bin+"/herdr", "#!/bin/sh\n"+c.herdr+"\n")
		if got := outsideCheckTestRun(f); got != "" {
			t.Errorf("%s: the first run posted %q, want nothing", c.name, got)
		}
		if got := outsideCheckTestRun(f); got != c.want {
			t.Errorf("%s: the second run posted %q, want %q", c.name, got, c.want)
		}
	}
}

// Where no notification can show, a run reads and writes nothing, so a lead found gone there is not counted as found.
// If the run looked at the lead first, this goes red.
func TestOutsideCheckHidden(t *testing.T) {
	t.Parallel()
	f := outsideCheckTestFix(t)
	outsideCheckTestLead(f)()
	waitsReadyTestStory(f, "s1", 7)
	f.extra = append(f.extra, "SWARM_NOTIFY=off")
	was := outsideCheckTestTree(t, f.proj)
	if got := outsideCheckTestRun(f); got != "" {
		t.Errorf("the run posted %q, want nothing", got)
	}
	if calls := f.read("herdr-calls") + f.read("waits-calls"); calls != "" {
		t.Errorf("the run called\n%s", calls)
	}
	if is := outsideCheckTestTree(t, f.proj); !maps.Equal(is, was) {
		t.Errorf("the project is\n%v\nwant it as it was\n%v", is, was)
	}
}

// A lead file that cannot be read is said, with exit 1, and what waits is sent all the same. If the run ended at it, or
// kept quiet about it, this goes red.
func TestOutsideCheckBadLeadFile(t *testing.T) {
	t.Parallel()
	f := outsideCheckTestFix(t)
	waitsReadyTestStory(f, "s1", 7)
	f.write("proj/.swarm/lead/leads.tsv", "claim\ts\tbad\n")
	code, out := f.run(outsideCheckEntry)
	if code != 1 || !strings.Contains(out, outsideCheckEntry+": ") || !strings.Contains(out, "leads.tsv: line 1") || strings.Count(out, "\n") != 1 {
		t.Errorf("the run exited %d and said %q; want 1 and one line that names the lead file's", code, out)
	}
	if got, want := f.read("posts"), "proj: "+leadNotifyMerge("s1", 7)+"\n"; got != want {
		t.Errorf("the run posted %q, want %q", got, want)
	}
}
