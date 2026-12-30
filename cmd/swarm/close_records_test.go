package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// closeRecordsLongName is a 33-character builder's name, one past AGENT_NAME_MAX; agents.tsv holds its cut.
const closeRecordsLongName = "abcdefghijklmnopqrstuvwxyz0123456"

// closeRecordsAgents is agents.tsv: two builders (one under its cut name), a review agent under the cut of
// its 35-character name, a 7-field line with the session runArchive copies, and two builders whose slugs
// read as a retired name and as a review agent's.
const closeRecordsAgents = "2026-12-02\tcode-opus\tstory-a\tclaude\n" +
	"2026-12-02\tcode-opus\tabcdefghijklmnopqrstuvwxyz012345\tclaude\n" +
	"2026-12-02\treview\treview-a-review-name-past-the-li\tcodex\n" +
	"2026-12-18\tcode-opus\tstory-b\tclaude\topus\thigh\tsess-b\n" +
	"2026-12-02\tcode-opus\tmark-done\tclaude\n" +
	"2026-12-02\tcode-opus\treview-event-fields\tclaude\n"

// closeRecordsTree is one project's files under a temp root, and the frame over them.
type closeRecordsTree struct {
	root, state string
	f           frame
}

func closeRecordsNew(t *testing.T) closeRecordsTree {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("SWARM_DASH_NOW", "1781000000")
	root := t.TempDir()
	tr := closeRecordsTree{root: root, state: root + "/.swarm/state"}
	tr.f = frame{
		home: root, project: root, board: root + "/board",
		agentsLog: root + "/.swarm/agents.tsv", claudeProjects: root + "/projects", sessionsDir: root + "/.swarm/sessions",
		builderRoles: "code-opus code-sonnet", agentNameMax: "32", backlog: "conduct-backlog-proj", backlogSet: true,
		env: map[string]string{frameEnvStateDir: tr.state, frameEnvRetiredLog: root + "/.swarm/retired.tsv"},
	}
	closeRecordsWrite(t, tr.f.agentsLog, closeRecordsAgents)
	closeRecordsWrite(t, tr.f.board+"/stories/story-a.md", "---\n")
	closeRecordsWrite(t, root+"/.swarm/retired.tsv", "w1:p3\treview-a-review-name-past-done\treview-a-review-name-past-the-limit\n")
	closeRecordsWrite(t, tr.f.claudeProjects+"/-proj/sess-b.jsonl", "{\"type\":\"user\"}\n")
	return tr
}

func closeRecordsWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run runs one of the run functions over the tree, giving its exit code, stdout and stderr.
func (tr closeRecordsTree) run(run func(*call) int, args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	code := run(&call{args: args, stdout: &out, stderr: &errs, frame: tr.f, store: store.Files{}})
	return code, out.String(), errs.String()
}

// If _pane-closed stops reading slug= and role= from the name, or from the old name RETIRED_LOG gives a
// retired record (here past AGENT_NAME_MAX, so whole only through the log), or writes no line, a row goes red.
func TestRunPaneClosed(t *testing.T) {
	tr := closeRecordsNew(t)
	for _, args := range [][]string{
		{"w1:p1", "story-a"},
		{"w1:p3", "review-a-review-name-past-done", "review-a-review-name-past-done"},
	} {
		if code, out, errs := tr.run(runPaneClosed, args...); code != 0 || out != "" || errs != "" {
			t.Errorf("_pane-closed %v: code %d, stdout %q, stderr %q; want 0 and nothing", args, code, out, errs)
		}
	}
	data, err := os.ReadFile(tr.root + "/.swarm/events.tsv")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		_, rest, _ := strings.Cut(line, "\t") // the time
		got = append(got, rest)
	}
	want := []string{
		"pane-closed\tstory-a\t-\tok ~~ pane=w1:p1 slug=story-a role=code-opus",
		"pane-closed\treview-a-review-name-past-done\t-\tok ~~ pane=w1:p3 slug=a-review-name-past-the-limit role=review",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("events.tsv:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// If _agent-fields stops printing a builder's slug and role, takes a slug from a name past AGENT_NAME_MAX,
// drops the slug its caller gives, or cuts a builder's slug that ends in -done or starts with review-, a row
// goes red.
func TestRunAgentFields(t *testing.T) {
	tr := closeRecordsNew(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"story-a"}, "slug=story-a role=code-opus\n"},
		{[]string{closeRecordsLongName}, "role=code-opus\n"},
		{[]string{closeRecordsLongName, closeRecordsLongName}, "slug=" + closeRecordsLongName + " role=code-opus\n"},
		{[]string{"mark-done"}, "slug=mark-done role=code-opus\n"},
		{[]string{"review-event-fields"}, "slug=review-event-fields role=code-opus\n"},
	} {
		if code, out, errs := tr.run(runAgentFields, c.args...); code != 0 || out != c.want || errs != "" {
			t.Errorf("_agent-fields %v: code %d, stdout %q, stderr %q; want 0 and %q", c.args, code, out, errs, c.want)
		}
	}
}

// If _archive stops making the copy, makes a second one, or exits other than 0 when the copy fails, a step
// goes red.
func TestRunArchive(t *testing.T) {
	tr := closeRecordsNew(t)
	copies := func() []string {
		m, _ := filepath.Glob(tr.f.sessionsDir + "/*-story-b-sess-b.jsonl.gz")
		return m
	}
	if code, _, errs := tr.run(runArchive, "story-b"); code != 0 || errs != "" || len(copies()) != 1 {
		t.Fatalf("made: code %d, stderr %q, copies %v; want 0, nothing and one copy", code, errs, copies())
	}
	if code, _, errs := tr.run(runArchive, "story-b"); code != 0 || errs != "" || len(copies()) != 1 {
		t.Errorf("skipped: code %d, stderr %q, copies %v; want 0, nothing and still one copy", code, errs, copies())
	}
	// A sessions folder under a regular file cannot be made, so the copy's write fails.
	closeRecordsWrite(t, tr.root+"/blocker", "")
	tr.f.sessionsDir = tr.root + "/blocker/sessions"
	code, _, errs := tr.run(runArchive, "story-b")
	if want := "story-b: could not archive session sess-b; its log is still at "; code != 0 || !strings.HasPrefix(errs, want) {
		t.Errorf("failed: code %d, stderr %q; want 0 and %q...", code, errs, want)
	}
}

// If _has-records or _label-record reads ce-foo's record as ce's, or misses a label's own, a row goes red.
func TestRunHasLabelRecords(t *testing.T) {
	tr := closeRecordsNew(t)
	closeRecordsWrite(t, tr.state+"/ce-foo", "w1:p1 conductor\n")
	for _, c := range []struct {
		run  func(*call) int
		args []string
		want int
	}{
		{runHasRecords, []string{"ce-foo"}, 0},
		{runHasRecords, []string{"ce"}, closeRecordsNo},
		{runLabelRecord, []string{tr.state + "/ce-foo", "ce-foo"}, 0},
		{runLabelRecord, []string{tr.state + "/ce-2", "ce"}, 0},
		{runLabelRecord, []string{tr.state + "/ce-foo", "ce"}, closeRecordsNo},
	} {
		if code, out, errs := tr.run(c.run, c.args...); code != c.want || out != "" || errs != "" {
			t.Errorf("%v: code %d, stdout %q, stderr %q; want %d and nothing", c.args, code, out, errs, c.want)
		}
	}
}
