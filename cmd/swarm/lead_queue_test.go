package main

// These tests check the wiring of _lead-queue: its arguments, the holds read through the bridge, and
// the wrappers' own checks it runs before each producer. The order and the failure rule of each
// producer are internal/leadagents' Queue, whose tests replay what bash printed; the differential run's
// lead fixtures (tests/diff_fixtures_lead_*.sh) compare the whole queue through wait --lead against the
// bash, and tests/wait_lead_agents_test.sh drives a failed entry.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// If a board with no state file asked bash, every poll would start one more; if the first read's stderr
// were not dropped, every poll a reconcile raced would warn; if a failed first read failed the queue,
// that race would end the run; if a bridge that exited non-zero gave 0, or an answer in records the
// queue cannot read passed as no holds, a hold would be lost: this goes red.
func TestLeadQueueHolds(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nkind: code\nstatus: review\n---\n")
	// With no state file, an arm that would fail is never asked.
	r, _ := leadQueueTestRun(t, root, "exit 3\n", "", false)
	if holds, code := r.holds(false); code != 0 || holds != "" {
		t.Errorf("no state file: %q, %d; want no holds and no bash", holds, code)
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "board-state", "stories", "s"), "protected: x\n")
	count := filepath.Join(root, "count")
	// The arm fails its first call, saying so, and then answers two holds.
	script := "n=$(cat " + count + " 2>/dev/null); echo x >> " + count + "\n" +
		`[ -n "${n}" ] || { echo "first read failed" >&2; exit 1; }` + "\n" +
		`printf 'hold\thttps://github.com/o/r/pull/1 changes a.go\nhold\thttps://github.com/o/r/pull/2 unreadable: x\n'` + "\n"
	r, _ = leadQueueTestRun(t, root, script, "", false)
	var stderr strings.Builder
	r.c.stderr = &stderr
	if holds, code := r.holds(true); code == 0 || holds != "" {
		t.Errorf("the first, quiet read = %q, %d; want a failure", holds, code)
	}
	if stderr.Len() != 0 {
		t.Errorf("the quiet read wrote %q on stderr; want nothing", stderr.String())
	}
	holds, code := r.holds(false)
	if want := "https://github.com/o/r/pull/1 changes a.go\nhttps://github.com/o/r/pull/2 unreadable: x"; code != 0 || holds != want {
		t.Errorf("the second read = %q, %d; want %q, 0", holds, code, want)
	}
	// An arm that exits 3 gives 3, and one that answers no hold record fails with 1, saying so when loud.
	r, _ = leadQueueTestRun(t, root, "echo 'it failed' >&2; exit 3\n", "", false)
	stderr.Reset()
	r.c.stderr = &stderr
	if _, code := r.holds(false); code != 3 || !strings.Contains(stderr.String(), "it failed") {
		t.Errorf("an arm that exits 3: status %d, stderr %q; want 3 and the arm's own line", code, stderr.String())
	}
	r, _ = leadQueueTestRun(t, root, `printf 'nothold\tx\n'`+"\n", "", false)
	stderr.Reset()
	r.c.stderr = &stderr
	if _, code := r.holds(false); code != leadQueueHoldsStatusBad || !strings.Contains(stderr.String(), "not a hold record") {
		t.Errorf("an answer with no hold record: status %d, stderr %q; want %d and why", code, stderr.String(), leadQueueHoldsStatusBad)
	}
	stderr.Reset()
	if _, code := r.holds(true); code != leadQueueHoldsStatusBad || stderr.Len() != 0 {
		t.Errorf("a quiet answer with no hold record: status %d, stderr %q; want %d and nothing", code, stderr.String(), leadQueueHoldsStatusBad)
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
	// With s in review, a candidate, a list that is no JSON fails _review-idle with 2, and its stderr is
	// dropped.
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nkind: code\nstatus: review\n---\n")
	r, _ = leadQueueTestRun(t, root, "exit 1\n", "not json\n", true)
	var stderr strings.Builder
	r.c.stderr = &stderr
	if lines, code := r.reviewIdle(); code != 0 || strings.Join(lines, "\n") != strings.Join(kept, "\n") || stderr.Len() != 0 {
		t.Errorf("an entry that fails: %q, %d, stderr %q; want %q and nothing on stderr", lines, code, stderr.String(), kept)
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
	// A file that is no JSON fails _queue-dropped lines with 1.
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

// If a poll with herdr's list ran _stop-lines with no stop note, every poll would start its reads; if a
// poll with no list skipped it, the stopped: lines LEAD_SEEN has would go: this goes red.
func TestLeadQueueStopCheck(t *testing.T) {
	root := t.TempDir()
	// A stop grace that is no number fails _stop-lines whenever it runs, so a listed poll with no note,
	// which must not run it, gives no line and status 0 only when it is skipped.
	t.Setenv(leadPlansStopGraceEnv, "soon")
	r, _ := leadQueueTestRun(t, root, "exit 1\n", `{"result":{"agents":[]}}`+"\n", true)
	if lines, code := r.stop(); code != 0 || len(lines) != 0 {
		t.Errorf("a listed poll with no stop note: %q, %d; want none, and _stop-lines not run", lines, code)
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
