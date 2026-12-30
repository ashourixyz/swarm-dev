package main

// These tests check the wiring of leadPlansStops and leadPlansPlans: the stop grace read from the
// environment, story_conductor read for every note at once and label_record, the herdr list on stdin (an
// empty stdin is a poll with no list), prs_held for costs_tag, and that a failed story_conductor read
// fails the entry with no line. The rules themselves are internal/prqueue's, whose tests replay
// what bash printed; moved_lead_queue_no_agent_test.go and tests/events_tail_lead_test.sh drive the entries
// through wait --lead.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
)

// leadPlansTestNote is a stop note's line, and leadPlansTestURL a PR of the stories below.
const (
	leadPlansTestNote = "the PR's head moved under the review"
	leadPlansTestURL  = "https://github.com/lp-go/r/pull/3"
)

// leadPlansTestOld is a time long before any grace: a note, epic or record set to it is old.
var leadPlansTestOld = time.Unix(1700000000, 0)

// leadPlansTestAge sets each file's times to leadPlansTestOld.
func leadPlansTestAge(t *testing.T, files ...string) {
	t.Helper()
	for _, f := range files {
		if err := os.Chtimes(f, leadPlansTestOld, leadPlansTestOld); err != nil {
			t.Fatal(err)
		}
	}
}

// leadPlansTestLog is a plugin root whose swarm.sh logs each call's words to its log file, then runs
// script, and the log's path.
func leadPlansTestLog(t *testing.T, script string) (string, string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "calls")
	return leadLinesTestHome(t, "echo \"$*\" >> '"+log+"'\n"+script), log
}

// leadPlansTestCalls is the log's lines, none when nothing ran.
func leadPlansTestCalls(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// If an empty SWARM_STOP_GRACE read as 0, every note would be reported the moment it was written, in
// the gap before its tell reaches the conductor; if a value that is no number read as 0 or as the
// default, a typo would change the grace unseen: this goes red.
func TestLeadPlansStopGrace(t *testing.T) {
	for _, c := range []struct {
		v    string
		want int64
	}{{"", leadPlansStopGraceDefault}, {"0", 0}, {"30", 30}} {
		if got, err := leadPlansStopGrace(c.v); err != nil || got != c.want {
			t.Errorf("leadPlansStopGrace(%q) = %d, %v; want %d", c.v, got, err, c.want)
		}
	}
	for _, v := range []string{"2m", "abc", " 30"} {
		if _, err := leadPlansStopGrace(v); err == nil || !strings.Contains(err.Error(), leadPlansStopGraceEnv) {
			t.Errorf("leadPlansStopGrace(%q) gave no error naming %s (%v)", v, leadPlansStopGraceEnv, err)
		}
	}
}

// If StopLines' story_conductor questions were read a note at a time, a poll with many stop notes would
// say a warning of the reads between its own lines; if a failed read were taken for an answer, a stopped:
// line would name no conductor: this goes red. The first question reads every slug at once, a slug the
// first read did not have is asked alone, and a failed read answers "", keeps its error and asks no more.
func TestLeadPlansConductorReadOnce(t *testing.T) {
	var asked [][]string
	failed := errors.New("made to fail")
	q := &leadPlansReads{slugs: func() []string { return []string{"a", "b"} }, read: func(slugs []string) ([]string, error) {
		asked = append(asked, slugs)
		var names []string
		for _, s := range slugs {
			if s == "d" {
				return nil, failed
			}
			names = append(names, "conduct-"+s)
		}
		return names, nil
	}}
	if b, a, c := q.conductor("b"), q.conductor("a"), q.conductor("c"); a != "conduct-a" || b != "conduct-b" || c != "conduct-c" {
		t.Errorf("conductors = %q, %q, %q; want conduct-a, conduct-b and conduct-c", a, b, c)
	}
	if q.conductor("d") != "" || !errors.Is(q.err, failed) {
		t.Errorf("a failed read answered, or kept no error (%v)", q.err)
	}
	q.conductor("e")
	if want := [][]string{{"a", "b"}, {"c"}, {"d"}}; !slices.EqualFunc(asked, want, slices.Equal[[]string]) {
		t.Errorf("reads %q; want %q", asked, want)
	}
}

// leadPlansTestStops writes a project under root with two ready stories, a of no epic and b of epic b, each
// with a stop note past any grace, and a seen file whose one stopped: line is for c.
func leadPlansTestStops(t *testing.T, root string) {
	t.Helper()
	for _, s := range []string{"a", "b"} {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", s+".md"), "---\nstatus: ready\nkind: code\n---\n")
		note := filepath.Join(root, ".swarm", "reviews", s+".stop.md")
		nextTestWrite(t, note, leadPlansTestNote+"\r\n")
		leadPlansTestAge(t, note)
	}
	nextTestWrite(t, filepath.Join(root, "docs", "epics", "b.md"), "---\nstatus: active\n---\n")
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "b.md"), "---\nstatus: ready\nkind: code\nepic: b\n---\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), "held: z (why)\nstopped: c (old), exit: x\n")
}

// leadPlansTestDotNote is the real store with one more stop note in its lists, whose story has no name: the
// one note story_conductor's read fails on.
type leadPlansTestDotNote struct{ store.Files }

func (s leadPlansTestDotNote) Glob(dir, pattern string) ([]string, error) {
	got, err := s.Files.Glob(dir, pattern)
	if pattern == leadPlansNoteGlob {
		got = append(got, filepath.Join(dir, leadPlansNoteTail))
	}
	return got, err
}

// leadPlansTestStopLine is a's or b's stopped: line under root, its conductor cond.
func leadPlansTestStopLine(root, slug, cond string) string {
	return "stopped: " + slug + " (" + leadPlansTestNote + "), exit: act on its why as " + cond +
		"'s review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note " +
		filepath.Join(root, ".swarm", "reviews", slug+".stop.md")
}

// If leadPlansStops read an empty stdin as an empty herdr list, a poll with no list would report every
// note again in place of keeping the lines it had; if it read a list as no list, a note would never
// be reported; if it printed its lines after a failed story_conductor read, lead_queue would take a queue
// missing them for a good one: this goes red. Each line names its conductor.
func TestLeadPlansStopsEntry(t *testing.T) {
	t.Setenv(leadPlansStopGraceEnv, "")
	root := t.TempDir()
	leadPlansTestStops(t, root)
	c, out, errs := leadLinesTestCall(root, "", "\n")
	want := leadPlansTestStopLine(root, "a", drive.BacklogConductor(root)) + "\n" + leadPlansTestStopLine(root, "b", "conduct-b") + "\n"
	if code := leadPlansStops(c); code != 0 || out.String() != want {
		t.Errorf("leadPlansStops: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	c, out, _ = leadLinesTestCall(root, "", "")
	if code := leadPlansStops(c); code != 0 || out.String() != "stopped: c (old), exit: x\n" {
		t.Errorf("leadPlansStops with no list: exit %d, stdout %q; want the seen file's stopped: line", code, out.String())
	}
	t.Setenv(leadPlansStopGraceEnv, "1e9")
	c, out, errs = leadLinesTestCall(root, "", "\n")
	if code := leadPlansStops(c); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), leadPlansStopGraceEnv) {
		t.Errorf("leadPlansStops with a grace that is no number: exit %d, stdout %q, stderr %q; want exit 1, no line", code, out.String(), errs.String())
	}
	t.Setenv(leadPlansStopGraceEnv, "")
	nextTestWrite(t, filepath.Join(root, "docs", "stories", ".md"), "---\nstatus: ready\nkind: code\n---\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "reviews", leadPlansNoteTail), leadPlansTestNote+"\n")
	leadPlansTestAge(t, filepath.Join(root, ".swarm", "reviews", leadPlansNoteTail))
	c, out, errs = leadLinesTestCall(root, "", "\n")
	c.store = leadPlansTestDotNote{}
	if code := leadPlansStops(c); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "story_conductor  exited 2") {
		t.Errorf("leadPlansStops with a failing read: exit %d, stdout %q, stderr %q; want exit 1, no line, and why", code, out.String(), errs.String())
	}
	c, _, _ = leadLinesTestCall(root, "", "\n", "x")
	if code := leadPlansStops(c); code != exitUsage {
		t.Errorf("leadPlansStops with an argument: exit %d; want %d", code, exitUsage)
	}
}

// If leadPlansStops' wire asked herdr for its agent list again, where bash's stop_lines read the poll's
// one list, a poll would call herdr twice; if it still hid a note whose tell reached a running
// conductor, the lead would hear nothing while that conductor sat on it: this goes red. Note a's tell
// reached conduct-e, which herdr's list on stdin shows in this project's pane, and a still gets the line an
// untold note gets, with no read of conduct-e's fields through bash.
func TestLeadPlansStopsTold(t *testing.T) {
	t.Setenv(leadPlansStopGraceEnv, "")
	root := t.TempDir()
	leadPlansTestStops(t, root)
	if err := os.Remove(filepath.Join(root, ".swarm", "reviews", "b.stop.md")); err != nil {
		t.Fatal(err)
	}
	told := filepath.Join(root, ".swarm", "reviews", "a.stop.told")
	nextTestWrite(t, told, "conduct-e\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "state", "e"), "w:c conduct-e\n")
	leadPlansTestAge(t, told)
	bin := t.TempDir()
	herdrLog := filepath.Join(bin, "herdr.log")
	writeExecutable(t, filepath.Join(bin, "herdr"), "#!/bin/sh\necho \"$*\" >> '"+herdrLog+"'\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(nextEnvHerdr, nextHerdrOn)
	list := `{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}` + "\n"
	nextTestWrite(t, filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\n---\n")
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "a.md"), "---\nstatus: ready\nkind: code\nepic: e\n---\n")
	home, log := leadPlansTestLog(t, "exit 1\n")
	c, out, errs := leadLinesTestCall(root, home, list)
	want := leadPlansTestStopLine(root, "a", "conduct-e") + "\n"
	if code := leadPlansStops(c); code != 0 || out.String() != want {
		t.Errorf("leadPlansStops with a told conductor: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	if calls := leadPlansTestCalls(t, log); calls != nil {
		t.Errorf("bash was asked %q; want nothing", calls)
	}
	if calls := leadPlansTestCalls(t, herdrLog); calls != nil {
		t.Errorf("herdr was called %q; want no call: the poll's list came on stdin", calls)
	}
}

// If prs_held's Go took a PR whose stories cannot be read for one that waits on nothing, or read no
// story's costs: through money_walk, a review PR that waits on the user's merge would get a stopped:
// line, which is not the lead's: this goes red. A PR no story lists waits on nothing.
func TestLeadPlansHeld(t *testing.T) {
	root := t.TempDir()
	stories := filepath.Join(root, "docs", "stories")
	nextTestWrite(t, filepath.Join(stories, "m.md"), "---\nstatus: review\nkind: code\nprs: "+leadPlansTestURL+"\ncosts: money\n---\n")
	nextTestWrite(t, filepath.Join(stories, "f.md"), "---\nstatus: review\nkind: code\nprs: "+leadPlansTestURL+"0\n---\n")
	c, _, errs := leadLinesTestCall(root, "", "")
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := leadPlansHeld(c, w)([]string{leadPlansTestURL, leadPlansTestURL + "0", leadPlansTestURL + "9"})
	w.flush()
	if err != nil || len(got) != 3 || got[0] == "" || got[1] != "" || got[2] != "" {
		t.Errorf("held = %q, %v (stderr %q); want m's PR held, f's and an unlisted one not", got, err, errs.String())
	}
	broken := filepath.Join(stories, "x.md")
	nextTestWrite(t, broken, "---\nstatus: ready\n---\n")
	if os.Getuid() == 0 {
		return // root reads a file with no read permission
	}
	if err := os.Chmod(broken, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(broken, 0o644) })
	got, _ = leadPlansHeld(c, w)([]string{leadPlansTestURL + "0"})
	if len(got) != 1 || !strings.HasSuffix(got[0], leadPlansStuck) {
		t.Errorf("held with a story that cannot be read = %q; want the PR held, with prs_held's why", got)
	}
}

// leadPlansTestPlan writes a project under root with active epic e, an old file, whose old scope-e
// record lists survey-e and critic-e in panes w:p1 and w:p2, and both outputs written now.
func leadPlansTestPlan(t *testing.T, root string) {
	t.Helper()
	epic := filepath.Join(root, "docs", "epics", "e.md")
	nextTestWrite(t, epic, "---\nstatus: active\n---\n")
	record := filepath.Join(root, ".swarm", "state", "scope-e")
	nextTestWrite(t, record, "w:p1 survey-e\nw:p2 critic-e\n")
	leadPlansTestAge(t, epic, record)
	nextTestWrite(t, filepath.Join(root, ".swarm", "e", "survey.json"), "{}\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "e", "critic.json"), "{}\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), "")
}

// If leadPlansPlans took a missing or bad --start-grace for 0, a plan agent would be called ended the
// moment its mark was written; if label_record took another label's record for scope-e's, or left its
// overflow's out, the plan would wait on agents that are not its own, or miss its own: this goes red.
func TestLeadPlansPlansEntry(t *testing.T) {
	root := t.TempDir()
	leadPlansTestPlan(t, root)
	for _, args := range [][]string{nil, {leadPlansGraceFlag}, {leadPlansGraceFlag, "10m"}, {"--grace", "600"}} {
		c, out, _ := leadLinesTestCall(root, "", "\n", args...)
		if code := leadPlansPlans(c); code != exitUsage || out.Len() != 0 {
			t.Errorf("leadPlansPlans %q: exit %d, stdout %q; want %d and no line", args, code, out.String(), exitUsage)
		}
	}
	c, out, errs := leadLinesTestCall(root, "", "\n", leadPlansGraceFlag, "600")
	want := "planned: e (survey, critic done), exit: /swarm-dev:plan-epic e\n"
	if code := leadPlansPlans(c); code != 0 || out.String() != want {
		t.Errorf("leadPlansPlans: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	// scope-e-x is epic e-x's, whose agent reads no output of e's; scope-e-2 is e's own overflow.
	other := filepath.Join(root, ".swarm", "state", "scope-e-x")
	nextTestWrite(t, other, "w:p3 build-e\n")
	leadPlansTestAge(t, other)
	c, out, _ = leadLinesTestCall(root, "", "\n", leadPlansGraceFlag, "600")
	if code := leadPlansPlans(c); code != 0 || out.String() != want {
		t.Errorf("leadPlansPlans with another label's record: exit %d, stdout %q; want %q", code, out.String(), want)
	}
	overflow := filepath.Join(root, ".swarm", "state", "scope-e-2")
	if err := os.Rename(other, overflow); err != nil {
		t.Fatal(err)
	}
	c, out, _ = leadLinesTestCall(root, "", "\n", leadPlansGraceFlag, "600")
	if code := leadPlansPlans(c); code != 0 || out.String() == want {
		t.Errorf("leadPlansPlans with its overflow's record: exit %d, stdout %q; want build-e's output waited for", code, out.String())
	}
}

// If _plan-lines took a plan's agents from its tab record alone, an agent whose start failed, its pane then
// pruned from the record by a sibling's start, would never be missed, and its plan would wait for good:
// this goes red.
func TestLeadPlansPlansPruned(t *testing.T) {
	root := t.TempDir()
	leadPlansTestPlan(t, root)
	nextTestWrite(t, filepath.Join(root, ".swarm", "state", "scope-e"), "w:p9 survey-e\n")
	if err := os.Remove(filepath.Join(root, ".swarm", "e", "critic.json")); err != nil {
		t.Fatal(err)
	}
	mark := filepath.Join(root, ".swarm", "e", "started", "critic")
	nextTestWrite(t, mark, "")
	started := time.Now().Add(-30 * time.Minute) // newer than the epic, past the grace below
	if err := os.Chtimes(mark, started, started); err != nil {
		t.Fatal(err)
	}
	c, out, errs := leadLinesTestCall(root, "", noAgentTestList, leadPlansGraceFlag, "600")
	want := "plan-missing: e critic ended without its output, exit: /swarm-dev:plan-epic e (it starts that agent again)\n"
	if code := leadPlansPlans(c); code != 0 || out.String() != want {
		t.Errorf("_plan-lines with a mark no record names: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
}

// If _plan-lines were handed the wrong worktree, session log, seen file, grace or board place, a plan already in
// its board PR would be reported again, or a planner that still works, or that only a hung herdr hides, would be
// called dead: this goes red. internal/prqueue's tests hold the rules.
func TestLeadPlansPlansReads(t *testing.T) {
	root := filepath.Join(t.TempDir(), "p")
	leadPlansTestPlan(t, root)
	plans := func(why, list, grace, want string) {
		t.Helper()
		c, out, errs := leadLinesTestCall(root, "", list, leadPlansGraceFlag, grace)
		c.frame.boardInRepo = true
		c.frame.agentsLog, c.frame.claudeProjects = filepath.Join(root, ".swarm", "agents.tsv"), filepath.Join(root, "claude")
		c.frame.settings = append(c.frame.settings, setting{key: stallMinutesKey, value: "30"})
		if code := leadPlansPlans(c); code != 0 || out.String() != want {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 0 and %q", why, code, out.String(), errs.String(), want)
		}
	}
	nextTestWrite(t, filepath.Join(noAgentTestWorktree(root, "_board-scope-e"), "f"), "")
	plans("a finished plan whose board PR's worktree is there", noAgentTestList, "600", "")

	if err := os.Remove(filepath.Join(root, ".swarm", "e", "critic.json")); err != nil {
		t.Fatal(err)
	}
	mark := filepath.Join(root, ".swarm", "e", "started", "critic-e")
	nextTestWrite(t, mark, "")
	started := time.Now().Add(-30 * time.Minute)
	if err := os.Chtimes(mark, started, started); err != nil {
		t.Fatal(err)
	}
	const (
		idle    = `{"result":{"agents":[{"name":"critic-e","agent_status":"idle","pane_id":"w:p2"}]}}`
		missing = "plan-missing: e critic ended without its output, exit: /swarm-dev:plan-epic e (it starts that agent again)\n"
	)
	plans("a critic idle with no output", idle, "600", missing)
	plans("the same inside the grace", idle, "3600", "")
	nextTestWrite(t, filepath.Join(root, ".swarm", "agents.tsv"), "2026-12-01\tcritic\tcritic-e\tclaude\topus\thigh\ts1\n")
	nextTestWrite(t, filepath.Join(root, "claude", "p", "s1.jsonl"), `{"type":"user","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+
		`","message":{"content":[{"type":"tool_result","content":"started"}]},"toolUseResult":{"backgroundTaskId":"b1"}}`+"\n")
	plans("a critic idle over a background task", idle, "600", "")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), missing)
	plans("a poll with no herdr list keeps the line it had", "", "600", missing)

	// A board in the repo dates an HLD's plan by its base-rev; its file is newer than the plan's output here.
	base := filepath.Join(root, ".swarm", "h", "base-rev")
	nextTestWrite(t, base, "0123abc\n")
	leadPlansTestAge(t, base)
	nextTestWrite(t, filepath.Join(root, ".swarm", "state", "plan-h"), "w:p3 hld-lead\n")
	output := filepath.Join(root, ".swarm", "h", "hld-lead.json")
	nextTestWrite(t, output, "{}\n")
	if err := os.Chtimes(output, started, started); err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, filepath.Join(root, "docs", "hld", "h.md"), "---\nstatus: agreed\n---\n")
	plans("an HLD's finished plan", idle, "600", "planned: h (hld-lead done), exit: /swarm-dev:plan-hld h\n")
}

// If a start of a plan's agent left its mark in another project's folder, or none, _plan-lines would never miss
// the agent once its pane is gone: this goes red. herdr opens no pane here, so the start fails after its mark.
func TestLeadPlansStartMarks(t *testing.T) {
	root := movedReportsRoot(t)
	p := root + "/p"
	tellWrite(t, p+"/.claude/swarm/config", "")
	tellWrite(t, p+"/docs/epics/e.md", "---\nstatus: active\n---\n")
	tellWrite(t, root+"/brief.md", "brief\n")
	movedReportsGit(t, p, "init", "-q")
	if err := os.MkdirAll(root+"/bin", 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, root+"/bin/herdr", "#!/bin/sh\n[ \"$1 $2\" = \"agent list\" ] || exit 1\necho '"+noAgentTestList+"'\n")
	code, out := movedReportsRun(t, p, movedReportsEnv(t, root, "HERDR_ENV=1", "HERDR_WORKSPACE_ID=w"), agentEntry, "scope-e", "critic-e", p, "codex", root+"/brief.md")
	if code == 0 {
		t.Errorf("a start with no pane exited 0, saying\n%s", out)
	}
	if _, err := os.Stat(p + "/.swarm/e/started/critic-e"); err != nil {
		t.Errorf("the start left no mark: %v; it said\n%s", err, out)
	}
}
