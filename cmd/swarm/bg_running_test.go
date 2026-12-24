package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// bgRunningHeld answers every FileHeld with held.
type bgRunningHeld struct {
	iface.AgentRunner
	held bool
}

func (r bgRunningHeld) FileHeld(string, time.Duration) (bool, error) { return r.held, nil }

// bgRunningNow is the clock the entry runs at in these tests.
var bgRunningNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

// bgRunningRun runs the entry with args at bgRunningNow and gives its exit code, stdout and stderr.
func bgRunningRun(runner iface.AgentRunner, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return bgRunningCmd(c, runner, func() time.Time { return bgRunningNow }), out.String(), errs.String()
}

// bgRunningProject writes agents.tsv naming agent r's session sess-r and that session's log, the
// given lines, under <dir>/projects/p. It gives the agents.tsv path and the projects folder.
func bgRunningProject(t *testing.T, lines ...string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	agents := filepath.Join(dir, "agents.tsv")
	if err := os.WriteFile(agents, []byte("2026-12-08\tcode\tr\tclaude\topus\thigh\tsess-r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	projects := filepath.Join(dir, "projects")
	if err := os.MkdirAll(filepath.Join(projects, "p"), 0o700); err != nil {
		t.Fatal(err)
	}
	log := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(projects, "p", "sess-r.jsonl"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	return agents, projects
}

// bgRunningLaunch is a background shell's launch result, minutes before bgRunningNow, naming its output
// file.
func bgRunningLaunch(minutes int) string {
	at := bgRunningNow.Add(-time.Duration(minutes) * time.Minute).Format("2006-01-02T15:04:05.000Z")
	return `{"type":"user","timestamp":"` + at + `","message":{"content":[{"type":"tool_result","tool_use_id":"t1",` +
		`"content":"Output is being written to: /w/tasks/b1.output."}]},"toolUseResult":{"backgroundTaskId":"b1"}}`
}

// bash reads only the exit code: 0 for a task that counts, bgRunningNo for none. If the entry turned
// the answer round, printed it, ignored the clock, the runner or the <now> argument, or answered for a
// name agents.tsv does not hold, a row goes red.
func TestBgRunningExitsOnTheAnswer(t *testing.T) {
	agents, projects := bgRunningProject(t, bgRunningLaunch(60))
	for _, tc := range []struct {
		name string
		held bool
		args []string
		code int
	}{
		{"a shell 60 minutes old whose file is held", true, []string{agents, "r", projects, "30", ""}, 0},
		{"the same with no <now> argument", true, []string{agents, "r", projects, "30"}, 0},
		{"its file held by none", false, []string{agents, "r", projects, "30", ""}, bgRunningNo},
		{"stall_minutes 10: past the cap", true, []string{agents, "r", projects, "10", ""}, bgRunningNo},
		{"a <now> 40 minutes later: past the cap", true, []string{agents, "r", projects, "30", "1796733600"}, bgRunningNo},
		{"a name agents.tsv does not hold", true, []string{agents, "q", projects, "30", ""}, bgRunningNo},
	} {
		code, out, errs := bgRunningRun(bgRunningHeld{held: tc.held}, tc.args...)
		if code != tc.code || out != "" || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d and nothing", tc.name, code, out, errs, tc.code)
		}
	}
}

// Where the Python raised, the entry exits bgRunningNo with one line on stderr. If it exited 0, or
// stayed silent, a row goes red.
func TestBgRunningRaises(t *testing.T) {
	agents, projects := bgRunningProject(t, `{"type":"user","message":"taskId"}`)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"a message that is no object", []string{agents, "r", projects, "30", ""}},
		{"a stall_minutes int() refuses", []string{agents, "q", projects, "x", ""}},
	} {
		code, out, errs := bgRunningRun(bgRunningHeld{}, tc.args...)
		if code != bgRunningNo || out != "" || !strings.HasPrefix(errs, "swarm: _bg-running: ") || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d and one stderr line", tc.name, code, out, errs, bgRunningNo)
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage.
func TestBgRunningArgumentCount(t *testing.T) {
	for _, args := range [][]string{nil, {"a", "b", "c"}, {"a", "b", "c", "d", "e", "f"}, {"--cap"}} {
		code, out, errs := bgRunningRun(bgRunningHeld{}, args...)
		if code != exitUsage || out != "" || !strings.Contains(errs, "_bg-running takes") {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d and the usage line", args, code, out, errs, exitUsage)
		}
	}
}

// --between prints between, exit 0, for a session whose only live task is a swarm.sh watch while herdr
// reads it done, and busy, exit bgRunningNo, otherwise. If the form ignored herdr's status, the task's
// command or a missing session, or printed nothing for bash's tests to read, a row goes red.
func TestBgRunningBetween(t *testing.T) {
	watch := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash",` +
		`"input":{"command":"swarm.sh watch --epic e","run_in_background":true}}]}}`
	test := strings.Replace(watch, "swarm.sh watch --epic e", "make test", 1)
	end := `{"type":"assistant","message":{"content":[{"type":"text","text":"x"}],"stop_reason":"end_turn"}}`
	waiting, projects := bgRunningProject(t, watch, bgRunningLaunch(200), end)
	building, buildProjects := bgRunningProject(t, test, bgRunningLaunch(5), end)
	// A /clear moved the session on: sess-n has a make test live, where agents.tsv's sess-r has only the watch.
	if err := os.WriteFile(filepath.Join(projects, "p", "sess-n.jsonl"), []byte(test+"\n"+bgRunningLaunch(5)+"\n"+end+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name             string
		agents, who, dir string
		status, out      string
		code             int
		session          []string
	}{
		{"only a swarm.sh watch live, herdr done", waiting, "r", projects, "done", "between\n", 0, nil},
		{"only a swarm.sh watch live, herdr working", waiting, "r", projects, "working", "busy\n", bgRunningNo, nil},
		{"a make test live, herdr done", building, "r", buildProjects, "done", "busy\n", bgRunningNo, nil},
		{"a name agents.tsv does not hold", waiting, "q", projects, "done", "busy\n", bgRunningNo, nil},
		{"the session a caller resolved, with a make test live", waiting, "r", projects, "done", "busy\n", bgRunningNo, []string{"sess-n"}},
		{"an empty session argument reads agents.tsv's", waiting, "r", projects, "done", "between\n", 0, []string{""}},
	} {
		args := append([]string{"--between", tc.agents, tc.who, tc.dir, tc.status}, tc.session...)
		code, out, errs := bgRunningRun(bgRunningHeld{held: true}, args...)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d and %q", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
	if code, out, errs := bgRunningRun(bgRunningHeld{}, "--between", waiting, "r"); code != exitUsage || out != "" ||
		!strings.Contains(errs, "_bg-running --between takes") {
		t.Errorf("--between with 2 arguments: code %d, stdout %q, stderr %q; want %d and the usage line", code, out, errs, exitUsage)
	}
}

// With no session given, --between reads agents.tsv's followed to where a /clear moved it, as bash's
// upgrade_sid did before between_turns passed it on: sess-r's resume command names sess-n, which has a
// make test live, so r is busy. If the form read agents.tsv's sess-r, with only a watch live, it would
// say between, and a tell would land mid-build: this goes red. A resume command of another shape is
// not followed.
func TestBgRunningBetweenFollowsClear(t *testing.T) {
	watch := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash",` +
		`"input":{"command":"swarm.sh watch --epic e","run_in_background":true}}]}}`
	test := strings.Replace(watch, "swarm.sh watch --epic e", "make test", 1)
	end := `{"type":"assistant","message":{"content":[{"type":"text","text":"x"}],"stop_reason":"end_turn"}}`
	agents, projects := bgRunningProject(t, watch, bgRunningLaunch(200), end)
	if err := os.WriteFile(filepath.Join(projects, "p", "sess-n.jsonl"), []byte(test+"\n"+bgRunningLaunch(5)+"\n"+end+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resume := t.TempDir()
	run := func() (int, string) {
		var out, errs strings.Builder
		c := &call{args: []string{"--between", agents, "r", projects, "done"}, stdin: strings.NewReader(""),
			stdout: &out, stderr: &errs, store: store.Files{}, frame: readFrame([]string{"SWARMDEV_RESUME_DIR=" + resume})}
		return bgRunningCmd(c, bgRunningHeld{held: true}, func() time.Time { return bgRunningNow }), out.String()
	}
	argv := "python3\n-I\n" + resume + "/sess-r.py\nclaude\n--resume\nsess-n\n"
	if err := os.WriteFile(filepath.Join(resume, "sess-r.argv"), []byte(argv), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := run(); code != bgRunningNo || out != "busy\n" {
		t.Errorf("a /clear moved sess-r to sess-n: code %d, stdout %q; want %d and busy", code, out, bgRunningNo)
	}
	if err := os.WriteFile(filepath.Join(resume, "sess-r.argv"), []byte("claude\n--resume\nsess-n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := run(); code != 0 || out != "between\n" {
		t.Errorf("a resume command of another shape: code %d, stdout %q; want 0 and between (agents.tsv's sess-r)", code, out)
	}
}
