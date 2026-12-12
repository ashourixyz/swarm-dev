package main

// These tests check the wiring of _stuck-lines: SWARM_STUCK_MINUTES read from the environment, the herdr
// list read only with --agents-ok, list_field's read of it, the bridge reads a run makes (review_pass
// once for every PR, claude once, the process info once a pane), a claude read that fails saying
// nothing, and a failed review_pass read failing the entry with no line. The rules themselves are
// internal/leadagents' stuck.go, whose tests replay what bash printed; tests/wait_lead_heads_test.sh,
// tests/unmerged_conflict_test.sh and tests/bg_running_test.sh drive the entry through wait --lead.

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The two PRs of leadStuckTestProject, and their heads.
const (
	leadStuckTestURL1 = "https://github.com/o/r/pull/1"
	leadStuckTestURL2 = "https://github.com/o/r/pull/2"
	leadStuckTestH1   = "1111111111111111111111111111111111111111"
	leadStuckTestH2   = "2222222222222222222222222222222222222222"
)

// leadStuckTestSeen is the stuck: line for story f that the seen file of leadStuckTestProject holds.
var leadStuckTestSeen = leadStuckTestLine("f", leadStuckTestURL1, "findings")

// leadStuckTestList is herdr's list with f's and c's builders idle in this project's panes w:f and w:c.
const leadStuckTestList = `{"result":{"agents":[{"name":"f","agent_status":"idle","pane_id":"w:f"},{"name":"c","agent_status":"idle","pane_id":"w:c"}]}}` + "\n"

// leadStuckTestLine is slug's stuck: line for url and kind, at the default threshold.
func leadStuckTestLine(slug, url, kind string) string {
	return "stuck: " + slug + " " + url + " (" + kind + " pending " + strconv.Itoa(leadStuckMinutesDefault) +
		" min), exit: swarm.sh tell " + slug + " resume <file>"
}

// leadStuckTestProject writes a project under root with stories f and c ready. LEAD_PRS has f's PR 1
// MERGEABLE and c's PR 2 CONFLICTING; pr-heads has both heads first seen long ago, and c's conflict
// then too; events.tsv a findings tell to f long since. agents.tsv records f's session s-f and none for
// c, the tab records give this project panes w:f and w:c, and the seen file holds f's stuck: line.
func leadStuckTestProject(t *testing.T, root string) {
	t.Helper()
	for _, s := range []string{"f", "c"} {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", s+".md"), "---\nstatus: ready\nkind: code\n---\n")
		nextTestWrite(t, filepath.Join(root, ".swarm", "state", s), "w:"+s+" "+s+"\n")
	}
	lead := filepath.Join(root, ".swarm", "lead")
	nextTestWrite(t, filepath.Join(lead, "prs"), "= . o/r\n+ o/r f "+leadStuckTestURL1+" "+leadStuckTestH1+
		" MERGEABLE green 1790000000\n+ o/r c "+leadStuckTestURL2+" "+leadStuckTestH2+" CONFLICTING green 1790000000\n")
	nextTestWrite(t, filepath.Join(lead, "pr-heads"), "f "+leadStuckTestH1+" 1790000000 -\nc "+leadStuckTestH2+" 1790000000 1790000000\n")
	nextTestWrite(t, filepath.Join(lead, "seen"), "held: z (why)\n"+leadStuckTestSeen+"\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"), "2026-12-01T00:00:00Z\ttell:findings\tf\tw:r\tok\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "agents.tsv"), "2026-11-01\tcode\tf\tclaude\tsonnet\thigh\ts-f\n")
}

// leadStuckTestCall is leadLinesTestCall with agents.tsv in the frame.
func leadStuckTestCall(root, home, stdin string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	c, out, errs := leadLinesTestCall(root, home, stdin, args...)
	c.frame.agentsLog = filepath.Join(root, ".swarm", "agents.tsv")
	return c, out, errs
}

// leadStuckTestStub is a stub swarm.sh: review_pass fails for every pair, `claude agents --json` lists
// f's session idle unless claude is given (its own lines), and no pane has a shell.
func leadStuckTestStub(claude string) string {
	if claude == "" {
		claude = `printf 'claude-agents\t[{"sessionId":"s-f","status":"idle"}]\n'`
	}
	return `case "$1 $2" in
  "_lead-reads review-pass") shift 2; while [ $# -ge 2 ]; do printf 'review-pass\t%s\t%s\t1\n' "$1" "$2"; shift 2; done ;;
  "_lead-reads claude-agents") ` + claude + ` ;;
  "_lead-reads process-info") printf 'process-info\t{"result":{}}\n' ;;
  *) exit 1 ;;
esac
`
}

// If an empty SWARM_STUCK_MINUTES read as 0, every builder with a pending item would be called stuck at
// once; if a value that is no number read as 0 or as the default, a typo would change the threshold
// unseen: this goes red.
func TestLeadStuckMinutes(t *testing.T) {
	for _, c := range []struct {
		v    string
		want int
	}{{"", leadStuckMinutesDefault}, {"0", 0}, {"30", 30}} {
		if got, err := leadStuckMinutes(c.v); err != nil || got != c.want {
			t.Errorf("leadStuckMinutes(%q) = %d, %v; want %d", c.v, got, err, c.want)
		}
	}
	for _, v := range []string{"1h", "abc", " 30"} {
		if _, err := leadStuckMinutes(v); err == nil || !strings.Contains(err.Error(), leadStuckMinutesEnv) {
			t.Errorf("leadStuckMinutes(%q) gave no error naming %s (%v)", v, leadStuckMinutesEnv, err)
		}
	}
}

// If _stuck-lines took a poll with no herdr list for one listing no agent, a missed read would drop the
// stuck: lines the lead has and wake it with them again next poll; if it asked review_pass a bash a PR,
// read claude for each builder or never read the process info, a poll would start more than bash did or
// miss a test run; if it printed its lines after a failed review_pass read, lead_queue would take a queue
// missing them for a good one: this goes red. f's findings and c's conflict are each stuck, c's builder
// through herdr's idle, as no session is recorded for it.
func TestLeadStuckEntry(t *testing.T) {
	t.Setenv(leadStuckMinutesEnv, "")
	root := t.TempDir()
	leadStuckTestProject(t, root)
	home, log := leadPlansTestLog(t, leadStuckTestStub(""))
	c, out, errs := leadStuckTestCall(root, home, leadStuckTestList, leadStuckOKFlag)
	want := leadStuckTestLine("f", leadStuckTestURL1, "findings") + "\n" + leadStuckTestLine("c", leadStuckTestURL2, "conflict") + "\n"
	if code := leadStuck(c); code != 0 || out.String() != want {
		t.Errorf("_stuck-lines --agents-ok: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	wantCalls := []string{"_lead-reads review-pass f " + leadStuckTestH1 + " c " + leadStuckTestH2, "_lead-reads claude-agents 10",
		"_lead-reads process-info w:f 10", "_lead-reads process-info w:c 10"}
	if calls := leadPlansTestCalls(t, log); !slices.Equal(calls, wantCalls) {
		t.Errorf("bridge calls %q; want %q", calls, wantCalls)
	}
	heads := "f " + leadStuckTestH1 + " 1790000000 -\nc " + leadStuckTestH2 + " 1790000000 1790000000\n"
	if got, err := os.ReadFile(filepath.Join(root, ".swarm", "lead", "pr-heads")); err != nil || string(got) != heads {
		t.Errorf("pr-heads = %q, %v; want %q", got, err, heads)
	}

	home, log = leadPlansTestLog(t, leadStuckTestStub(""))
	c, out, _ = leadStuckTestCall(root, home, "a list it must not read")
	if code := leadStuck(c); code != 0 || out.String() != leadStuckTestSeen+"\n" {
		t.Errorf("_stuck-lines with no list: exit %d, stdout %q; want the seen file's stuck: line for f alone", code, out.String())
	}
	if calls := leadPlansTestCalls(t, log); !slices.Equal(calls, wantCalls[:1]) {
		t.Errorf("bridge calls with no list %q; want the review_pass read alone", calls)
	}

	t.Setenv(leadStuckMinutesEnv, "1h")
	c, out, errs = leadStuckTestCall(root, home, leadStuckTestList, leadStuckOKFlag)
	if code := leadStuck(c); code != 1 || out.String() != "" || !strings.Contains(errs.String(), leadStuckMinutesEnv) {
		t.Errorf("_stuck-lines with a threshold that is no number: exit %d, stdout %q, stderr %q; want exit 1 and no line", code, out.String(), errs.String())
	}
	t.Setenv(leadStuckMinutesEnv, "")
	home = leadLinesTestHome(t, "echo 'stub: made to fail' >&2; exit 1\n")
	c, out, errs = leadStuckTestCall(root, home, leadStuckTestList, leadStuckOKFlag)
	if code := leadStuck(c); code != 1 || out.String() != "" || !strings.Contains(errs.String(), "_lead-reads review-pass exited 1") {
		t.Errorf("_stuck-lines with a failing review_pass read: exit %d, stdout %q, stderr %q; want exit 1, no line, and why", code, out.String(), errs.String())
	}
	for _, args := range [][]string{{"x"}, {leadStuckOKFlag, "x"}} {
		if c, _, _ := leadStuckTestCall(root, home, "", args...); leadStuck(c) != exitUsage {
			t.Errorf("_stuck-lines %q: exit not %d", args, exitUsage)
		}
	}
}

// If a claude read that fails printed the bridge's die on stderr, where bash's read dropped it, every
// poll on a machine whose claude fails would add a line to wait --lead's stderr; if it were taken for an
// empty listing that answers, f's builder would read as gone and lose its line: this goes red. f's state
// reads unknown, so its seen line stands, and c, which herdr answers for, is still stuck.
func TestLeadStuckClaudeFails(t *testing.T) {
	t.Setenv(leadStuckMinutesEnv, "")
	root := t.TempDir()
	leadStuckTestProject(t, root)
	home := leadLinesTestHome(t, leadStuckTestStub(`echo 'claude: not logged in' >&2; exit 1`))
	c, out, errs := leadStuckTestCall(root, home, leadStuckTestList, leadStuckOKFlag)
	want := leadStuckTestSeen + "\n" + leadStuckTestLine("c", leadStuckTestURL2, "conflict") + "\n"
	if code := leadStuck(c); code != 0 || out.String() != want || errs.String() != "" {
		t.Errorf("_stuck-lines with claude failing: exit %d, stdout %q, stderr %q; want exit 0, %q and no stderr", code, out.String(), errs.String(), want)
	}
}

// If list_field's Go read past an agent that is no object, where Python raised, took an agent in another
// project's pane, or read a name or pane that is no string as one, a stuck: line would name a builder
// bash never found: this goes red.
func TestLeadStuckList(t *testing.T) {
	own := func() []string { return []string{"w:a", "w:b"} }
	for _, c := range []struct {
		why, list, pane, status string
	}{
		{"no JSON", `{`, "", ""},
		{"no result", `{"x":{}}`, "", ""},
		{"agents that are an object", `{"result":{"agents":{"a":1}}}`, "", ""},
		{"an agent in another project's pane, then this one's", `{"result":{"agents":[{"name":"n","pane_id":"w:z","agent_status":"working"},{"name":"n","pane_id":"w:b","agent_status":"done"}]}}`, "w:b", "done"},
		{"an agent that is no object before the match", `{"result":{"agents":["x",{"name":"n","pane_id":"w:a"}]}}`, "", ""},
		{"an agent that is no object after the match", `{"result":{"agents":[{"name":"n","pane_id":"w:a","agent_status":null},"x"]}}`, "w:a", "unknown"},
		{"a pane that is no string", `{"result":{"agents":[{"name":"n","pane_id":7}]}}`, "", ""},
		{"a name that is no string", `{"result":{"agents":[{"name":["n"],"pane_id":"w:a"}]}}`, "", ""},
	} {
		l := &leadStuckList{list: []byte(c.list), own: own}
		if pane, status := l.pane("n"), l.status("n"); pane != c.pane || status != c.status {
			t.Errorf("%s: pane %q, status %q; want %q and %q", c.why, l.pane("n"), l.status("n"), c.pane, c.status)
		}
	}
}
