package main

// These tests check the wiring of _stop-lines and _plan-lines: the stop grace read from the
// environment, the one bridge read of story_conductor and of label_record a run makes, the herdr list
// on stdin (an empty stdin is a poll with no list), prs_held for costs_tag, and that a failed bridge
// read fails the entry with no line. The rules themselves are internal/prqueue's, whose tests replay
// what bash printed; tests/plan_lines_test.sh, tests/review_handoff_gaps_test.sh and
// tests/events_tail_lead_test.sh drive the entries through wait --lead.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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

// If StopLines' story_conductor questions each started a bash, a poll with many stop notes would
// start one bash a note; if a failed read were taken for an answer, a stopped: line would name no
// conductor: this goes red. The first question reads every slug at once, a slug the first read did
// not have is asked alone, and a failed read answers "", keeps its error and asks no more.
func TestLeadPlansConductorReadOnce(t *testing.T) {
	r := &leadLinesTestRunner{answers: []string{
		"conductor\ta\tconduct-e\nconductor\tb\tconduct-backlog\n",
		"conductor\tc\tconduct-f\n",
	}}
	q := &leadPlansReads{run: r.run, slugs: func() []string { return []string{"a", "b"} }}
	if q.conductor("b") != "conduct-backlog" || q.conductor("a") != "conduct-e" {
		t.Errorf("conductors of a and b = %q; want conduct-e and conduct-backlog", q.got)
	}
	if len(r.runs) != 1 || !slices.Equal(r.runs[0], []string{leadReadsConductorKind, "a", "b"}) {
		t.Errorf("runs %q; want one, asking for both slugs", r.runs)
	}
	if q.conductor("c") != "conduct-f" || len(r.runs) != 2 || !slices.Equal(r.runs[1], []string{leadReadsConductorKind, "c"}) {
		t.Errorf("a slug the first read did not have: runs %q; want a second asking for it alone", r.runs)
	}
	if q.conductor("d") != "" || q.err == nil {
		t.Errorf("a failed read answered, or kept no error (%v)", q.err)
	}
	q.conductor("e")
	if len(r.runs) != 3 {
		t.Errorf("after a failed read the conductors ran %d times; want no more than 3", len(r.runs))
	}
}

// If PlanLines' label_record questions each started a bash, a plan swarm with overflow tabs would
// start one bash a record; if the first read asked about another label's records (scope-ex for
// scope-e) or a folder, it would read files PlanLines never asks about; if a failed read were taken
// for an answer, a record would be read or left out on a read that said nothing: this goes red.
func TestLeadPlansRecordsReadOnce(t *testing.T) {
	st := "/p/.swarm/state"
	r := &leadLinesTestRunner{answers: []string{
		"label-record\t" + st + "/scope-e\t0\nlabel-record\t" + st + "/scope-e-2\t0\nlabel-record\t" + st + "/scope-e-x\t1\n",
		"label-record\t" + st + "/scope-e-9\t0\n",
	}}
	dir := st + "/scope-e-dir"
	q := &leadPlansRecords{run: r.run, state: st, file: func(p string) bool { return p != dir },
		list: func() []string {
			return []string{st + "/plan-h", st + "/scope-e", st + "/scope-e-2", dir, st + "/scope-e-x", st + "/scope-ex"}
		}}
	if !q.of(st+"/scope-e-2", "scope-e") || q.of(st+"/scope-e-x", "scope-e") || !q.of(st+"/scope-e", "scope-e") {
		t.Errorf("records of scope-e = %v; want scope-e and scope-e-2 its own, scope-e-x not", q.got)
	}
	want := []string{leadReadsLabelRecordKind, "scope-e", st + "/scope-e", st + "/scope-e-2", st + "/scope-e-x"}
	if len(r.runs) != 1 || !slices.Equal(r.runs[0], want) {
		t.Errorf("runs %q; want one: %q", r.runs, want)
	}
	if !q.of(st+"/scope-e-9", "scope-e") || len(r.runs) != 2 || !slices.Equal(r.runs[1], []string{leadReadsLabelRecordKind, "scope-e", st + "/scope-e-9"}) {
		t.Errorf("a file the first read did not have: runs %q; want a second asking for it alone", r.runs)
	}
	if q.of(st+"/plan-h", "plan-h") || q.err == nil {
		t.Errorf("a failed read answered, or kept no error (%v)", q.err)
	}
	q.of(st+"/scope-f", "scope-f")
	if len(r.runs) != 3 {
		t.Errorf("after a failed read the records ran %d times; want no more than 3", len(r.runs))
	}
}

// leadPlansTestStops writes a project under root with two ready stories, a and b, each with a stop
// note past any grace, and a seen file whose one stopped: line is for c.
func leadPlansTestStops(t *testing.T, root string) {
	t.Helper()
	for _, s := range []string{"a", "b"} {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", s+".md"), "---\nstatus: ready\nkind: code\n---\n")
		note := filepath.Join(root, ".swarm", "reviews", s+".stop.md")
		nextTestWrite(t, note, leadPlansTestNote+"\r\n")
		leadPlansTestAge(t, note)
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), "held: z (why)\nstopped: c (old), exit: x\n")
}

// leadPlansTestStopLine is a's or b's stopped: line under root, its conductor cond.
func leadPlansTestStopLine(root, slug, cond string) string {
	return "stopped: " + slug + " (" + leadPlansTestNote + "), exit: act on its why as " + cond +
		"'s review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note " +
		filepath.Join(root, ".swarm", "reviews", slug+".stop.md")
}

// If _stop-lines read an empty stdin as an empty herdr list, a poll with no list would report every
// note again in place of keeping the lines it had; if it read a list as no list, a note would never
// be reported; if it asked story_conductor a bash a note, or printed its lines after a failed read,
// lead_queue would take a queue missing them for a good one: this goes red. Each line names its
// conductor, read in one bash start.
func TestLeadPlansStopsEntry(t *testing.T) {
	t.Setenv(leadPlansStopGraceEnv, "")
	root := t.TempDir()
	leadPlansTestStops(t, root)
	home, log := leadPlansTestLog(t, `[ "$1 $2" = "_lead-reads conductor" ] || exit 1
shift 2; for s; do printf 'conductor\t%s\tconduct-%s\n' "${s}" "${s}"; done
`)
	c, out, errs := leadLinesTestCall(root, home, "\n")
	want := leadPlansTestStopLine(root, "a", "conduct-a") + "\n" + leadPlansTestStopLine(root, "b", "conduct-b") + "\n"
	if code := leadPlansStops(c); code != 0 || out.String() != want {
		t.Errorf("_stop-lines: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	if calls := leadPlansTestCalls(t, log); !slices.Equal(calls, []string{"_lead-reads conductor a b"}) {
		t.Errorf("bridge calls %q; want one for both notes", calls)
	}
	c, out, _ = leadLinesTestCall(root, home, "")
	if code := leadPlansStops(c); code != 0 || out.String() != "stopped: c (old), exit: x\n" {
		t.Errorf("_stop-lines with no list: exit %d, stdout %q; want the seen file's stopped: line", code, out.String())
	}
	t.Setenv(leadPlansStopGraceEnv, "1e9")
	c, out, errs = leadLinesTestCall(root, home, "\n")
	if code := leadPlansStops(c); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), leadPlansStopGraceEnv) {
		t.Errorf("_stop-lines with a grace that is no number: exit %d, stdout %q, stderr %q; want exit 1, no line", code, out.String(), errs.String())
	}
	t.Setenv(leadPlansStopGraceEnv, "")
	home = leadLinesTestHome(t, "echo 'stub: made to fail' >&2; exit 1\n")
	c, out, errs = leadLinesTestCall(root, home, "\n")
	if code := leadPlansStops(c); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "_lead-reads conductor exited 1") {
		t.Errorf("_stop-lines with a failing read: exit %d, stdout %q, stderr %q; want exit 1, no line, and why", code, out.String(), errs.String())
	}
	c, _, _ = leadLinesTestCall(root, home, "\n", "x")
	if code := leadPlansStops(c); code != exitUsage {
		t.Errorf("_stop-lines with an argument: exit %d; want %d", code, exitUsage)
	}
}

// If _stop-lines' wire asked herdr for its agent list again, where bash's stop_lines read the poll's
// one list, a poll would call herdr twice; if it still hid a note whose tell reached a running
// conductor, the lead would hear nothing while that conductor sat on it; if it took a failed read for
// an answer, a line would name no conductor: this goes red. Note a's tell reached conduct-e, which
// herdr's list on stdin shows in this project's pane, and a still gets the line an untold note gets,
// its conductor from one _lead-reads conductor read and no read of conduct-e's fields.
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
	nextTestWrite(t, filepath.Join(bin, "herdr"), "#!/bin/sh\necho \"$*\" >> '"+herdrLog+"'\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin, "herdr"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(nextEnvHerdr, nextHerdrOn)
	list := `{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}` + "\n"
	home, log := leadPlansTestLog(t, `case "$1 $2" in
"_lead-reads conductor") shift 2; for s; do printf 'conductor\t%s\tconduct-e\n' "${s}"; done ;;
"_next-reads fields") printf 'own\tw:c\nname\t%s\npane\t\nstatus\t\nepic\te\n' "$3" ;;
*) exit 1 ;;
esac
`)
	c, out, errs := leadLinesTestCall(root, home, list)
	want := leadPlansTestStopLine(root, "a", "conduct-e") + "\n"
	if code := leadPlansStops(c); code != 0 || out.String() != want {
		t.Errorf("_stop-lines with a told conductor: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	if calls := leadPlansTestCalls(t, log); !slices.Equal(calls, []string{"_lead-reads conductor a"}) {
		t.Errorf("bridge calls %q; want one conductor read of a", calls)
	}
	if calls := leadPlansTestCalls(t, herdrLog); calls != nil {
		t.Errorf("herdr was called %q; want no call: the poll's list came on stdin", calls)
	}
	home = leadLinesTestHome(t, "exit 1\n")
	c, out, _ = leadLinesTestCall(root, home, list)
	if code := leadPlansStops(c); code != 1 || out.Len() != 0 {
		t.Errorf("_stop-lines with a failing story_conductor read: exit %d, stdout %q; want exit 1 and no line", code, out.String())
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

// If _plan-lines took a missing or bad --start-grace for 0, a plan agent would be called ended the
// moment its mark was written; if it asked label_record a bash a record, or printed its lines after a
// failed read, lead_queue would take a queue missing them for a good one: this goes red.
func TestLeadPlansPlansEntry(t *testing.T) {
	root := t.TempDir()
	leadPlansTestPlan(t, root)
	for _, args := range [][]string{nil, {leadPlansGraceFlag}, {leadPlansGraceFlag, "10m"}, {"--grace", "600"}} {
		c, out, _ := leadLinesTestCall(root, "", "\n", args...)
		if code := leadPlansPlans(c); code != exitUsage || out.Len() != 0 {
			t.Errorf("_plan-lines %q: exit %d, stdout %q; want %d and no line", args, code, out.String(), exitUsage)
		}
	}
	home, log := leadPlansTestLog(t, `[ "$1 $2" = "_lead-reads label-record" ] || exit 1
shift 3; for f; do printf 'label-record\t%s\t0\n' "${f}"; done
`)
	c, out, errs := leadLinesTestCall(root, home, "\n", leadPlansGraceFlag, "600")
	want := "planned: e (survey, critic done), exit: /swarm-dev:plan-epic e\n"
	if code := leadPlansPlans(c); code != 0 || out.String() != want {
		t.Errorf("_plan-lines: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	if calls := leadPlansTestCalls(t, log); !slices.Equal(calls, []string{"_lead-reads label-record scope-e " + filepath.Join(root, ".swarm", "state", "scope-e")}) {
		t.Errorf("bridge calls %q; want one for scope-e's record", calls)
	}
	home = leadLinesTestHome(t, "echo 'stub: made to fail' >&2; exit 1\n")
	c, out, errs = leadLinesTestCall(root, home, "\n", leadPlansGraceFlag, "600")
	if code := leadPlansPlans(c); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "_lead-reads label-record exited 1") {
		t.Errorf("_plan-lines with a failing read: exit %d, stdout %q, stderr %q; want exit 1, no line, and why", code, out.String(), errs.String())
	}
}
