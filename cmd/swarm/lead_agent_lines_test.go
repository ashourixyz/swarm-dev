package main

// These tests check the wiring of leadAgentLinesReportedRun, leadAgentLinesSignRun and leadAgentLinesRestackRun: the count
// agent_work_left gives, list_field's pane over the poll's herdr list, an empty stdin as a poll with no
// list, LEAD_PRS_AT from leadAgentLinesRestackRun' argument, and each run's refusals. The rules themselves are
// internal/leadagents', whose tests replay what bash printed; tests/diff_fixtures_lead_stuck.sh compares
// the lines through wait --lead against the bash, and tests/stacked_restack_test.sh drives the restack: lines.

import (
	"os"
	"path/filepath"
	"testing"
)

// The PRs and heads of the restack case: a parent's PR, its stacked child's, and two heads of the child's.
const (
	leadAgentLinesTestParent = "https://github.com/lal-go/r/pull/1"
	leadAgentLinesTestChild  = "https://github.com/lal-go/r/pull/2"
	leadAgentLinesTestHead1  = "1111111111111111111111111111111111111111"
	leadAgentLinesTestHead2  = "2222222222222222222222222222222222222222"
)

// leadAgentLinesTestSign is the sign-blocked: line for builder b.
const leadAgentLinesTestSign = "sign-blocked: b (their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each"

// leadAgentLinesTestRead is the file's text, "" when it cannot be read.
func leadAgentLinesTestRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// If the count were AgentWorkLeft's yes or no in place of AgentWorkCount's number, the line would say 1
// story for an epic with two still an agent's; if an argument were taken, a typo would read as a poll:
// this goes red.
func TestLeadAgentLinesReportedEntry(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\n---\n")
	for _, s := range []string{"a", "b"} {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", s+".md"), "---\nkind: code\nstatus: ready\nepic: e\n---\n")
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "conduct-e.report.md"), "# report\n")
	c, out, errs := leadLinesTestCall(root, t.TempDir(), "")
	if code := leadAgentLinesReportedRun(c); code != 0 || out.String() != "reported: e (2 stories still an agent's), exit: swarm.sh conduct e\n" {
		t.Errorf("leadAgentLinesReportedRun = %d, printed %q (stderr %q)", code, out.String(), errs.String())
	}
	c, out, _ = leadLinesTestCall(root, t.TempDir(), "", "e")
	if code := leadAgentLinesReportedRun(c); code != exitUsage || out.Len() != 0 {
		t.Errorf("leadAgentLinesReportedRun e = %d, printed %q; want %d and nothing", code, out.String(), exitUsage)
	}
}

// If an empty stdin read as a list, a poll with no herdr list would drop the sign-blocked: line the last
// poll saw and wake the lead with it again on the next; if a list read as none, a builder no longer
// listed would stay on the line: this goes red.
func TestLeadAgentLinesSignEntry(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"),
		"2026-12-01T00:00:00Z\tincident\tb\tw:b\tsign-blocked: b (unsigned work since 2026-12-01T00:00:00Z)\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), leadAgentLinesTestSign+"\n")
	for _, c := range []struct{ stdin, want string }{
		{"", leadAgentLinesTestSign + "\n"},
		{`{"result":{"agents":[]}}` + "\n", ""},
	} {
		call, out, errs := leadLinesTestCall(root, t.TempDir(), c.stdin)
		if code := leadAgentLinesSignRun(call); code != 0 || out.String() != c.want {
			t.Errorf("leadAgentLinesSignRun with stdin %q = %d, printed %q (stderr %q); want %q", c.stdin, code, out.String(), errs.String(), c.want)
		}
	}
	call, out, _ := leadLinesTestCall(root, t.TempDir(), "", "b")
	if code := leadAgentLinesSignRun(call); code != exitUsage || out.Len() != 0 {
		t.Errorf("leadAgentLinesSignRun b = %d, printed %q; want %d and nothing", code, out.String(), exitUsage)
	}
}

// If list_field's pane ignored own_panes, a builder of another project that holds the same name would be
// called blocked; if it read past an agent that is not an object, it would answer where list_field's
// Python raised and printed nothing: this goes red.
func TestLeadAgentLinesPane(t *testing.T) {
	own := []string{"w:1", "w:2"}
	for _, c := range []struct{ list, want string }{
		{`{"result":{"agents":[{"name":"b","pane_id":"x:9"},{"name":"b","pane_id":"w:2"}]}}`, "w:2"},
		{`{"result":{"agents":[{"name":"b","pane_id":"x:9"}]}}`, ""},
		{`{"result":{"agents":[{"name":"c","pane_id":"w:1"},{"name":"b","pane_id":7}]}}`, ""},
		{`{"result":{"agents":["b",{"name":"b","pane_id":"w:1"}]}}`, ""},
		{`{"result":{"agents":{}}}`, ""},
		{`not json`, ""},
	} {
		if got := leadAgentLinesPane([]byte(c.list), own, "b"); got != c.want {
			t.Errorf("leadAgentLinesPane(%s) = %q, want %q", c.list, got, c.want)
		}
	}
}

// If leadAgentLinesRestackRun dropped its argument, a child that pushed after its parent merged would keep its
// restack: line on every poll; if it took a word that is no number, or no word, as 0, a bad call would
// pass unseen: this goes red.
func TestLeadAgentLinesRestackEntry(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "k.md"), "---\nkind: code\nstatus: ready\n---\n")
	lead := "p " + leadAgentLinesTestParent + " " + leadAgentLinesTestChild + " " + leadAgentLinesTestHead1 + " lead 100\n"
	rec := filepath.Join(root, ".swarm", "restack", "k")
	nextTestWrite(t, rec, lead)
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "prs"),
		"+ lal-go/r k "+leadAgentLinesTestChild+" "+leadAgentLinesTestHead2+" MERGEABLE green 1\n")
	for _, args := range [][]string{nil, {"1", "2"}, {"abc"}} {
		c, out, _ := leadLinesTestCall(root, t.TempDir(), "", args...)
		if code := leadAgentLinesRestackRun(c); code != exitUsage || out.Len() != 0 {
			t.Errorf("leadAgentLinesRestackRun %q = %d, printed %q; want %d and nothing", args, code, out.String(), exitUsage)
		}
	}
	line := "restack: k " + leadAgentLinesTestChild + " (parent p merged), exit: start a builder in k's worktree to merge the base in and push, as its Stacked line in swarm.sh status says\n"
	for _, c := range []struct{ at, want, after string }{
		// A pass that started before the lead line was written says nothing of a push since.
		{"50", line, lead},
		{"200", "", lead + "p " + leadAgentLinesTestParent + " " + leadAgentLinesTestChild + " " + leadAgentLinesTestHead2 + " pushed 200\n"},
	} {
		call, out, errs := leadLinesTestCall(root, t.TempDir(), "", c.at)
		if code := leadAgentLinesRestackRun(call); code != 0 || out.String() != c.want {
			t.Errorf("leadAgentLinesRestackRun %s = %d, printed %q (stderr %q); want %q", c.at, code, out.String(), errs.String(), c.want)
		}
		if got := leadAgentLinesTestRead(t, rec); got != c.after {
			t.Errorf("after leadAgentLinesRestackRun %s the record holds %q, want %q", c.at, got, c.after)
		}
	}
}
