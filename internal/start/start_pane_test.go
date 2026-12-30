package start

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
)

// startPaneFake is startFake with the refusals and versions startFake has no answer for: each prompt takes
// the next of prompts (taken once they are spent), the pane opens after the first opens fail (0: none does),
// each close fails with closeErr, and herdr and claude are what their --version prints.
type startPaneFake struct {
	*startFake
	prompts       []iface.HerdrCall
	opens         int
	closeErr      error
	herdr, claude string
}

func (f *startPaneFake) AgentPrompt(target, text string, wait time.Duration) iface.HerdrCall {
	took := f.startFake.AgentPrompt(target, text, wait)
	if len(f.prompts) == 0 {
		return took
	}
	return f.next(&f.prompts)
}

// startPaneShut is herdr's refusal of a pane open.
var startPaneShut = startRefused(`{"error":{"code":"pane_not_found","message":"pane w:0 not found"}}`)

func (f *startPaneFake) shut() bool { return f.opens > 0 && f.n >= f.opens }

func (f *startPaneFake) TabCreate(workspace, cwd, label string) (string, iface.HerdrCall) {
	if f.shut() {
		return "", startPaneShut
	}
	return f.startFake.TabCreate(workspace, cwd, label)
}

func (f *startPaneFake) PaneSplit(pane, dir, cwd string) (string, iface.HerdrCall) {
	if f.shut() {
		return "", startPaneShut
	}
	return f.startFake.PaneSplit(pane, dir, cwd)
}

func (f *startPaneFake) PaneClose(pane string, wait time.Duration) (string, string, error) {
	_, _, _ = f.startFake.PaneClose(pane, wait)
	return "", "", f.closeErr
}

func (f *startPaneFake) HerdrVersion(time.Duration) (string, error)  { return f.herdr, nil }
func (f *startPaneFake) ClaudeVersion(time.Duration) (string, error) { return f.claude, nil }
func (f *startPaneFake) Agents(time.Duration) ([]byte, error)        { return f.agents, nil }

// calls counts the herdr calls f logged that start with prefix.
func (f *startPaneFake) calls(prefix string) int {
	n := 0
	for _, l := range f.log {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// startPaneTest is startTest for agent s of role code in the project p, whose resume files go in resume,
// with neither version checked before the start, as swarm.sh agent starts one.
func startPaneTest(t *testing.T, f *startPaneFake, p, resume string) *startRun {
	t.Helper()
	run := &startRun{p: p}
	brief, st := filepath.Join(p, "brief.md"), filepath.Join(p, ".swarm/state")
	if err := os.WriteFile(brief, []byte("Build story s.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f.herdr == "" {
		f.herdr = "herdr 0.9.5\n"
	}
	if f.claude == "" {
		f.claude = "2.1.296 (Claude Code)\n"
	}
	c := Config{Project: p, StateDir: st, LeadDir: p + "/.swarm/lead", PaneDir: p + "/.swarm/panes", ResumeDir: resume,
		Binary: "/plug/swarm", Shell: "/bin/sh -f", ClaudeJSON: p + "/none.json", Sep: " · ", Pid: "42", HerdrWorkspace: "w",
		PerTab: 4, NameMax: 32, SettleReads: 1, HerdrStart: time.Minute, Timeouts: prompt.Timeouts{PromptMs: 1000, SlowMs: 3000}}
	d := Deps{Store: store.Files{}, Repo: startRepo{}, Runner: f,
		Policy:  func(string) (string, error) { return "claude opus high", nil },
		Session: func() (string, error) { return startSession, nil },
		Names: agentnames.Deps{Store: store.Files{}, Names: f, List: func() []byte { return f.agents }, State: st, Max: 32,
			Sessions: func() (string, bool) { return "[]", true }, Panes: p + "/.swarm/panes", Retired: p + "/.swarm/retired.tsv"},
		Record: func(a agentrecord.Agent) error { run.records = append(run.records, a); return nil },
		Deliver: func(string, string) prompt.DeliverDeps {
			return prompt.DeliverDeps{Agents: f, Nap: func(float64) error { return nil }, Say: func(string) {},
				Session: func() prompt.Session { return prompt.Session{} }, Took: func(prompt.Session) bool { return false }}
		},
		Event: func(target, outcome string) { run.events = append(run.events, target+": "+outcome) },
		Now:   func() time.Time { return time.Unix(1, 0) },
		Nap:   func(float64) error { return nil },
		Sleep: func(time.Duration) {}, Quiet: func() {}, Stdout: &run.stdout, Stderr: &run.stderr}
	run.err = Start(d, c, Request{Command: "agent", Tab: "t", Name: "s", Cwd: p, Role: "code", PromptFile: brief})
	return run
}

// If Start gave the brief's delivery no retry for a send that found no agent, one that comes good on the
// third send would fail; if it gave more than two, or started the agent again for one, a row goes red.
func TestStartPaneBriefNotFound(t *testing.T) {
	missing := startRefused(`{"error":{"code":"agent_not_found","message":"agent not found"}}`)
	for _, c := range []struct {
		name    string
		refused int
		err     string
	}{
		{"refused twice, then taken", 2, ""},
		{"refused three times", 3, "s: herdr did not send it the brief (agent_not_found); see herdr agent read s"},
	} {
		f := &startPaneFake{startFake: &startFake{}, prompts: slices.Repeat([]iface.HerdrCall{missing}, c.refused)}
		p := t.TempDir()
		run := startPaneTest(t, f, p, p+"/resume")
		got := ""
		if run.err != nil {
			got = run.err.Error()
		}
		if got != c.err || f.calls("prompt ") != 3 || f.calls("start ") != 1 {
			t.Errorf("%s: error %q after %d prompts and %d agent starts; want %q, 3 and 1", c.name, got, f.calls("prompt "), f.calls("start "), c.err)
		}
	}
}

// A first pane with no marker gets no second try in a fresh pane when it cannot be closed, as it may still
// be open, and a fresh pane herdr will not open ends the start with its one start-retry event, not saved.
// If either started an agent, lost its line, or logged another event, its row goes red.
func TestStartPaneNoFreshPane(t *testing.T) {
	const missed = `s: the pane's shell did not take the agent's environment: {"error":{"code":"timeout","message":"no match"}}`
	const again = "tried once more in a fresh pane"
	for _, c := range []struct {
		name   string
		f      *startPaneFake
		err    string
		events []string
		again  bool // stderr says it tries again
	}{
		{"herdr opens no fresh pane", &startPaneFake{opens: 1},
			"s: the start was tried once more, but herdr could not open a fresh pane (see above)",
			[]string{"s: " + missed + "; herdr could not open a fresh pane"}, true},
		{"the first pane cannot be closed", &startPaneFake{closeErr: errors.New("exit status 1")},
			missed + " (and pane w:1 could not be closed: close it by hand)", nil, false},
	} {
		c.f.startFake = &startFake{waits: []iface.HerdrCall{startMarkerMissed}}
		p := t.TempDir()
		run := startPaneTest(t, c.f, p, p+"/resume")
		if run.err == nil || run.err.Error() != c.err {
			t.Errorf("%s: error %v, want %q", c.name, run.err, c.err)
		}
		if want := []string{"open w:1 t", "close w:1"}; !slices.Equal(c.f.log, want) {
			t.Errorf("%s: herdr calls %q, want %q", c.name, c.f.log, want)
		}
		if said := run.stderr.String(); !slices.Equal(run.events, c.events) || strings.Contains(said, again) != c.again {
			t.Errorf("%s: events %q and stderr %q; want events %q, and %q there: %v", c.name, run.events, said, c.events, again, c.again)
		}
	}
}

// Each check that stops a start does so before a pane opens and before a resume file is written, so none is
// left behind, and a live agent's own files stay as they were. If a check moved past either, or a start
// skipped it, its row goes red. The live agent's files have the id the start mints, so any write shows.
func TestStartPaneRefusedLeavesNothing(t *testing.T) {
	const refuse = "s: herdr would refuse the command that resumes the agent after a restart: "
	for _, c := range []struct {
		name, resume string // resume: the resume folder's name
		f            startPaneFake
		agents       string // herdr's agent list, which names s's holder
		err          string
	}{
		{name: "an old herdr", resume: "resume", f: startPaneFake{herdr: "herdr 0.9.1\n"}, err: "herdr --version says 'herdr 0.9.1'"},
		{name: "a herdr that names no version", resume: "resume", f: startPaneFake{herdr: "herdr unknown\n"}, err: "herdr --version says 'herdr unknown'"},
		{name: "a warning before claude's version", resume: "resume",
			f:   startPaneFake{claude: "(node:42) DeprecationWarning: x 9.9.9 is deprecated\n2.1.300 (Claude Code)\n"},
			err: "claude --version says '(node:42) DeprecationWarning: x 9.9.9 is deprecated'"},
		{name: "an apostrophe in the resume command", resume: "it's", err: refuse + "env "},
		{name: "a control character in the resume command", resume: "c\rr", err: refuse + "env has a control character"},
		{name: "a busy name", resume: "resume", agents: `{"result":{"agents":[{"name":"s","pane_id":"w:9","agent_status":"working"}]}}`,
			err: "s: an agent with this name is still working"},
	} {
		p := t.TempDir()
		dir := filepath.Join(p, c.resume)
		live := map[string]string{filepath.Join(dir, startSession+".argv"): "live\n", filepath.Join(dir, startSession+".restore"): "{}\n",
			filepath.Join(p, ".swarm/state/t"): "w:9 s\n"}
		for path, text := range live {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		f := c.f
		f.startFake = &startFake{agents: []byte(c.agents)}
		run := startPaneTest(t, &f, p, dir)
		if run.err == nil || !strings.Contains(run.err.Error(), c.err) {
			t.Errorf("%s: error %v, want one with %q", c.name, run.err, c.err)
		}
		if len(f.log) != 0 {
			t.Errorf("%s: herdr calls %q, want none", c.name, f.log)
		}
		for path, want := range live {
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, []byte(want)) {
				t.Errorf("%s: %s holds %q (%v), want it as it was, %q", c.name, filepath.Base(path), got, err, want)
			}
		}
		if got, want := startResumeNames(t, dir), startSession+".argv "+startSession+".restore"; got != want {
			t.Errorf("%s: the resume folder holds %q, want %q", c.name, got, want)
		}
	}
}
