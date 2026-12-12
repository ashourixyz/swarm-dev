package main

// These tests check the wiring of _no-agent-lines, _no-agent-exit, _no-agent-granted,
// _review-restart-try and _unsent-lines: their arguments, record's events.tsv line, the bridge reads and
// what a failed one does, and stderr in bash's order. The rules themselves are internal/noagent's and
// internal/leadagents', whose tests replay what bash printed; tests/no_agent_test.sh,
// tests/wait_lead_lines_test.sh, tests/unsent_brief_test.sh and tests/events_tail_lead_test.sh drive the
// entries through wait --lead, status and next.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// noAgentTestStarts is bin/lib/lifecycle.sh's NO_AGENT_STARTS, and noAgentTestAsks its NO_AGENT_ASKS.
const (
	noAgentTestStarts = "story escalate agent step-up _step-up restart review-agent"
	noAgentTestAsks   = "tell story review-agent step-up _step-up restart agent"
)

// noAgentTestList is herdr's agent list with no agent in it.
const noAgentTestList = `{"result":{"agents":[]}}`

// noAgentTestProject is a git project under a new folder, its board at docs, with a ready code story for
// each slug whose builder started (an ok story line in events.tsv) and has no pane now, and the
// project's root.
func noAgentTestProject(t *testing.T, slugs ...string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	for _, s := range slugs {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", s+".md"), "---\nkind: code\nstatus: ready\n---\n\n# "+s+"\n")
		log.WriteString("2026-12-01T00:00:00Z\tstory\t" + s + "\t-\tok\n")
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"), log.String())
	return root
}

// noAgentTestCall is a call of entry with args in the project at root, with a plugin root at home, the
// no-agent frame constants and stdin as its stdin.
func noAgentTestCall(root, home, stdin string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	c, out, errs := leadLinesTestCall(root, home, stdin, args...)
	c.frame.noAgentStarts = noAgentTestStarts
	return c, out, errs
}

// noAgentTestLinesArgs is _no-agent-lines' arguments for a poll whose herdr list answered, with own
// panes p1, then extra.
func noAgentTestLinesArgs(extra ...string) []string {
	return append([]string{noAgentListed, "p1", noAgentTestAsks, "3"}, extra...)
}

// If record were taken from any fifth word, if <listed> read a value other than 1 as a list, or if the
// panes or asks were not split into words, a poll would write events, report on no list, or match no
// pane: this goes red.
func TestNoAgentLinesQuery(t *testing.T) {
	q, err := noAgentLinesQuery([]string{"1", "w:p1\nw:p2", "tell story", "3", "record"})
	if err != nil || !q.Listed || !q.Record || q.PerReview != 3 || strings.Join(q.Own, ",") != "w:p1,w:p2" || strings.Join(q.Asks, ",") != "tell,story" {
		t.Errorf("a record run's query = %+v, %v", q, err)
	}
	for _, listed := range []string{"0", ""} {
		if q, err := noAgentLinesQuery([]string{listed, "", "tell", "3"}); err != nil || q.Listed || q.Record {
			t.Errorf("<listed> %q: query %+v, %v; want no list, no record", listed, q, err)
		}
	}
	for _, bad := range [][]string{
		{"1", "", "tell", "3", "recorded"}, {"1", "", "tell", "3", "record", "x"}, {"1", "", "tell"},
		{"yes", "", "tell", "3"}, {"1", "", "tell", "three"}, {"1", "", "tell", "-1"},
	} {
		if _, err := noAgentLinesQuery(bad); err == nil {
			t.Errorf("arguments %q gave no error", bad)
		}
	}
}

// If _no-agent-lines ignored record, a builder gone with no event would never get its no-agent
// events.tsv line, and so never its no-agent: line; if it wrote one without record, status and next
// would write events: this goes red. With record the first run writes the line and prints nothing, and
// the next prints the story's line, its restart exit read through the builder-model bridge.
func TestNoAgentLinesRecord(t *testing.T) {
	root := noAgentTestProject(t, "nat-rec")
	if err := os.MkdirAll(noAgentTestWorktree(root, "nat-rec"), 0o755); err != nil {
		t.Fatal(err)
	}
	home := leadLinesTestHome(t, `[ "$1 $2" = "_lead-reads builder-model" ] && printf 'builder-model\t%s\topus\n' "$3" && exit 0
exit 1`)
	log := filepath.Join(root, ".swarm", "events.tsv")
	before, _ := os.ReadFile(log)
	c, out, _ := noAgentTestCall(root, home, noAgentTestList, noAgentTestLinesArgs()...)
	if code := noAgentLinesCmd(c); code != 0 || out.String() != "" {
		t.Errorf("a run with no record: exit %d, printed %q; want 0 and nothing", code, out.String())
	}
	if after, _ := os.ReadFile(log); string(after) != string(before) {
		t.Errorf("a run with no record wrote events.tsv:\n%s", after)
	}
	c, out, _ = noAgentTestCall(root, home, noAgentTestList, noAgentTestLinesArgs(noAgentRecordArg)...)
	if code := noAgentLinesCmd(c); code != 0 || out.String() != "" {
		t.Errorf("the first record run: exit %d, printed %q; want 0 and nothing", code, out.String())
	}
	after, _ := os.ReadFile(log)
	added := strings.TrimPrefix(string(after), string(before))
	if f := strings.Split(strings.TrimSuffix(added, "\n"), "\t"); len(f) != 5 || f[1] != noAgentEvent || f[2] != "nat-rec" || f[4] != "ok" {
		t.Errorf("the first record run added %q; want one no-agent nat-rec ok line", added)
	}
	c, out, _ = noAgentTestCall(root, home, noAgentTestList, noAgentTestLinesArgs(noAgentRecordArg)...)
	want := "no-agent: nat-rec, exit: swarm.sh restart nat-rec, or swarm.sh hold nat-rec <reason>\n"
	if code := noAgentLinesCmd(c); code != 0 || out.String() != want {
		t.Errorf("the second record run: exit %d, printed %q; want 0 and %q", code, out.String(), want)
	}
}

// noAgentTestWorktree is where worktree_for puts slug's worktree for the project at root.
func noAgentTestWorktree(root, slug string) string {
	return filepath.Join(filepath.Dir(root), filepath.Base(root)+"-wt", slug)
}

// noAgentTestNoted is a project whose story nat-b has a no-agent line on record, so a poll prints its
// no-agent: line and asks builder_model for its exit.
func noAgentTestNoted(t *testing.T) string {
	t.Helper()
	root := noAgentTestProject(t, "nat-b")
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"),
		"2026-12-01T00:00:00Z\tstory\tnat-b\t-\tok\n2026-12-01T00:00:01Z\tno-agent\tnat-b\t-\tok\n")
	return root
}

// If a bridge read that failed were taken for an answer, a poll would print a line built on a read that
// said nothing, or say nothing of why its lines went: this goes red. The run could not check: it prints
// no line, names the read on stderr and exits 2.
func TestNoAgentLinesBridgeFails(t *testing.T) {
	root := noAgentTestNoted(t)
	c, out, errs := noAgentTestCall(root, leadLinesTestHome(t, "exit 1"), noAgentTestList, noAgentTestLinesArgs()...)
	if code := noAgentLinesCmd(c); code != noAgentUnchecked || out.String() != "" {
		t.Errorf("a failed builder-model read: exit %d, printed %q; want %d and nothing", code, out.String(), noAgentUnchecked)
	}
	if !strings.Contains(errs.String(), noAgentLinesEntry+": _lead-reads "+leadReadsModelKind) {
		t.Errorf("stderr %q does not name the failed builder-model read", errs.String())
	}
	c, out, _ = noAgentTestCall(root, "", noAgentTestList, noAgentUnlisted, "", noAgentTestAsks, "3")
	if code := noAgentLinesCmd(c); code != noAgentUnchecked || out.String() != "" {
		t.Errorf("no herdr list: exit %d, printed %q; want %d and nothing", code, out.String(), noAgentUnchecked)
	}
	c, _, _ = noAgentTestCall(root, "", noAgentTestList, "1", "", noAgentTestAsks)
	if code := noAgentLinesCmd(c); code != exitUsage {
		t.Errorf("three arguments: exit %d; want %d", code, exitUsage)
	}
}

// If the reads after stories_fm wrote stderr as they ran, a poll's warnings would come before
// stories_fm's, unlike bash's no_agent_lines, whose first read is stories_fm: this goes red.
func TestNoAgentLinesStderrOrder(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads a file with no read permission")
	}
	root := noAgentTestNoted(t)
	locked := filepath.Join(root, "docs", "stories", "nat-locked.md")
	nextTestWrite(t, locked, "---\nstatus: ready\n---\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	home := leadLinesTestHome(t, `echo "the bridge says" >&2; printf 'builder-model\t%s\t\n' "$3"`)
	c, out, errs := noAgentTestCall(root, home, noAgentTestList, noAgentTestLinesArgs()...)
	if code := noAgentLinesCmd(c); code != 0 || out.String() != "no-agent: nat-b, exit: swarm.sh hold nat-b <reason>\n" {
		t.Errorf("exit %d, printed %q; want 0 and nat-b's hold exit", code, out.String())
	}
	cannot, bridge := strings.Index(errs.String(), "swarm: cannot read "+locked), strings.Index(errs.String(), "the bridge says")
	if cannot < 0 || bridge < 0 || cannot > bridge {
		t.Errorf("stderr %q: want stories_fm's cannot read line, then the bridge's", errs.String())
	}
}

// If _no-agent-exit took a failed builder_model read for a builder on record, or said nothing of it,
// the lead would be told to restart a story with no builder, or not know why only the hold is offered:
// this goes red. A read that fails reads as no value, so the exit is the hold alone, and stderr names it.
func TestNoAgentExitFailedRead(t *testing.T) {
	root := noAgentTestProject(t, "nat-x")
	if err := os.MkdirAll(noAgentTestWorktree(root, "nat-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, out, errs := noAgentTestCall(root, leadLinesTestHome(t, "exit 1"), "", "nat-x")
	if code := noAgentExitCmd(c); code != 0 || out.String() != "swarm.sh hold nat-x <reason>\n" {
		t.Errorf("a failed builder-model read: exit %d, printed %q; want 0 and the hold alone", code, out.String())
	}
	if !strings.Contains(errs.String(), noAgentExitEntry+": _lead-reads "+leadReadsModelKind) || !strings.Contains(errs.String(), "read as no value") {
		t.Errorf("stderr %q does not say the builder-model read failed and was read as no value", errs.String())
	}
	home := leadLinesTestHome(t, `printf 'builder-model\t%s\topus\n' "$3"`)
	c, out, _ = noAgentTestCall(root, home, "", "nat-x")
	if code := noAgentExitCmd(c); code != 0 || out.String() != "swarm.sh restart nat-x, or swarm.sh hold nat-x <reason>\n" {
		t.Errorf("a builder on record: exit %d, printed %q; want 0 and the restart exit", code, out.String())
	}
}

// If _no-agent-granted answered from anything but the agreed HLD's merge grant, a review agent gone under
// merge = human would hand its PR to the user, or leave it with no one to act: this goes red.
func TestNoAgentGranted(t *testing.T) {
	root := noAgentTestProject(t)
	docs := filepath.Join(root, "docs")
	nextTestWrite(t, filepath.Join(docs, "hld", "h.md"), "---\nstatus: agreed\ngrants: [merge]\n---\n\n# h\n")
	nextTestWrite(t, filepath.Join(docs, "hld", "g.md"), "---\nstatus: agreed\ngrants: [epics]\n---\n\n# g\n")
	nextTestWrite(t, filepath.Join(docs, "epics", "e.md"), "---\nstatus: active\nhld: h\n---\n\n# e\n")
	nextTestWrite(t, filepath.Join(docs, "epics", "f.md"), "---\nstatus: active\nhld: g\n---\n\n# f\n")
	for slug, want := range map[string]int{"nat-ge": 0, "nat-gf": noAgentNotGranted, "nat-gn": noAgentNotGranted} {
		epic := map[string]string{"nat-ge": "e", "nat-gf": "f"}[slug]
		nextTestWrite(t, filepath.Join(docs, "stories", slug+".md"), "---\nstatus: review\nepic: "+epic+"\n---\n")
		c, _, _ := noAgentTestCall(root, "", "", slug)
		if code := noAgentGrantedCmd(c); code != want {
			t.Errorf("%s: exit %d; want %d", slug, code, want)
		}
	}
	c, _, _ := noAgentTestCall(root, "", "", "nat-ge", "nat-gf")
	if code := noAgentGrantedCmd(c); code != exitUsage {
		t.Errorf("two slugs: exit %d; want %d", code, exitUsage)
	}
}

// If _review-restart-try read its tries from anything but its argument, or printed a line for a log it
// could not read, wait --lead would restart a review past its tries, or on a read that said nothing:
// this goes red.
func TestNoAgentTry(t *testing.T) {
	root := noAgentTestProject(t)
	log := filepath.Join(root, ".swarm", "events.tsv")
	nextTestWrite(t, log, "2026-12-01T00:00:00Z\treview-agent:try\tnat-t\t-\t(try 1 of 3) started\n"+
		"2026-12-01T00:00:01Z\treview-agent\tnat-t\t-\treview-agent: review-nat-t did not start (try 1 of 3)\n")
	for perReview, want := range map[string]string{"3": "restart 2\n", "1": ""} {
		c, out, _ := noAgentTestCall(root, "", "", "nat-t", perReview)
		if code := noAgentTryCmd(c); code != 0 || out.String() != want {
			t.Errorf("%s tries a review: exit %d, printed %q; want 0 and %q", perReview, code, out.String(), want)
		}
	}
	c, _, _ := noAgentTestCall(root, "", "", "nat-t", "three")
	if code := noAgentTryCmd(c); code != exitUsage {
		t.Errorf("a count that is no number: exit %d; want %d", code, exitUsage)
	}
	if os.Getuid() == 0 {
		return // root reads a file with no read permission
	}
	if err := os.Chmod(log, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(log, 0o644) })
	c, out, errs := noAgentTestCall(root, "", "", "nat-t", "3")
	if code := noAgentTryCmd(c); code != 1 || out.String() != "" || !strings.Contains(errs.String(), log) {
		t.Errorf("an events.tsv it cannot read: exit %d, printed %q, said %q; want 1, nothing, and the log named", code, out.String(), errs.String())
	}
}

// If _unsent-lines printed with no herdr list, or a ready builder's exit were not _no-agent-exit's, the
// lead would be sent to close a pane on a poll that read none, or told to restart with no builder on
// record: this goes red.
func TestNoAgentUnsent(t *testing.T) {
	root := noAgentTestProject(t, "nat-u")
	nextTestWrite(t, filepath.Join(root, ".swarm", "briefs", "nat-u.unsent"), "nat-u w:p1 builder\npid 1\n")
	home := leadLinesTestHome(t, `printf 'builder-model\t%s\t\n' "$3"`)
	c, out, _ := noAgentTestCall(root, home, "", noAgentListed)
	want := "unsent brief: nat-u, exit: herdr pane close w:p1 then swarm.sh hold nat-u <reason>\n"
	if code := noAgentUnsentCmd(c); code != 0 || out.String() != want {
		t.Errorf("a ready builder's marker: exit %d, printed %q; want 0 and %q", code, out.String(), want)
	}
	c, out, _ = noAgentTestCall(root, home, "", noAgentUnlisted)
	if code := noAgentUnsentCmd(c); code != 0 || out.String() != "" {
		t.Errorf("no herdr list: exit %d, printed %q; want 0 and nothing", code, out.String())
	}
	c, _, _ = noAgentTestCall(root, home, "", "yes")
	if code := noAgentUnsentCmd(c); code != exitUsage {
		t.Errorf("a <listed> of yes: exit %d; want %d", code, exitUsage)
	}
}
