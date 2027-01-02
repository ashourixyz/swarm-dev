package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stallReadsTestNow is the clock the entries run at in these tests.
var stallReadsTestNow = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// stallReadsTestPS is ps' process list: pane w:1's shell, 4242, has a make test under its claude; pane
// w:2's shell, 5555, has nothing under it.
const stallReadsTestPS = " 4242     1    02:00:00 -zsh\n 5555     1    02:00:00 -zsh\n" +
	" 6000  4242    01:59:00 claude\n 6100  6000    00:30:00 make test JOBS=4\n"

// stallReadsTestHerdr is herdr for the tests: each pane's process info, and stallReadsTestPS. It counts
// each process-info read made with a bound other than stallReadsHerdrBound.
type stallReadsTestHerdr struct {
	iface.AgentRunner
	iface.Waits
	badBound *int
}

func (h stallReadsTestHerdr) ProcessInfo(pane string, bound time.Duration) iface.HerdrCall {
	if bound != stallReadsHerdrBound {
		*h.badBound++
	}
	shell := map[string]string{"w:1": "4242", "w:2": "5555"}[pane]
	if shell == "" {
		return iface.HerdrCall{Exit: 1}
	}
	return iface.HerdrCall{Stdout: `{"result":{"process_info":{"shell_pid":` + shell + `,"foreground_job":null}}}`}
}

func (stallReadsTestHerdr) Processes(string, time.Duration) (string, error) {
	return stallReadsTestPS, nil
}

// stallReadsTestHost is gh for the tests: each pr view prints updated, and each call's arguments and the
// bound its deadline left are kept.
type stallReadsTestHost struct {
	updated string
	calls   *[]string
	bounds  *[]time.Duration
}

func (h stallReadsTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, strings.Join(args, " "))
	if d, ok := ctx.Deadline(); ok {
		*h.bounds = append(*h.bounds, time.Until(d))
	}
	return iface.GhResult{Stdout: []byte(h.updated + "\n")}
}

// stallReadsTest is one run's project and its reads' fakes.
type stallReadsTest struct {
	proj     string
	badBound int
	gh       []string
	bounds   []time.Duration
	updated  string
}

// stallReadsTestProject is a project, a git checkout by its .git folder, whose board holds code story s
// with prs, built by agent s on session sess-s, whose log holds session (none for ""), with stall_minutes
// 30.
func stallReadsTestProject(t *testing.T, prs, session string) *stallReadsTest {
	t.Helper()
	proj := t.TempDir()
	stallReadsTestWrite(t, proj+"/.git/HEAD", "ref: refs/heads/main\n")
	stallReadsTestWrite(t, proj+"/docs/stories/s.md", "---\nstatus: ready\nkind: code\nprs: "+prs+"\n---\n\n# s\n")
	stallReadsTestWrite(t, proj+"/.swarm/agents.tsv", "2026-12-23\tcode\ts\tclaude\topus\thigh\tsess-s\n")
	if session != "" {
		stallReadsTestWrite(t, proj+"/projects/p/sess-s.jsonl", session+"\n")
	}
	return &stallReadsTest{proj: proj}
}

// call is the entry's call over the project's frame, with its stdout and stderr.
func (s *stallReadsTest) call(args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	out, errs := &bytes.Buffer{}, &bytes.Buffer{}
	return &call{args: args, stdin: strings.NewReader(""), stdout: out, stderr: errs, store: store.Files{}, frame: frame{
		project: s.proj, board: s.proj + "/docs", eventsLog: s.proj + "/.swarm/events.tsv",
		agentsLog: s.proj + "/.swarm/agents.tsv", claudeProjects: s.proj + "/projects", agentNameMax: "32",
		builderRoles: "code docs chore", settings: []setting{{key: stallMinutesKey, value: "30"}},
		env: map[string]string{frameEnvPaneDir: s.proj + "/.swarm/panes"},
	}}, out, errs
}

// io is the fakes, with the real git and the test's clock.
func (s *stallReadsTest) io() stallReadsIO {
	return stallReadsIO{herdr: stallReadsTestHerdr{badBound: &s.badBound}, host: stallReadsTestHost{updated: s.updated, calls: &s.gh, bounds: &s.bounds},
		repo: git.Repo{}, now: func() time.Time { return stallReadsTestNow }}
}

// run runs entry with args and gives its exit code, stdout and stderr.
func (s *stallReadsTest) run(entry func(*call, stallReadsIO) int, args ...string) (int, string, string) {
	c, out, errs := s.call(args...)
	code := entry(c, s.io())
	return code, out.String(), errs.String()
}

// stallReadsTestWrite writes body to path, making its folder.
func stallReadsTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stallReadsTestAgo is the epoch second minutes before stallReadsTestNow.
func stallReadsTestAgo(minutes int) string {
	return strconv.FormatInt(stallReadsTestNow.Add(-time.Duration(minutes)*time.Minute).Unix(), 10)
}

// stallReadsTestLaunch is a background shell's launch result minutes before stallReadsTestNow, naming no
// output file, so it counts while it is under TestRunStalls times stall_minutes old.
func stallReadsTestLaunch(minutes int) string {
	at := stallReadsTestNow.Add(-time.Duration(minutes) * time.Minute).Format("2006-01-02T15:04:05.000Z")
	return `{"type":"user","timestamp":"` + at + `","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2",` +
		`"content":"Command running in background with ID: b2"}]},"toolUseResult":{"backgroundTaskId":"b2"}}`
}

// _stall-reads <name> <pane> prints the three reads: test from the pane's process info, bg from the
// session agents.tsv names under CLAUDE_PROJECTS. If it swapped its arguments, read another pane or
// another session, a row goes red.
func TestStallReadsReads(t *testing.T) {
	for _, tc := range []struct {
		name, session, pane, out string
	}{
		{"a pane that runs a test suite", "", "w:1", "bg=0 test=1 sign=0\n"},
		{"a pane that runs none", "", "w:2", "bg=0 test=0 sign=0\n"},
		{"a background task an hour old in its session", stallReadsTestLaunch(60), "w:2", "bg=1 test=0 sign=0\n"},
	} {
		s := stallReadsTestProject(t, "[]", tc.session)
		code, out, errs := s.run(stallReadsReads, "s", tc.pane)
		if code != 0 || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0 and %q", tc.name, code, out, errs, tc.out)
		}
	}
}

// _wait-activity <name> <target> <since> prints the reads that are on when the agent made no progress
// since <since>, and nothing when it did: its session's launch an hour ago is its newest own work. If
// the entry read <since> or <target> from another place, a row goes red.
func TestStallReadsActivity(t *testing.T) {
	for _, tc := range []struct {
		name, pane, since, out string
	}{
		{"no progress, a background task and a test run", "w:1", stallReadsTestAgo(46), "activity=bg,test\n"},
		{"no progress, a background task", "w:2", stallReadsTestAgo(46), "activity=bg\n"},
		{"its own work after the wait began", "w:1", stallReadsTestAgo(61), ""},
	} {
		s := stallReadsTestProject(t, "[]", stallReadsTestLaunch(60))
		code, out, errs := s.run(stallReadsActivity, "s", tc.pane, tc.since)
		if code != 0 || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0 and %q", tc.name, code, out, errs, tc.out)
		}
	}
	s := stallReadsTestProject(t, "[]", "")
	if code, out, errs := s.run(stallReadsActivity, "s", "w:1", "soon"); code != exitUsage || out != "" || !strings.Contains(errs, "<since> is \"soon\"") {
		t.Errorf("a <since> that is no epoch: code %d, stdout %q, stderr %q; want %d and the line", code, out, errs, exitUsage)
	}
}

// With the wrong number of arguments, or a frame whose stall_minutes is no number, each entry stops in
// one line with exitUsage before any read.
func TestStallReadsUsage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		entry     func(*call, stallReadsIO) int
		bad, good []string
	}{
		{"_stall-reads", stallReadsReads, []string{"s"}, []string{"s", "w:1"}},
		{"_wait-activity", stallReadsActivity, []string{"s", "w:1", "1", "x"}, []string{"s", "w:1", "1"}},
	} {
		s := stallReadsTestProject(t, "[]", "")
		code, out, errs := s.run(tc.entry, tc.bad...)
		if code != exitUsage || out != "" || !strings.HasPrefix(errs, "swarm: "+tc.name+" takes ") || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s %q: code %d, stdout %q, stderr %q; want %d and its usage line", tc.name, tc.bad, code, out, errs, exitUsage)
		}
		c, outB, errB := s.call(tc.good...)
		c.frame.settings = []setting{{key: stallMinutesKey, value: "soon"}}
		if code := tc.entry(c, s.io()); code != exitUsage || outB.Len() != 0 || !strings.Contains(errB.String(), "stall_minutes is \"soon\"") {
			t.Errorf("%s with stall_minutes soon: code %d, stdout %q, stderr %q; want %d and the line", tc.name, code, outB, errB, exitUsage)
		}
	}
}

// The story rows are story_rows': each story on the board in its folder's order, README.md left out,
// its agent name cut at AGENT_NAME_MAX, and its status and prs as fm reads them, board state first. If
// a row dropped the cut, read the committed status over the board state's or took README.md as a
// story, this goes red.
func TestStallReadsRows(t *testing.T) {
	s := stallReadsTestProject(t, "[https://github.com/o/r/pull/7]", "")
	long := "a-story-with-a-name-longer-than-32-chars"
	stallReadsTestWrite(t, s.proj+"/docs/stories/README.md", "# stories\n")
	stallReadsTestWrite(t, s.proj+"/docs/stories/"+long+".md", "---\nstatus: ready\n---\n")
	stallReadsTestWrite(t, s.proj+"/docs/stories/2fix.md", "---\nstatus: ready\n---\n")
	stallReadsTestWrite(t, s.proj+"/.swarm/board-state/stories/2fix", "status: done\nstatus@base: ready\n")
	c, _, _ := s.call()
	want := [][]string{
		{"2fix", "s2fix", "done", ""},
		{long, long[:32], "ready", ""},
		{"s", "s", "ready", "[https://github.com/o/r/pull/7]"},
	}
	if got := stallReadsRows(c, 32); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
}

// The sign hold's reads: a story's repo from its repo field under repos_dir, its worktree beside that
// repo, and an incident logged as record_incident logs it, with the agent's slug= and role=. If the
// repo field went unread, the worktree moved or the incident lost its fields, this goes red.
func TestStallReadsHeld(t *testing.T) {
	s := stallReadsTestProject(t, "[]", "")
	repos := t.TempDir()
	stallReadsTestWrite(t, repos+"/other/.git/HEAD", "ref: refs/heads/main\n")
	stallReadsTestWrite(t, s.proj+"/docs/stories/o.md", "---\nstatus: ready\nkind: code\nrepo: other\n---\n")
	c, _, errs := s.call()
	c.frame.settings = append(c.frame.settings, setting{key: reposDirKey, value: repos})
	h, _, err := stallReadsHeld(c, s.io())
	if err != nil {
		t.Fatal(err)
	}
	for slug, want := range map[string]string{"s": s.proj, "o": repos + "/other"} {
		if got, err := h.RepoDir(slug); got != want || err != nil {
			t.Errorf("RepoDir(%s) = %q, %v; want %q", slug, got, err, want)
		}
	}
	if got, want := h.WorktreeFor(repos+"/other", "o"), repos+"/other-wt/o"; got != want {
		t.Errorf("WorktreeFor = %q, want %q", got, want)
	}
	if h.PaneDir != s.proj+"/.swarm/panes" || h.Events != s.proj+"/.swarm/events.tsv" || h.StallMinutes != 30 || h.GitBound != stallReadsGitBound {
		t.Errorf("Held's paths and numbers: %q %q %d %s", h.PaneDir, h.Events, h.StallMinutes, h.GitBound)
	}
	h.Incident("s", "sign-clear: s", "s")
	ev, err := os.ReadFile(s.proj + "/.swarm/events.tsv")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^2026-12-23T12:00:00Z\tincident\ts\t[^\t]*\tsign-clear: s ~~ slug=s role=code( version=\S+)?\n$`).Match(ev) || errs.Len() != 0 {
		t.Errorf("the incident line %q, stderr %q", ev, errs)
	}
}

// stallReadsTestSession adds role's session sid to s's agents.tsv lines, its one piece of own work minutes
// before stallReadsTestNow.
func (s *stallReadsTest) stallReadsTestSession(t *testing.T, role, sid string, minutes int) {
	t.Helper()
	s.stallReadsTestLine(t, role, sid)
	stallReadsTestWrite(t, s.proj+"/projects/p/"+sid+".jsonl", stallReadsTestLaunch(minutes)+"\n")
}

// stallReadsTestLine adds a line for agent s, in role and with session sid, to agents.tsv.
func (s *stallReadsTest) stallReadsTestLine(t *testing.T, role, sid string) {
	t.Helper()
	path := s.proj + "/.swarm/agents.tsv"
	old, err := os.ReadFile(path)
	tellMust(t, err)
	stallReadsTestWrite(t, path, string(old)+"2026-12-23\t"+role+"\ts\tclaude\topus\thigh\t"+sid+"\n")
}

// The own work swarm.sh work reads is the newest over all of the builder's older sessions too: the first
// session worked 5 minutes ago and the newest an hour ago. A session whose log is gone and a review agent's
// of that name change nothing, and one that cannot be read is named beside the time. With no log at all it
// says so. If the newest session were read alone, or the last one on the list won, this goes red.
func TestStallReadsOlderSessions(t *testing.T) {
	s := stallReadsTestProject(t, "[]", stallReadsTestLaunch(5))
	s.stallReadsTestSession(t, "code", "sess-new", 60)
	check := func(name, want string, errs ...string) {
		t.Helper()
		c, _, _ := s.call()
		keep, err := stallReadsKeep(c, s.io())
		tellMust(t, err)
		at, err := keep.session("s")
		if got := strconv.FormatInt(at.Unix(), 10); got != want {
			t.Errorf("%s: the newest own work is at %s, want %s", name, got, want)
		}
		if (err != nil) != (len(errs) > 0) {
			t.Errorf("%s: error %v, want one: %v", name, err, len(errs) > 0)
		}
		for _, e := range errs {
			if err != nil && !strings.Contains(err.Error(), e) {
				t.Errorf("%s: error %v, want %q in it", name, err, e)
			}
		}
	}
	check("the older session worked last", stallReadsTestAgo(5))
	s.stallReadsTestLine(t, "code", "sess-gone")
	check("a third session's log is gone", stallReadsTestAgo(5))
	s.stallReadsTestSession(t, "review", "sess-review", 1)
	check("a review agent once had the name", stallReadsTestAgo(5))
	s.stallReadsTestLine(t, "code", "sess-bad")
	stallReadsTestWrite(t, s.proj+"/projects/p/sess-bad.jsonl/x", "")
	check("a session that cannot be read", stallReadsTestAgo(5), "sess-bad.jsonl")
	tellMust(t, os.RemoveAll(s.proj+"/projects/p"))
	check("no session has a log", strconv.FormatInt(time.Time{}.Unix(), 10), "no log of its session sess-s or sess-new or sess-gone or sess-bad is under ")
}

// wait --stall reads the builder's newest session alone: its older sessions' work, a minute ago, is no sign
// that the builder that runs now, silent for 46 minutes, still works. If the stall check read them too, this
// goes red.
func TestStallReadsOlderSessionsLeaveTheStall(t *testing.T) {
	s := stallReadsTestProject(t, "[]", stallReadsTestLaunch(1))
	c, _, _ := s.call()
	stalled, err := stallReadsDeps(c, s.io())
	tellMust(t, err)
	w := &waitWire{c: c, stalled: stalled}
	w.panes.Fields.Max = 32
	since := stallReadsTestNow.Add(-46 * time.Minute).Unix()
	if got, ok := w.agentStalled("s", since, "w:2"); ok {
		t.Fatalf("with the busy session its newest: %q; want no stall", got)
	}
	s.stallReadsTestSession(t, "code", "sess-new", 100)
	if got, ok := w.agentStalled("s", since, "w:2"); !ok || !strings.HasPrefix(got, "stalled: working 46 min ") {
		t.Errorf("with a newer session silent past the limit: %q, %v; want it stalled", got, ok)
	}
}
