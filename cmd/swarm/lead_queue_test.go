package main

// These tests check the wiring of _lead-queue: its arguments, the holds read, and
// the wrappers' own checks it runs before each producer. The order and the failure rule of each
// producer are internal/leadagents' Queue, whose tests replay what bash printed, and
// TestMovedLeadQueueLines (moved_lead_queue_lines_test.go) drives a failed entry through a poll.

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
)

// leadQueueTestArgs is a good argument list: listed, LEAD_PRS_AT, own panes, asks and starts per review,
// then the three flags.
func leadQueueTestArgs() []string {
	return []string{"1", "100", "w:1\nw:2", "tell story", "3",
		leadPlansGraceFlag, "600", leadQueueRedPick, "pick line", leadQueueRedMains, "row one\nrow two"}
}

// If a flag were read by its place, a missing flag were let through, or a number that is not one passed,
// a wrapper that changed its call would read the wrong value as the grace or the pick, or run a poll on
// a bad LEAD_PRS_AT: this goes red.
func TestLeadQueueParse(t *testing.T) {
	a, err := leadQueueParse(leadQueueTestArgs())
	want := leadQueueArgs{listedArg: "1", prsAt: "100", own: "w:1\nw:2", asks: "tell story", perReview: "3",
		grace: "600", pick: "pick line", reds: "row one\nrow two", listed: true}
	if err != nil || a != want {
		t.Fatalf("leadQueueParse(good) = %+v, %v; want %+v", a, err, want)
	}
	// The flags in another order read the same.
	moved := leadQueueTestArgs()
	moved[5], moved[6], moved[9], moved[10] = moved[9], moved[10], moved[5], moved[6]
	if a, err := leadQueueParse(moved); err != nil || a != want {
		t.Errorf("leadQueueParse(flags moved) = %+v, %v; want %+v", a, err, want)
	}
	for name, change := range map[string]func([]string) []string{
		"no flags":         func(a []string) []string { return a[:leadQueuePositional] },
		"a flag left out":  func(a []string) []string { return a[:len(a)-2] },
		"a flag twice":     func(a []string) []string { return append(a[:len(a)-2], leadPlansGraceFlag, "1") },
		"a flag's value":   func(a []string) []string { return a[:len(a)-1] },
		"an unknown flag":  func(a []string) []string { return append(a, "--other", "x") },
		"a listed of 2":    func(a []string) []string { a[0] = "2"; return a },
		"a word for at":    func(a []string) []string { a[1] = "soon"; return a },
		"a negative try":   func(a []string) []string { a[4] = "-1"; return a },
		"a grace of words": func(a []string) []string { a[6] = "ten"; return a },
		"too few":          func(a []string) []string { return a[:3] },
	} {
		if _, err := leadQueueParse(change(leadQueueTestArgs())); err == nil {
			t.Errorf("leadQueueParse(%s) passed; want an error", name)
		}
	}
	// A listed of 0, as LEAD_AGENTS_OK empty gives it, is a poll with no list.
	off := leadQueueTestArgs()
	off[0] = "0"
	if a, err := leadQueueParse(off); err != nil || a.listed {
		t.Errorf("leadQueueParse(listed 0) = listed %v, %v; want false", a.listed, err)
	}
}

// leadQueueTestRun is a run over root, with a plugin root whose swarm.sh is script, and herdr's list.
func leadQueueTestRun(t *testing.T, root, script, list string, listed bool) (*leadQueueRun, *strings.Builder) {
	t.Helper()
	c, _, errs := leadLinesTestCall(root, leadLinesTestHome(t, script), "")
	w, err := leadPlansWire(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.close(false) })
	a := leadQueueArgs{listed: listed, listedArg: "0", prsAt: "0", perReview: "3", grace: "600"}
	if listed {
		a.listedArg = "1"
	}
	var b strings.Builder
	t.Cleanup(func() { b.WriteString(errs.String()) })
	return &leadQueueRun{c: c, w: w, a: a, list: []byte(list)}, &b
}

// If the first read's stderr were not dropped, every poll a reconcile raced would warn; if a read that failed
// gave 0, a hold would be lost, and one with no line on stderr would hide why: this goes red.
func TestLeadQueueHolds(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nkind: code\nstatus: review\n---\n")
	r, _ := leadQueueTestRun(t, root, "exit 3\n", "", false)
	if holds, code := r.holds(false); code != 0 || holds != "" {
		t.Errorf("no state file: %q, %d; want no holds", holds, code)
	}
	state := filepath.Join(root, ".swarm", "board-state", "stories", "s")
	nextTestWrite(t, state, "protected: https://github.com/o/r/pull/1 h1 1000 a.go | https://github.com/o/r/pull/2 h2 1000 unreadable: x\n")
	want := "https://github.com/o/r/pull/1 a.go\nhttps://github.com/o/r/pull/2 unreadable: x"
	if holds, code := r.holds(false); code != 0 || holds != want {
		t.Errorf("holds = %q, %d; want %q, 0", holds, code, want)
	}
	leadReadsTestLock(t, state)
	var stderr strings.Builder
	r.c.stderr = &stderr
	if holds, code := r.holds(true); code != leadQueueHoldsStatusBad || holds != "" || stderr.Len() != 0 {
		t.Errorf("a quiet read that fails = %q, %d, stderr %q; want none, %d and nothing", holds, code, stderr.String(), leadQueueHoldsStatusBad)
	}
	if holds, code := r.holds(false); code != leadQueueHoldsStatusBad || holds != "" || !strings.Contains(stderr.String(), "protected_holds exited 1") {
		t.Errorf("a read that fails = %q, %d, stderr %q; want none, %d and why", holds, code, stderr.String(), leadQueueHoldsStatusBad)
	}
}

// leadQueueTestSeen is a seen file with one line of each kind the tests look for.
const leadQueueTestSeen = "review-idle: s (review-s idle 30 min, no review file), exit: x\nqueue-dropped: q https://github.com/o/r/pull/3 (y), exit: z\nheld: h (paused)\n"

// If the review-idle: lines ran with no review brief, a poll would keep a line from LEAD_SEEN that bash
// dropped; if a poll with no list, or an entry that fails, did not keep them, a missed read would wake
// the lead with them again: this goes red.
func TestLeadQueueReviewIdle(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), leadQueueTestSeen)
	kept := []string{"review-idle: s (review-s idle 30 min, no review file), exit: x"}
	r, _ := leadQueueTestRun(t, root, "exit 1\n", "", false)
	if lines, code := r.reviewIdle(); code != 0 || len(lines) != 0 {
		t.Errorf("no review brief: %q, %d; want none", lines, code)
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "briefs", "review-s.md"), "# brief\n")
	if lines, code := r.reviewIdle(); code != 0 || strings.Join(lines, "\n") != strings.Join(kept, "\n") {
		t.Errorf("no herdr list: %q, %d; want %q", lines, code, kept)
	}
	// With s in review, a candidate, a list that is no JSON fails reviewIdleCmd with 2, and its stderr is
	// dropped.
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nkind: code\nstatus: review\n---\n")
	r, _ = leadQueueTestRun(t, root, "exit 1\n", "not json\n", true)
	var stderr strings.Builder
	r.c.stderr = &stderr
	if lines, code := r.reviewIdle(); code != 0 || strings.Join(lines, "\n") != strings.Join(kept, "\n") || stderr.Len() != 0 {
		t.Errorf("an entry that fails: %q, %d, stderr %q; want %q and nothing on stderr", lines, code, stderr.String(), kept)
	}
}

// leadQueueTestIdleBoard is a project at root whose story s1, ready, has a review brief and a review
// agent, review-s1, that herdr lists idle in its own pane and whose session's last own work, a turn
// ended on a question, was ago seconds before now. It returns herdr's list.
func leadQueueTestIdleBoard(t *testing.T, root string, ago time.Duration) string {
	t.Helper()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s1.md"), "---\nkind: code\nstatus: ready\n---\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "briefs", "review-s1.md"),
		"Review https://github.com/o/r/pull/7, the PR of story s1, at its head abc, in this worktree.\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "agents.tsv"), "2026-12-09\treview\treview-s1\tclaude\topus\thigh\tsid-r\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "state", "tab"), "w:p2 review-s1\n")
	projects := filepath.Join(root, "projects")
	t.Setenv(envClaudeProjects, projects)
	at := time.Now().Add(-ago).UTC().Format(time.RFC3339)
	nextTestWrite(t, filepath.Join(projects, "p", "sid-r.jsonl"), `{"type":"assistant","timestamp":"`+at+
		`","message":{"model":"claude-opus","stop_reason":"end_turn","content":[{"type":"text","text":"tell me to go on"}]}}`+"\n")
	return `{"result":{"agents":[{"name":"review-s1","pane_id":"w:p2","agent_status":"idle"}]}}`
}

// leadQueueTestIdleLine is s1's review-idle: line, with the wait in whole minutes as it names it.
func leadQueueTestIdleLine(minutes string) string {
	return "review-idle: s1 (review-s1 idle " + minutes + " min, no review file), exit: swarm.sh close review-s1, then swarm.sh " +
		"review-agent s1 https://github.com/o/r/pull/7"
}

// If the lead queue's review-idle: read passed stall_minutes (30 here, its default) in place of the
// stop grace, an agent idle 200 s would get no line under the default grace of 120 s; if it read a
// fixed grace, SWARM_STOP_GRACE=300 would not hold that agent's line back, nor name 5 min once it is
// idle 400 s: this goes red.
func TestLeadQueueReviewIdleGrace(t *testing.T) {
	root := t.TempDir()
	list := leadQueueTestIdleBoard(t, root, 200*time.Second)
	t.Setenv(leadPlansStopGraceEnv, "")
	r, _ := leadQueueTestRun(t, root, "exit 1\n", list, true)
	if lines, code := r.reviewIdle(); code != 0 || strings.Join(lines, "\n") != leadQueueTestIdleLine("2") {
		t.Errorf("idle 200 s, the default grace: %q, %d; want %q", lines, code, leadQueueTestIdleLine("2"))
	}
	t.Setenv(leadPlansStopGraceEnv, "300")
	if lines, code := r.reviewIdle(); code != 0 || len(lines) != 0 {
		t.Errorf("idle 200 s, SWARM_STOP_GRACE=300: %q, %d; want no line", lines, code)
	}
	list = leadQueueTestIdleBoard(t, root, 400*time.Second)
	r, _ = leadQueueTestRun(t, root, "exit 1\n", list, true)
	if lines, code := r.reviewIdle(); code != 0 || strings.Join(lines, "\n") != leadQueueTestIdleLine("5") {
		t.Errorf("idle 400 s, SWARM_STOP_GRACE=300: %q, %d; want %q", lines, code, leadQueueTestIdleLine("5"))
	}
}

// If reviewIdleCmd took a --wait of 0 or a word, a bad grace would pass as stall_minutes; if it refused
// the flag, the lead queue's read would fail every poll: this goes red.
func TestReviewIdleWaitArgs(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int64
		ok   bool
	}{
		{nil, 0, true},
		{[]string{reviewIdleWaitFlag, "120"}, 120, true},
		{[]string{reviewIdleWaitFlag, "0"}, 0, false},
		{[]string{reviewIdleWaitFlag, "-5"}, 0, false},
		{[]string{reviewIdleWaitFlag, "2m"}, 0, false},
		{[]string{reviewIdleWaitFlag}, 0, false},
		{[]string{"--grace", "120"}, 0, false},
	} {
		got, err := reviewIdleWait(c.args)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("reviewIdleWait(%q) = %d, %v; want %d, ok %v", c.args, got, err, c.want, c.ok)
		}
	}
	if got := leadQueueReviewWait(0); got != 1 {
		t.Errorf("a stop grace of 0 waits %d s; want 1", got)
	}
}

// If the queue-dropped: lines ran with no file, or an entry that fails kept no line from LEAD_SEEN, a
// poll would drop or wake on a line bash kept: this goes red.
func TestLeadQueueQueueDropped(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), leadQueueTestSeen)
	r, _ := leadQueueTestRun(t, root, "exit 1\n", "", true)
	if lines, code := r.queueDropped(); code != 0 || len(lines) != 0 {
		t.Errorf("no file: %q, %d; want none", lines, code)
	}
	// A file that is no JSON fails queueDropped's lines with 1.
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "queue-dropped"), "not json\n")
	var stderr strings.Builder
	r.c.stderr = &stderr
	want := "queue-dropped: q https://github.com/o/r/pull/3 (y), exit: z"
	if lines, code := r.queueDropped(); code != 0 || strings.Join(lines, "\n") != want || stderr.Len() != 0 {
		t.Errorf("an entry that fails: %q, %d, stderr %q; want %q and nothing on stderr", lines, code, stderr.String(), want)
	}
}

// If the wrappers' `set -- <glob>; [[ -e "$1" ]]` read any match as there, a dangling link sorted first
// would start the restack: lines bash skipped; if -f read a folder as a report, the reported: lines would
// run on one: this goes red.
func TestLeadQueueFirstThere(t *testing.T) {
	root := t.TempDir()
	r, _ := leadQueueTestRun(t, root, "exit 1\n", "", true)
	dir := filepath.Join(root, ".swarm", "restack")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if r.firstThere(leadAgentLinesRestackDir, leadQueueAll, false) {
		t.Error("an empty restack folder is there; want not")
	}
	if err := os.Symlink(filepath.Join(root, "gone"), filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, filepath.Join(dir, "b"), "x\n")
	if r.firstThere(leadAgentLinesRestackDir, leadQueueAll, false) {
		t.Error("a dangling link sorted first is there; want not, as [[ -e ]] reads it")
	}
	if err := os.Remove(filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}
	if !r.firstThere(leadAgentLinesRestackDir, leadQueueAll, false) {
		t.Error("a restack file is not there; want there")
	}
	if err := os.MkdirAll(filepath.Join(root, ".swarm", "conduct-a.report.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "conduct-b.report.md"), "# report\n")
	if r.firstThere(leadQueueSwarmDir, leadQueueReports, true) {
		t.Error("a folder sorted first is a report; want not, as [[ -f ]] reads it")
	}
}

// If a poll with herdr's list ran leadPlansStops with no stop note, every poll would start its reads; if a
// poll with no list skipped it, the stopped: lines LEAD_SEEN has would go: this goes red.
func TestLeadQueueStopCheck(t *testing.T) {
	root := t.TempDir()
	// A stop grace that is no number fails leadPlansStops whenever it runs, so a listed poll with no note,
	// which must not run it, gives no line and status 0 only when it is skipped.
	t.Setenv(leadPlansStopGraceEnv, "soon")
	r, _ := leadQueueTestRun(t, root, "exit 1\n", `{"result":{"agents":[]}}`+"\n", true)
	if lines, code := r.stop(); code != 0 || len(lines) != 0 {
		t.Errorf("a listed poll with no stop note: %q, %d; want none, and leadPlansStops not run", lines, code)
	}
	t.Setenv(leadPlansStopGraceEnv, "")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), "stopped: s (why), exit: x\n")
	r, _ = leadQueueTestRun(t, root, "exit 1\n", "", false)
	if lines, code := r.stop(); code != 0 || strings.Join(lines, "\n") != "stopped: s (why), exit: x" {
		t.Errorf("a poll with no list: %q, %d; want LEAD_SEEN's stopped: line", lines, code)
	}
}

// If the stuck: lines ran with no PR list from the heads pass, a poll before any pass would make their
// reads and rewrite pr-heads, where the bash returned at once; if a run that fails gave 0, a stuck
// builder would drop out of the queue: this goes red.
func TestLeadQueueStuckCheck(t *testing.T) {
	root := t.TempDir()
	// A threshold that is no number fails the stuck: lines whenever they run.
	t.Setenv(leadStuckMinutesEnv, "soon")
	r, _ := leadQueueTestRun(t, root, "exit 1\n", "", false)
	if stuck, code := r.stuck(); code != 0 || len(stuck.Lines) != 0 {
		t.Errorf("no PR list: %+v, %d; want none, and the stuck: lines not run", stuck, code)
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "prs"), "")
	if stuck, code := r.stuck(); code != 0 || len(stuck.Lines) != 0 {
		t.Errorf("an empty PR list: %+v, %d; want none, and the stuck: lines not run", stuck, code)
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "prs"), "= . o/r\n")
	var stderr strings.Builder
	r.c.stderr = &stderr
	if _, code := r.stuck(); code != 1 || !strings.Contains(stderr.String(), leadStuckMinutesEnv) {
		t.Errorf("a PR list and a bad threshold: status %d, stderr %q; want 1 and why", code, stderr.String())
	}
}

// If the queue's stuck call gave the stuck wiring 0 in place of the LEAD_PRS_AT it was given, or the
// PR lines it runs dropped the unsettled set, a CONFLICTING head no earlier heads pass read would wake
// the lead at once; if it held back a conflict a pass before LEAD_PRS_AT read, a real conflict would
// never print: this goes red.
func TestLeadQueueStuckPRsAt(t *testing.T) {
	root := t.TempDir()
	leadLinesTestPRs(t, root)
	url := "https://github.com/ll-go/r/pull/2"
	conflict := "conflict: c " + url + ", exit: tell its builder to merge the base in"
	poll := func(prsAt int64) ([]string, []string) {
		t.Helper()
		r, _ := leadQueueTestRun(t, root, "exit 1\n", "", false)
		r.a.prsAt = strconv.FormatInt(prsAt, 10)
		stuck, code := r.stuck()
		if code != 0 {
			t.Fatalf("stuck() ended %d", code)
		}
		lines, code := r.deps().PRs(stuck.PRs, stuck.Unsettled)
		if code != 0 {
			t.Fatalf("PRs() ended %d", code)
		}
		return stuck.Unsettled, lines
	}
	// The pass that wrote LEAD_PRS started a second ago: the conflict pr-heads now records is its own.
	at := clock.Real().Unix() - 1
	set, lines := poll(at)
	if !slices.Equal(set, []string{url}) || slices.Contains(lines, conflict) {
		t.Errorf("the first pass to read the conflict: unsettled %q, lines %q; want [%s] and no conflict: line", set, lines, url)
	}
	// A later pass reads it again: settled, the line prints.
	set, lines = poll(at + 3600)
	if len(set) != 0 || !slices.Contains(lines, conflict) {
		t.Errorf("a later pass: unsettled %q, lines %q; want none and %q", set, lines, conflict)
	}
}

// leadQueueTestIdle is a poll's scene for the idle-builder: lines under root/proj: the ready code stories
// a and c (leadLinesTestPRs, whose PR for c is CONFLICTING, its conflict first seen long ago), each
// builder idle in its pane in herdr's list and in claude's, with session s-<slug> in agents.tsv, a's
// worktree a git repo holding an untracked file, no review passed, and a claude first on PATH that
// counts each `claude agents --json` in root/claude.n. bash is asked nothing: a call to it fails.
func leadQueueTestIdle(t *testing.T) (*leadQueueRun, string) {
	t.Helper()
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	leadLinesTestPRs(t, proj)
	nextTestWrite(t, filepath.Join(proj, ".swarm", "lead", "pr-heads"), "c h2 1700000000 1700000000\n")
	baseGit(t, root, "init", "-q", proj)
	wt := filepath.Join(root, "proj-wt", "a")
	baseGit(t, root, "init", "-q", wt)
	nextTestWrite(t, filepath.Join(wt, "edit.txt"), "an edit\n")
	var tsv strings.Builder
	for _, s := range []string{"a", "c"} {
		nextTestWrite(t, filepath.Join(proj, ".swarm", "state", s), "w:"+s+" "+s+"\n")
		tsv.WriteString("2026-12-01\tcode\t" + s + "\tclaude\tsonnet\thigh\ts-" + s + "\n")
	}
	nextTestWrite(t, filepath.Join(proj, ".swarm", "agents.tsv"), tsv.String())
	count := filepath.Join(root, "claude.n")
	if err := os.Remove(filepath.Join(proj, ".swarm", "reviews", "a.md")); err != nil {
		t.Fatal(err)
	}
	leadReadsTestStub(t, "claude", `echo x >> '`+count+`'; echo '[{"sessionId":"s-a","status":"idle"},{"sessionId":"s-c","status":"idle"}]'`)
	list := `{"result":{"agents":[{"name":"a","agent_status":"idle","pane_id":"w:a"},{"name":"c","agent_status":"idle","pane_id":"w:c"}]}}`
	r, _ := leadQueueTestRun(t, proj, "exit 1\n", list, true)
	r.claude = leadStuckNewClaude(r.c)
	r.c.frame.agentsLog = filepath.Join(proj, ".swarm", "agents.tsv")
	r.c.frame.claudeProjects = filepath.Join(root, "projects")
	return r, count
}

// leadQueueTestStamp is epoch second at as a session log's timestamp.
func leadQueueTestStamp(at int64) string {
	return time.Unix(at, 0).UTC().Format("2006-01-02T15:04:05.000Z")
}

// leadQueueTestWork is a session log entry of own work, an assistant message, at epoch second at.
func leadQueueTestWork(at int64) string {
	return `{"type":"assistant","timestamp":"` + leadQueueTestStamp(at) + `","message":{"model":"m","content":[]}}` + "\n"
}

// If the stuck: and idle-builder: lines each made their own claude agents read, a poll with a stuck
// builder and an idle one would make two, each up to its 10 s bound: this goes red.
func TestLeadQueueIdleBuilderOneClaudeRead(t *testing.T) {
	r, count := leadQueueTestIdle(t)
	stuck, code := r.stuck()
	if code != 0 || len(stuck.Lines) != 1 || !strings.HasPrefix(stuck.Lines[0], "stuck: c ") {
		t.Fatalf("stuck() = %q, %d; want c's stuck: line", stuck.Lines, code)
	}
	if _, code := r.idleBuilder([]string{"c"}); code != 0 {
		t.Fatalf("idleBuilder() ended %d", code)
	}
	data, err := os.ReadFile(count)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "x"); n != 1 {
		t.Errorf("the poll made %d claude agents reads; want 1", n)
	}
	// a, idle with an edit and seen so for the first time, has its clock started.
	rec, _ := os.ReadFile(filepath.Join(r.c.frame.project, ".swarm", "lead", leadQueueIdleRecord))
	if f := strings.Fields(string(rec)); len(f) != 3 || f[0] != "a" {
		t.Errorf("record = %q; want a's line alone", rec)
	}
}

// If the own-work func read the main log alone, a builder whose Task subagent worked since its record
// was written would keep its old clock and get the line: this goes red. With the subagent's newer work
// the builder's clock starts again, and it gets no line.
func TestLeadQueueIdleBuilderSubagentWork(t *testing.T) {
	r, _ := leadQueueTestIdle(t)
	now := clock.Real().Unix()
	main := now - 3*3600
	log := filepath.Join(r.c.frame.claudeProjects, "p", "s-a.jsonl")
	nextTestWrite(t, log, leadQueueTestWork(main))
	nextTestWrite(t, filepath.Join(r.c.frame.claudeProjects, "p", "s-a", "subagents", "x.jsonl"), leadQueueTestWork(now-60))
	record := filepath.Join(r.c.frame.project, ".swarm", "lead", leadQueueIdleRecord)
	nextTestWrite(t, record, "a "+strconv.FormatInt(main, 10)+" "+strconv.FormatInt(now-2*3600, 10)+"\n")
	lines, code := r.idleBuilder(nil)
	if code != 0 || len(lines) != 0 {
		t.Errorf("idleBuilder() = %q, %d; want no line, the subagent's work newer than the record's", lines, code)
	}
	// The same builder with no subagent log is due: the line.
	if err := os.RemoveAll(filepath.Join(r.c.frame.claudeProjects, "p", "s-a")); err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, record, "a "+strconv.FormatInt(main, 10)+" "+strconv.FormatInt(now-2*3600, 10)+"\n")
	want := "idle-builder: a (idle 30 min with uncommitted edits and no background task running), exit: swarm.sh tell a nudge <file>"
	if lines, code := r.deps().IdleBuilder(nil); code != 0 || !slices.Equal(lines, []string{want}) {
		t.Errorf("idleBuilder() with the main log alone = %q, %d; want %q", lines, code, want)
	}
}

// If the poll did not ask whether the builder's background task runs, one waiting on it would get the
// line: this goes red. The task's output file held open is a running task: no line, and the builder's
// record goes, so its clock starts again. Held by no process it is an ended one: the line.
func TestLeadQueueIdleBuilderBackgroundTask(t *testing.T) {
	r, _ := leadQueueTestIdle(t)
	now := clock.Real().Unix()
	own := now - 40*60 // idle past the grace, launched within the task's cap
	path := filepath.Join(filepath.Dir(r.c.frame.claudeProjects), "tasks", "b2.output")
	nextTestWrite(t, path, "")
	nextTestWrite(t, filepath.Join(r.c.frame.claudeProjects, "p", "s-a.jsonl"), leadQueueTestWork(own)+
		`{"type":"user","timestamp":"`+leadQueueTestStamp(own)+`","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2",`+
		`"content":"Command running in background with ID: b2. Output is being written to: `+path+`. You will be notified when it completes"}]},`+
		`"toolUseResult":{"stdout":"","backgroundTaskId":"b2"}}`+"\n")
	record := filepath.Join(r.c.frame.project, ".swarm", "lead", leadQueueIdleRecord)
	due := "a " + strconv.FormatInt(own, 10) + " " + strconv.FormatInt(now-3600, 10) + "\n"
	held, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	nextTestWrite(t, record, due)
	if lines, code := r.idleBuilder(nil); code != 0 || len(lines) != 0 {
		t.Errorf("idleBuilder() with the task running = %q, %d; want no line", lines, code)
	}
	if rec, _ := os.ReadFile(record); len(rec) != 0 {
		t.Errorf("the record with the task running = %q; want a's line gone", rec)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, record, due)
	want := "idle-builder: a (idle 30 min with uncommitted edits and no background task running), exit: swarm.sh tell a nudge <file>"
	if lines, code := r.idleBuilder(nil); code != 0 || !slices.Equal(lines, []string{want}) {
		t.Errorf("idleBuilder() with the task ended = %q, %d; want %q", lines, code, want)
	}
}

// One poll over a real board prints a line for each thing on it. If the queue's wiring stopped handing a
// producer its read (the holds, a held or an escalated story, the review items, the idle rules, the
// agents, the plans or the PRs), that line would be lost: this goes red.
func TestLeadQueueSaysEachItemOnTheBoard(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	leadLinesTestPRs(t, root)
	leadPlansTestPlan(t, root)
	story := func(slug, front, state string) {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", slug+".md"), "---\n"+front+"---\n")
		if state != "" {
			nextTestWrite(t, filepath.Join(root, ".swarm", "board-state", "stories", slug), state)
		}
	}
	story("h", "status: ready\nkind: code\n", "held_for: paused\n")
	story("i", "status: ready\nkind: code\n", "")
	leadPlansTestAge(t, filepath.Join(root, "docs", "stories", "i.md"))
	story("m", "status: review\nkind: code\nprs: "+leadHeadsTestURL+"\n", "protected: "+leadHeadsTestURL+" h1 1000 hooks/a.sh\n")
	story("n", "status: ready\nkind: code\n", "")
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"), "2026-12-01T00:00:00Z\tstory\tn\t-\tok\n2026-12-01T00:00:00Z\tno-agent\tn\t-\tok\n")
	story("x", "status: ready\nkind: lead\nescalated_from: code\n", "")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "heads"), "green merge: m "+leadHeadsTestURL+"\n")
	leadReadsTestStub(t, "gh", "echo '"+leadHeadsTestThreads("")+"'")
	leadReadsTestStub(t, "ps", "echo '1 /sbin/init'")
	r, _ := leadQueueTestRun(t, root, "exit 1\n", `{"result":{"agents":[]}}`, true)
	r.c.frame.noAgentStarts, r.c.frame.agentNameMax, r.c.frame.backlogSet = noAgentTestStarts, "32", true
	r.a.asks = noAgentTestAsks
	var errs strings.Builder
	r.c.stderr = &errs
	lines, code := leadagents.Queue(r.deps())
	want := []string{"held: h (paused)", "escalated: x",
		"merge: m " + leadHeadsTestURL + " (held: changes hooks/a.sh; exit: the user merges it)",
		"idle: i is ready with no build, exit: swarm.sh story --strict i", "no-agent: n, exit: swarm.sh hold n <reason>",
		"planned: e (survey, critic done), exit: /swarm-dev:plan-epic e",
		"unmerged: a https://github.com/ll-go/r/pull/1, exit: swarm.sh merge --head h1 https://github.com/ll-go/r/pull/1",
		"conflict: c https://github.com/ll-go/r/pull/2, exit: tell its builder to merge the base in"}
	if code != 0 || !slices.Equal(lines, want) {
		t.Errorf("the poll gave %d and\n%s\nwant 0 and\n%s\nstderr %q", code, strings.Join(lines, "\n"), strings.Join(want, "\n"), errs.String())
	}
}
