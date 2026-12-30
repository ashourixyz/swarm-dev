package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/idleclose"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// herdr's answers the fixtures share: a tab x in workspace w holding panes w:p1 and w:p2, a working
// agent other in w:p2, and w:p1's close.
const (
	closePanesTestTabs   = `"tab list --workspace w") echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"x"}]}}' ;;`
	closePanesTestPanes  = `"pane list") echo '{"result":{"panes":[{"pane_id":"w:p1","tab_id":"w:t1"},{"pane_id":"w:p2","tab_id":"w:t1"}]}}' ;;`
	closePanesTestOther  = `"agent list") echo '{"result":{"agents":[{"pane_id":"w:p2","agent_status":"working","name":"other"}]}}' ;;`
	closePanesTestClose1 = `"pane close w:p1") ;;`
)

// closePanesTestKeptLine is what close_pane says of a pane herdr could not close.
const closePanesTestKeptLine = "swarm: could not close pane x (w:p1): it is still open, and its tab record keeps it\n"

// closePanesTestFix is a project with a tab record folder, herdr, claude and gh stubs on PATH that log
// each call, and the streams of the call it makes.
type closePanesTestFix struct {
	project, state, log string
	out, errs           strings.Builder
}

// closePanesTestSetup makes the project and the stubs. herdrCases are case arms over herdr's "$*";
// any other herdr call fails. records are tab records by label.
func closePanesTestSetup(t *testing.T, herdrCases string, records map[string]string) *closePanesTestFix {
	t.Helper()
	dir := t.TempDir()
	f := &closePanesTestFix{project: filepath.Join(dir, "proj"), log: filepath.Join(dir, "calls.log")}
	f.state = filepath.Join(f.project, ".swarm", "state")
	bin := filepath.Join(dir, "bin")
	for _, d := range []string{f.state, filepath.Join(f.project, closePanesZdotdir), bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for label, body := range records {
		if err := os.WriteFile(filepath.Join(f.state, label), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	logLine := "echo \"$(basename \"$0\") $*\" >> '" + f.log + "'\n"
	writeExecutable(t, filepath.Join(bin, "herdr"), "#!/bin/sh\n"+logLine+"case \"$*\" in\n"+herdrCases+"\n*) exit 1 ;;\nesac\n")
	writeExecutable(t, filepath.Join(bin, "claude"), "#!/bin/sh\n"+logLine+"echo '[]'\n")
	writeExecutable(t, filepath.Join(bin, "gh"), "#!/bin/sh\n"+logLine+"exit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f
}

// call is a run of args over the fixture's frame.
func (f *closePanesTestFix) call(args ...string) *call {
	sw := filepath.Join(f.project, ".swarm")
	env := []string{
		envProject + "=" + f.project, envBoard + "=" + filepath.Join(f.project, "docs"), envHome + "=" + f.project,
		frameEnvStateDir + "=" + f.state, frameEnvRetiredLog + "=" + filepath.Join(sw, "retired.tsv"),
		frameEnvBacklogConductor + "=conduct-backlog", frameEnvAgentNameMax + "=32",
		frameEnvAgentsLog + "=" + filepath.Join(sw, "agents.tsv"), frameEnvSessionsDir + "=" + filepath.Join(sw, "sessions"),
		frameEnvClaudeProjects + "=" + filepath.Join(f.project, "claude"), frameEnvBuilderRoles + "=builder",
		closePanesWorkspaceVar + "=w", closePanesPaneVar + "=",
	}
	return &call{args: args, stdin: strings.NewReader(""), stdout: &f.out, stderr: &f.errs, frame: readFrame(env), store: store.Files{}}
}

// calls is each stub call logged, one a line.
func (f *closePanesTestFix) calls(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(f.log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// If _shut-agent printed another line, exited with another code, or removed a kept pane's ZDOTDIR, a
// row goes red: close_agent and step_up read the exit, and a kept pane may still be in use.
func TestShutAgentOutcomes(t *testing.T) {
	long := "story-" + strings.Repeat("a", 27) // 33 characters, so herdr holds its first 32
	for _, tc := range []struct {
		name, agent, herdr string
		records            map[string]string
		code               int
		stdout, stderr     string
		zdotKept           bool
	}{
		{"a closed pane", "x", closePanesTestClose1, map[string]string{"x": "w:p1 x\nw:p3 y\n"},
			closepanes.ExitClosed, "closed pane x\n", "", false},
		{"a pane herdr could not close", "x", "", map[string]string{"x": "w:p1 x\nw:p3 y\n"},
			closepanes.ExitKept, "", closePanesTestKeptLine, true},
		{"a refused cut name", long,
			`"agent list") echo '{"result":{"agents":[{"pane_id":"w:p5","agent_status":"idle","name":"` + long[:32] + `"}]}}' ;;`,
			map[string]string{"other": "w:p5 other\n"}, closepanes.ExitRefused, "",
			"swarm: close: nothing in .swarm/state is recorded as " + long + ", and herdr lists " + long[:32] + ", its first 32 characters, on pane w:p5, which may be another agent's that shares the cut, so nothing was closed, counted, cleared or kept: close by the full recorded name, or, if that pane is " + long + "'s, close it by hand (herdr pane close <pane>) and close " + long + " again\n", true},
		{"a die with the pane kept", "conduct-e1", "", nil, closepanes.ExitDieKept, "",
			"swarm: close: herdr gave no agent list and no tab record names conduct-e1's pane, so it could not be found and is still open\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := closePanesTestSetup(t, tc.herdr, tc.records)
			zdot := filepath.Join(f.project, closePanesZdotdir, tc.agent[:min(len(tc.agent), 32)])
			if err := os.MkdirAll(zdot, 0o755); err != nil {
				t.Fatal(err)
			}
			code := runShutAgent(f.call(tc.agent))
			_, err := os.Stat(zdot)
			if code != tc.code || f.out.String() != tc.stdout || f.errs.String() != tc.stderr || (err == nil) != tc.zdotKept {
				t.Errorf("code %d, stdout %q, stderr %q, ZDOTDIR kept %v; want %d, %q, %q, %v",
					code, f.out.String(), f.errs.String(), err == nil, tc.code, tc.stdout, tc.stderr, tc.zdotKept)
			}
		})
	}
}

// If all were dropped before the tab close, the run with all would keep the tab for the working agent
// other, as the run without it does, and go red.
func TestShutAgentAllClosesALiveTab(t *testing.T) {
	cases := strings.Join([]string{closePanesTestTabs, closePanesTestPanes, closePanesTestOther, `"tab close w:t1") ;;`, closePanesTestClose1}, "\n")
	for _, tc := range []struct {
		args   []string
		closed bool
		stdout string
	}{
		{[]string{"x"}, false, "kept other (working) in tab x: no tab record of this project has it, so it stays unrecorded\nclosed pane x\n"},
		{[]string{"x", "all"}, true, "closed x\n"},
	} {
		f := closePanesTestSetup(t, cases, map[string]string{"x": "w:p1 x\n"})
		code := runShutAgent(f.call(tc.args...))
		closed := strings.Contains(f.calls(t), "herdr tab close w:t1\n")
		if code != closepanes.ExitClosed || f.out.String() != tc.stdout || closed != tc.closed {
			t.Errorf("_shut-agent %q: code %d, stdout %q, tab closed %v; want %d, %q, %v",
				tc.args, code, f.out.String(), closed, closepanes.ExitClosed, tc.stdout, tc.closed)
		}
		if _, err := os.Stat(filepath.Join(f.state, "x")); !os.IsNotExist(err) {
			t.Errorf("_shut-agent %q: the tab record x is still there (%v); its one pane closed either way", tc.args, err)
		}
	}
}

// If _shut-agent took story conduct-x's builder for epic x's conductor, as it does when it reads no role
// from agents.tsv, it would go on to epic x's tab and go red.
func TestShutAgentReadsTheRole(t *testing.T) {
	// Its tab record names its pane other-name, so close reads the role to tell whose it is.
	herdrCases := strings.Join([]string{closePanesTestTabs, closePanesTestPanes,
		`"agent list") echo '{"result":{"agents":[{"pane_id":"w:p3","agent_status":"idle","name":"conduct-x"}]}}' ;;`, `"tab close w:t1") ;;`, `"pane close w:p3") ;;`}, "\n")
	f := closePanesTestSetup(t, herdrCases, map[string]string{"conduct-x": "w:p3 other-name\n", "x": "w:p1 a\nw:p2 b\n"})
	row := "2026-11-01T00:00:00Z\tcode\tconduct-x\tclaude\tm\tx\tsid-1\n"
	if err := os.WriteFile(filepath.Join(f.project, ".swarm", "agents.tsv"), []byte(row), 0o600); err != nil {
		t.Fatal(err)
	}
	code := runShutAgent(f.call("conduct-x"))
	if got := f.out.String(); code != closepanes.ExitClosed || got != "closed conduct-x\n" || strings.Contains(f.calls(t), "tab close") {
		t.Errorf("code %d, stdout %q, stderr %q; want %d, its own tab closed and epic x's tab kept", code, got, f.errs.String(), closepanes.ExitClosed)
	}
}

// If _close-pane exited 0 for a pane no record holds or one herdr could not close, or took another
// form's arguments, a row goes red: build.sh reads exit 1, and a kept pane keeps its record line.
func TestClosePaneExits(t *testing.T) {
	f := closePanesTestSetup(t, "", nil)
	if code := runClosePane(f.call("w:p9", "x")); code != closepanes.ExitNoRecord || f.out.Len()+f.errs.Len() != 0 || f.calls(t) != "" {
		t.Errorf("no record: code %d, stdout %q, stderr %q, calls %q; want %d and nothing",
			code, f.out.String(), f.errs.String(), f.calls(t), closepanes.ExitNoRecord)
	}

	f = closePanesTestSetup(t, "", map[string]string{"x": "w:p1 x\nw:p3 y\n"})
	code := runClosePane(f.call("w:p1", "x"))
	data, err := os.ReadFile(filepath.Join(f.state, "x"))
	if code != closepanes.ExitKept || f.errs.String() != closePanesTestKeptLine || err != nil || string(data) != "w:p1 x\nw:p3 y\n" {
		t.Errorf("herdr could not close: code %d, stderr %q, record %q (%v); want %d, %q and the record as it was",
			code, f.errs.String(), data, err, closepanes.ExitKept, closePanesTestKeptLine)
	}

	for _, args := range [][]string{{"w:p1"}, {"w:p1", "x", "", "lone"}, {"w:p1", "x", "/tmp/x"}} {
		f = closePanesTestSetup(t, "", nil)
		if code := runClosePane(f.call(args...)); code != exitUsage || f.calls(t) != "" {
			t.Errorf("_close-pane %q: code %d, calls %q; want %d and no herdr call", args, code, f.calls(t), exitUsage)
		}
	}
}

// If Shut, Session or Herdr read herdr's or Claude Code's lists again, the counts go red: one close
// reads them once.
func TestClosePanesReadsListsOnce(t *testing.T) {
	f := closePanesTestSetup(t, `"agent list") echo '{"result":{"agents":[{"pane_id":"w:p7","agent_status":"idle","name":"a"}]}}' ;;`, nil)
	p, err := newClosePanes(f.call(), false)
	if err != nil {
		t.Fatal(err)
	}
	session := p.Session("a")
	status, listed := p.Herdr("a")
	shut, err := p.Shut("nobody")
	calls := f.calls(t)
	if session != "herdr" || status != "idle" || !listed || shut != closeagent.ShutClosed || err != nil {
		t.Errorf("Session %q, Herdr %q %v, Shut %v %v; want herdr, idle true, closed and no error", session, status, listed, shut, err)
	}
	if strings.Count(calls, "herdr agent list\n") != 1 || strings.Count(calls, "claude agents --json\n") != 1 {
		t.Errorf("calls %q; want one herdr agent list and one claude agents --json", calls)
	}
}

// If a die, a refusal or a kept pane reached closeagent as closed, close would count and clear a build
// whose pane is still open.
func TestClosePanesShutResult(t *testing.T) {
	for _, tc := range []struct {
		o    closepanes.Outcome
		want closeagent.ShutResult
		err  bool
	}{
		{closepanes.Outcome{}, closeagent.ShutClosed, false},
		{closepanes.Outcome{Kept: true}, closeagent.ShutKept, false},
		{closepanes.Outcome{Kept: true, Refused: "why"}, closeagent.ShutRefused, false},
		{closepanes.Outcome{Kept: true, Die: "close: gone"}, closeagent.ShutKept, true},
	} {
		if got, err := closePanesShut(tc.o); got != tc.want || (err != nil) != tc.err {
			t.Errorf("%+v: %v, error %v; want %v, error %v", tc.o, got, err, tc.want, tc.err)
		}
	}
}

// If the idle waiter's Shut said true for a kept or refused pane, ClosePane gave another end, or a
// call reused another's lists, a check goes red: the waiter logs a kept pane as closed, or reads a
// herdr list minutes stale.
func TestIdleClosers(t *testing.T) {
	long := "story-" + strings.Repeat("a", 27)
	refuse := `"agent list") echo '{"result":{"agents":[{"pane_id":"w:p5","agent_status":"idle","name":"` + long[:32] + `"}]}}' ;;`
	for _, tc := range []struct {
		name, agent, herdr string
		records            map[string]string
		want               bool
	}{
		{"a closed pane", "x", closePanesTestClose1, map[string]string{"x": "w:p1 x\nw:p3 y\n"}, true},
		{"a kept pane", "x", "", map[string]string{"x": "w:p1 x\nw:p3 y\n"}, false},
		{"a refused cut name", long, refuse, map[string]string{"other": "w:p5 other\n"}, false},
	} {
		f := closePanesTestSetup(t, tc.herdr, tc.records)
		closers, err := newIdleClosers(f.call())
		if err != nil {
			t.Fatal(err)
		}
		if got := closers.Shut(tc.agent); got != tc.want {
			t.Errorf("Shut over %s: %v; want %v", tc.name, got, tc.want)
		}
	}

	for _, tc := range []struct {
		name, herdr string
		records     map[string]string
		want        idleclose.PaneEnd
	}{
		{"a closed pane", closePanesTestClose1, map[string]string{"x": "w:p1 x\nw:p3 y\n"}, idleclose.PaneClosed},
		{"a pane herdr could not close", "", map[string]string{"x": "w:p1 x\nw:p3 y\n"}, idleclose.PaneKept},
		{"a pane no record holds", "", nil, idleclose.PaneNoRecord},
	} {
		f := closePanesTestSetup(t, tc.herdr, tc.records)
		closers, err := newIdleClosers(f.call())
		if err != nil {
			t.Fatal(err)
		}
		if got, err := closers.ClosePane("w:p1", "x"); got != tc.want || err != nil {
			t.Errorf("ClosePane over %s: %v, %v; want %v and no error", tc.name, got, err, tc.want)
		}
	}

	f := closePanesTestSetup(t, `"agent list") echo '{"result":{"agents":[]}}' ;;`, nil)
	closers, err := newIdleClosers(f.call())
	if err != nil {
		t.Fatal(err)
	}
	closers.Shut("nobody")
	closers.Shut("nobody")
	if n := strings.Count(f.calls(t), "herdr agent list\n"); n != 2 {
		t.Errorf("two Shut calls read herdr's agent list %d times; want 2, one fresh read each", n)
	}
}

// If tidy's OpenHeads took a gh that failed, or a repo with no origin or that git cannot read, for a read with no open PR, or
// read a repo twice, or its PaneClosed wrote another line, a check goes red: tidy would remove the
// worktree of a branch whose PR is open.
func TestTidyClosers(t *testing.T) {
	for _, tc := range []struct {
		name, gh string
		repo     bool
		origin   bool
		heads    string
		want     tidy.HeadsEnd
		ghCalls  int
	}{
		{"two open PRs", "printf 'story/a\\nstory/b\\n'", true, true, "story/a story/b", tidy.HeadsRead, 1},
		{"a gh that fails", "exit 1", true, true, "", tidy.HeadsUnknown, 1},
		{"a repo with no origin", "exit 1", true, false, "", tidy.HeadsNoOrigin, 0},
		{"a folder git cannot read", "exit 1", false, false, "", tidy.HeadsOriginUnread, 0},
	} {
		f := closePanesTestSetup(t, "", nil)
		writeExecutable(t, filepath.Join(filepath.Dir(f.log), "bin", "gh"), "#!/bin/sh\necho \"gh $*\" >> '"+f.log+"'\n"+tc.gh+"\n")
		if tc.repo {
			refsGit(t, f.project, "init", "-q")
		}
		if tc.origin {
			refsGit(t, f.project, "remote", "add", "origin", "https://github.com/o/r")
		}
		closers, err := newTidyClosers(f.call())
		if err != nil {
			t.Fatal(err)
		}
		heads, end := closers.OpenHeads(f.project)
		if _, again := closers.OpenHeads(f.project); again != end {
			t.Errorf("OpenHeads over %s: a second read ended %v, the first %v", tc.name, again, end)
		}
		calls := f.calls(t)
		if strings.Join(heads, " ") != tc.heads || end != tc.want || strings.Count(calls, "gh pr list -R https://github.com/o/r ") != tc.ghCalls {
			t.Errorf("OpenHeads over %s: %q, %v, calls %q; want %q, %v and %d gh pr list", tc.name, heads, end, calls, tc.heads, tc.want, tc.ghCalls)
		}
	}

	f := closePanesTestSetup(t, "", nil)
	stories := filepath.Join(f.project, "docs", closePanesStories) // a name is a slug when the board has its story
	if err := os.MkdirAll(stories, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stories, "x.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c := f.call()
	c.frame.builderRoles = "code" // a builder's name is its slug
	closers, err := newTidyClosers(c)
	if err != nil {
		t.Fatal(err)
	}
	// The role is the one agents.tsv records for the name before -done.
	leadStopWrite(t, filepath.Join(f.project, ".swarm", "agents.tsv"), "2026-10-01\tcode\tx\tclaude\topus\thigh\tsess-x\n")
	closers.PaneClosed("w:p1", "x-done", "x")
	data, err := os.ReadFile(filepath.Join(f.project, ".swarm", "events.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if line := string(data); strings.Count(line, "\n") != 1 || !strings.Contains(line, "\tpane-closed\tx-done\t") || !strings.Contains(line, "pane=w:p1 slug=x role=code") {
		t.Errorf("PaneClosed wrote %q; want one pane-closed line for x-done with pane=w:p1 slug=x role=code", line)
	}
}
