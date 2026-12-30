package start

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
)

// startSession is the session id every Claude start in these tests mints.
const startSession = "00000000-0000-4000-8000-000000000001"

// startRefused is a herdr call that failed, its stderr text the reply herdr gave.
func startRefused(text string) iface.HerdrCall {
	return iface.HerdrCall{Stderr: text + "\n", Exit: 1, Err: errors.New("exit status 1")}
}

// startFake is herdr for Start: panes w:1, w:2, ... open in the order asked, each wait-output takes the
// next of waits and each agent start the next of starts (success once each is spent), and a report
// gives report. It logs each call that changes something, in order.
type startFake struct {
	iface.AgentRunner // nil: Start calls only the methods below
	n                 int
	waits, starts     []iface.HerdrCall
	report            iface.HerdrCall
	log               []string
	env               []string          // the launch wrapper's text at each pane run
	agents            []byte            // herdr's agent list, as each read of it gives it
	reads             int               // how many times the start read that list
	records           map[string]string // tab records the state folder holds before the start, by label
	noTab             iface.HerdrCall   // a tab herdr refuses to open, when it holds an error
}

func (f *startFake) open(label string) string {
	f.n++
	pane := fmt.Sprintf("w:%d", f.n)
	f.log = append(f.log, "open "+pane+" "+label)
	return pane
}
func (f *startFake) TabCreate(_, _, label string) (string, iface.HerdrCall) {
	if f.noTab.Err != nil {
		return "", f.noTab
	}
	return f.open(label), iface.HerdrCall{}
}
func (f *startFake) PaneSplit(pane, dir, _ string) (string, iface.HerdrCall) {
	return f.open("split " + pane + " " + dir), iface.HerdrCall{}
}
func (f *startFake) PaneRename(string, string) iface.HerdrCall { return iface.HerdrCall{} }
func (f *startFake) PaneList(time.Duration) ([]byte, error)    { return nil, errors.New("no list") }
func (f *startFake) PaneWaitOutput(string, string, time.Duration) iface.HerdrCall {
	return f.next(&f.waits)
}
func (f *startFake) PaneRun(pane, line string) iface.HerdrCall {
	text, _ := os.ReadFile(line[strings.LastIndexByte(line, ' ')+1:])
	f.env = append(f.env, string(text))
	return iface.HerdrCall{}
}
func (f *startFake) PaneClose(pane string, _ time.Duration) (string, string, error) {
	f.log = append(f.log, "close "+pane)
	return "", "", nil
}
func (f *startFake) RenameAgent(pane, name string, _ time.Duration) error {
	f.log = append(f.log, "rename "+pane+" "+name)
	return nil
}
func (f *startFake) AgentStart(a iface.AgentStartArgs) iface.HerdrCall {
	f.log = append(f.log, "start "+a.Name+" "+a.Kind+" "+a.Pane+" "+strings.Join(a.Args, " "))
	return f.next(&f.starts)
}
func (f *startFake) ReportAgent(pane string, r iface.AgentReport) iface.HerdrCall {
	f.log = append(f.log, "report "+pane+" "+r.Session+" "+strings.Join(r.Argv, " "))
	return f.report
}
func (f *startFake) AgentPrompt(target, _ string, _ time.Duration) iface.HerdrCall {
	f.log = append(f.log, "prompt "+target)
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"working"}}}`}
}
func (f *startFake) AgentGet(string) iface.HerdrCall {
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"idle"}}}`}
}

// next takes the first of calls, or a success once they are spent.
func (f *startFake) next(calls *[]iface.HerdrCall) iface.HerdrCall {
	if len(*calls) == 0 {
		return iface.HerdrCall{}
	}
	c := (*calls)[0]
	*calls = (*calls)[1:]
	return c
}

// startRun is one Start in a project under a new temp folder, its brief written, with the role's line
// kind ("claude opus high", say) and the request r filled in. It gives what Start wrote and returned.
type startRun struct {
	p              string
	stdout, stderr bytes.Buffer
	events         []string
	records        []agentrecord.Agent
	naps           []float64
	err            error
}

func startTest(t *testing.T, f *startFake, line string, r Request) *startRun {
	t.Helper()
	return startTestWith(t, f, line, r, agentnames.Conductors{})
}

// startTestWith is startTest with conductors telling whose a tab record's conductor line is.
func startTestWith(t *testing.T, f *startFake, line string, r Request, conductors agentnames.Conductors) *startRun {
	t.Helper()
	run := &startRun{p: filepath.Join(t.TempDir(), "proj")}
	if err := os.MkdirAll(run.p, 0o755); err != nil {
		t.Fatal(err)
	}
	brief := filepath.Join(run.p, "brief.md")
	if err := os.WriteFile(brief, []byte("Build story s.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.Cwd, r.PromptFile, r.ClaudeChecked, r.HerdrChecked = run.p, brief, true, true
	if r.Name == "" {
		r.Name = "s"
	}
	if r.Tab == "" {
		r.Tab = "t"
	}
	st := run.p + "/.swarm/state"
	for label, text := range f.records {
		if err := os.MkdirAll(st, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(st, label), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := Config{Project: run.p, StateDir: st, LeadDir: run.p + "/.swarm/lead", PaneDir: run.p + "/.swarm/panes",
		ResumeDir: run.p + "/resume", Binary: "/plug/swarm", Shell: "/bin/sh -f", ClaudeJSON: run.p + "/none.json", CodexConfig: run.p + "/none.toml",
		Sep: " · ", Pid: "42", HerdrWorkspace: "w", PerTab: 4, NameMax: 32, SettleReads: 1, HerdrStart: time.Minute,
		Timeouts: prompt.Timeouts{PromptMs: 1000, SlowMs: 3000}, Env: []string{"PATH=/bin", "SWARM_RESUME=old"},
		Conductors: conductors}
	d := Deps{Store: store.Files{}, Repo: startRepo{}, Runner: f,
		Policy:  func(string) (string, error) { return line, nil },
		Session: func() (string, error) { return startSession, nil },
		Names: agentnames.Deps{Store: store.Files{}, Names: f, List: func() []byte { f.reads++; return f.agents }, State: st, Max: 32,
			Sessions: func() (string, bool) { return "[]", true }, Panes: run.p + "/.swarm/panes", Retired: run.p + "/.swarm/retired.tsv"},
		Record: func(a agentrecord.Agent) error { run.records = append(run.records, a); return nil },
		Deliver: func(string, string) prompt.DeliverDeps {
			return prompt.DeliverDeps{Agents: f, Nap: func(float64) error { return nil }, Say: func(string) {},
				Session: func() prompt.Session { return prompt.Session{} }, Took: func(prompt.Session) bool { return false }}
		},
		Event: func(target, outcome string) { run.events = append(run.events, target+" "+outcome) },
		Now:   func() time.Time { return time.Unix(1, 0) },
		Nap:   func(s float64) error { run.naps = append(run.naps, s); return nil },
		Sleep: func(time.Duration) {}, Quiet: func() {}, Stdout: &run.stdout, Stderr: &run.stderr}
	run.err = Start(d, c, r)
	return run
}

// startRepo is git outside any repo: every run fails, so trust's root is the folder itself and a codex
// has no repo to trust.
type startRepo struct{ iface.Repo }

func (startRepo) Run(iface.GitCall) (iface.GitResult, error) { return iface.GitResult{Code: 128}, nil }

// startMarkerMissed is a wait-output that saw no marker before its timeout.
var startMarkerMissed = startRefused(`{"error":{"code":"timeout","message":"no match"}}`)

// A Claude builder: the session id goes to herdr's --session-id and the resume command's --resume, the
// command is reported to herdr after the start and before the brief, its two resume files are written,
// the launch wrapper sets SWARM_RESUME to the .argv (in place of the one swarm.sh had), the agent is
// recorded, and stdout ends with the name, pane and kind:model:effort.
func TestStartClaude(t *testing.T) {
	f := &startFake{}
	run := startTest(t, f, "claude opus high", Request{Role: "code"})
	if run.err != nil {
		t.Fatalf("Start: %v (stderr %q)", run.err, run.stderr.String())
	}
	if got := run.stdout.String(); got != "s w:1 claude:opus:high\n" {
		t.Errorf("stdout %q, want the agent's line", got)
	}
	resume := run.p + "/resume/" + startSession
	want := []string{"open w:1 t", "start s claude w:1 --session-id " + startSession + " --model opus --effort high",
		"report w:1 " + startSession + " env /plug/swarm _restore " + resume + ".restore claude --resume " + startSession + " --model opus --effort high", "prompt w:1"}
	for i, w := range want {
		if i >= len(f.log) || !strings.HasPrefix(f.log[i], w) {
			t.Fatalf("herdr call %d: want one starting %q, got %q", i, w, f.log)
		}
	}
	if got := startResumeNames(t, run.p+"/resume"); got != startSession+".argv "+startSession+".restore" {
		t.Errorf("the resume folder holds %q, want the session's .argv and .restore alone", got)
	}
	if len(f.env) != 1 || !strings.Contains(f.env[0], "SWARM_RESUME="+resume+".argv") || strings.Contains(f.env[0], "SWARM_RESUME=old") {
		t.Errorf("launch wrapper should set SWARM_RESUME to %s.argv alone, got %q", resume, f.env)
	}
	if wantRec := (agentrecord.Agent{Role: "code", Name: "s", Kind: "claude", Model: "opus", Effort: "high", Session: startSession}); !slices.Equal(run.records, []agentrecord.Agent{wantRec}) {
		t.Errorf("records %v, want %v", run.records, wantRec)
	}
}

// startResumeNames is dir's entries, sorted and joined with a space; "" for no folder.
func startResumeNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

// WriteResume, which a start, upgrade and _resume-file share, writes two files at 0600 and no .py: the
// command one argument a line, and the data its _restore decodes to the agent's own values.
func TestWriteResume(t *testing.T) {
	lists, err := agentenv.Load()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "a", "resume")
	base := dir + "/s-1"
	f := ResumeFiles{Name: "a1", Session: "s-1", Names: "FX_TOKEN", GhLog: "/l/gh.tsv", Dir: dir, Project: `/p/it's "q"`,
		Shell: "/bin/sh -f", GhShim: "/plug/bin/gh-shim", Argv: []string{"env", "/plug/swarm", "_restore", base + ".restore", "claude"}}
	if err := WriteResume(store.Files{}, lists, f); err != nil {
		t.Fatal(err)
	}
	if got := startResumeNames(t, dir); got != "s-1.argv s-1.restore" {
		t.Fatalf("the resume folder holds %q, want s-1.argv and s-1.restore alone", got)
	}
	texts := map[string][]byte{}
	for _, ext := range []string{".argv", ".restore"} {
		info, err := os.Stat(base + ext)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s is at %o, want 600", ext, info.Mode().Perm())
		}
		if texts[ext], err = os.ReadFile(base + ext); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := string(texts[".argv"]), "env\n/plug/swarm\n_restore\n"+base+".restore\nclaude\n"; got != want {
		t.Errorf(".argv is %q, want %q", got, want)
	}
	got, err := agentenv.DecodeRestore(texts[".restore"])
	if err != nil {
		t.Fatal(err)
	}
	if want := lists.RestoreData(agentenv.Restore{Names: "FX_TOKEN", Project: f.Project, Resume: base + ".argv", Shell: f.Shell,
		Zdotdir: base + ".zdotdir", Name: "a1", GhLog: f.GhLog, GhShim: f.GhShim}); !reflect.DeepEqual(got, want) {
		t.Errorf(".restore decodes to %+v, want %+v", got, want)
	}
}

// startRefuseData is the real store, but its write of a restore data file fails.
type startRefuseData struct{ store.Files }

func (s startRefuseData) WritePrivate(path string, data []byte) error {
	if strings.HasSuffix(path, ".restore") {
		return os.ErrPermission
	}
	return s.Files.WritePrivate(path, data)
}

// Restore data that cannot be written, or a project path the data cannot hold, fails WriteResume with no
// new .argv: one that named a data file which is not there would restore nothing.
func TestWriteResumeNoArgvWithoutData(t *testing.T) {
	lists, err := agentenv.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, project string
		store         iface.Store
	}{{"a failed write", "/p", startRefuseData{}}, {"a path that is not UTF-8", "/p/\xff", store.Files{}}} {
		dir := t.TempDir()
		err := WriteResume(c.store, lists, ResumeFiles{Name: "a1", Session: "s-1", Dir: dir, Project: c.project, Argv: []string{"x"}})
		if got := startResumeNames(t, dir); err == nil || got != "" {
			t.Errorf("%s: error %v and the folder holds %q, want an error and nothing written", c.name, err, got)
		}
	}
}

// A rung's model runs in place of the policy's, at its effort.
func TestStartRungModel(t *testing.T) {
	run := startTest(t, &startFake{}, "claude opus high", Request{Role: "code", Model: "sonnet"})
	if got := run.stdout.String(); run.err != nil || got != "s w:1 claude:sonnet:high\n" {
		t.Errorf("stdout %q, error %v; want the rung's model", got, run.err)
	}
}

// A name that is not ASCII starts under agentnames.Cut's name, one dash a byte, as name_clash, tell and
// where look it up; report.AgentNameCut's, one dash a code point, would start an agent they cannot find.
func TestStartNameBytes(t *testing.T) {
	run := startTest(t, &startFake{}, "claude opus high", Request{Role: "code", Name: "café"})
	if got := run.stdout.String(); run.err != nil || got != "caf-- w:1 claude:opus:high\n" {
		t.Errorf("stdout %q, error %v; want the agent started as %s", got, run.err, agentnames.Cut("café", 32))
	}
}

// The first pane's shell never prints its marker: the pane is closed, the start goes again in a fresh
// pane, which takes it, and one start-retry event says the fresh pane saved it.
func TestStartFreshPane(t *testing.T) {
	f := &startFake{waits: []iface.HerdrCall{startMarkerMissed}}
	run := startTest(t, f, "codex default high", Request{Role: "codex"})
	if run.err != nil {
		t.Fatalf("Start: %v", run.err)
	}
	if !slices.Contains(f.log, "close w:1") || !strings.HasPrefix(f.log[len(f.log)-2], "start s codex w:2 ") {
		t.Errorf("want w:1 closed and the agent started in w:2, got %q", f.log)
	}
	if len(run.events) != 1 || !strings.HasPrefix(run.events[0], "s ok (s: the pane's shell did not take the agent's environment") {
		t.Errorf("events %q, want one ok line", run.events)
	}
	if !strings.Contains(run.stderr.String(), "pane w:1 is closed, and the start is tried once more in a fresh pane") {
		t.Errorf("stderr %q should say the start is tried again", run.stderr.String())
	}
}

// Neither pane's shell prints its marker: both are closed, the event says why, and the start fails.
func TestStartFreshPaneFails(t *testing.T) {
	f := &startFake{waits: []iface.HerdrCall{startMarkerMissed, startMarkerMissed}}
	run := startTest(t, f, "codex default high", Request{Role: "codex"})
	if run.err == nil || !strings.Contains(run.err.Error(), "did not take the agent's environment") {
		t.Fatalf("error %v, want the second pane's reason", run.err)
	}
	if !slices.Contains(f.log, "close w:2") || len(run.events) != 1 || strings.HasPrefix(run.events[0], "s ok") {
		t.Errorf("want w:2 closed and one failed event, got %q and %q", f.log, run.events)
	}
}

// With OuterRetry the caller starts again itself: the pane is closed, no fresh pane opens, and no
// event is logged.
func TestStartOuterRetry(t *testing.T) {
	f := &startFake{waits: []iface.HerdrCall{startMarkerMissed}}
	run := startTest(t, f, "codex default high", Request{Role: "codex", OuterRetry: true})
	if run.err == nil || f.n != 1 || !slices.Contains(f.log, "close w:1") || len(run.events) != 0 {
		t.Errorf("error %v, panes %d, calls %q, events %q; want one closed pane, no event and a failure", run.err, f.n, f.log, run.events)
	}
}

// A start herdr refused as not ready may hold the name in its pane: that pane is closed and the start
// goes again in a fresh one, with its environment set there.
func TestStartNotReady(t *testing.T) {
	f := &startFake{starts: []iface.HerdrCall{startRefused(`{"error":{"code":"agent_not_ready"}}`)}}
	run := startTest(t, f, "codex default high", Request{Role: "codex"})
	if run.err != nil {
		t.Fatalf("Start: %v", run.err)
	}
	if !slices.Contains(f.log, "close w:1") || len(f.env) != 2 || !strings.HasPrefix(f.log[len(f.log)-2], "start s codex w:2 ") {
		t.Errorf("want w:1 closed, w:2's environment set and the start there, got %q", f.log)
	}
}

// A refusal that found no pane goes again in the same pane after 3 s and then 6 s, each said on
// stderr; a third stops the start, closing the pane and naming herdr's reply.
func TestStartNotFound(t *testing.T) {
	nf := startRefused(`{"error":{"code":"pane_not_found"}}`)
	f := &startFake{starts: []iface.HerdrCall{nf, nf, nf}}
	run := startTest(t, f, "codex default high", Request{Role: "codex"})
	if run.err == nil || !strings.HasPrefix(run.err.Error(), "s: herdr could not start the agent: ") || !slices.Contains(f.log, "close w:1") {
		t.Fatalf("error %v, calls %q; want the start stopped and w:1 closed", run.err, f.log)
	}
	if !slices.Equal(run.naps, []float64{3, 6}) || strings.Count(run.stderr.String(), "trying again in") != 2 {
		t.Errorf("naps %v, stderr %q; want 3 s and 6 s, each said", run.naps, run.stderr.String())
	}
}

// A second refusal of another kind (agent_pane_busy) gets no third try.
func TestStartBusyTwice(t *testing.T) {
	busy := startRefused(`{"error":{"code":"agent_pane_busy"}}`)
	f := &startFake{starts: []iface.HerdrCall{busy, busy}}
	run := startTest(t, f, "codex default high", Request{Role: "codex"})
	if run.err == nil || len(run.naps) != 1 || strings.Contains(run.stderr.String(), "trying again in") {
		t.Errorf("error %v, naps %v, stderr %q; want one quiet retry, then the failure", run.err, run.naps, run.stderr.String())
	}
}

// A report herdr refuses closes the pane and stops the start before the record and the brief.
func TestStartReportRefused(t *testing.T) {
	f := &startFake{report: startRefused("no")}
	run := startTest(t, f, "claude opus high", Request{Role: "code"})
	if run.err == nil || !strings.Contains(run.err.Error(), "so a restart would drop its guards: no") {
		t.Fatalf("error %v, want the report's refusal", run.err)
	}
	if !slices.Contains(f.log, "close w:1") || len(run.records) != 0 || slices.Contains(f.log, "prompt w:1") {
		t.Errorf("calls %q, records %v; want the pane closed, nothing recorded and no brief", f.log, run.records)
	}
}

// A planning codex in scope-e works in .swarm/e: its sandbox is workspace-write rooted there, its plan
// mark is written, and its brief, rewritten under STATE_DIR, names the project first.
func TestStartScopeCodex(t *testing.T) {
	f := &startFake{}
	run := startTest(t, f, "codex default high", Request{Role: "codex", Tab: "scope-e"})
	if run.err != nil {
		t.Fatalf("Start: %v", run.err)
	}
	out := run.p + "/.swarm/e"
	if !strings.HasPrefix(f.log[1], "start s codex w:1 -s workspace-write -C "+out+" -c ") {
		t.Errorf("start %q, want a workspace-write sandbox in %s", f.log[1], out)
	}
	if _, err := os.Stat(out + "/started/s"); err != nil {
		t.Errorf("plan mark: %v", err)
	}
	brief, err := os.ReadFile(run.p + "/.swarm/state/brief-s.md")
	if want := "The project is " + run.p + "; every relative path below is relative to it. You can write only in " + out + ".\n\nBuild story s.\n"; err != nil || string(brief) != want {
		t.Errorf("brief %q (%v), want %q", brief, err, want)
	}
}

// A planning start that fails, before its pane opens or once herdr refuses the agent, still leaves its plan
// mark: it is all that tells wait --lead the plan expects that agent.
func TestStartScopeCodexFails(t *testing.T) {
	busy := startRefused(`{"error":{"code":"agent_name_taken"}}`)
	for name, f := range map[string]*startFake{
		"no pane":          {noTab: startRefused("no tab")},
		"no agent started": {starts: []iface.HerdrCall{busy, busy}},
	} {
		run := startTest(t, f, "codex default high", Request{Role: "codex", Tab: "scope-e"})
		if run.err == nil {
			t.Errorf("%s: the start went through; want it to fail", name)
		}
		if _, err := os.Stat(run.p + "/.swarm/e/started/s"); err != nil {
			t.Errorf("%s: plan mark: %v", name, err)
		}
	}
}

// A policy that knows no such role starts nothing: its line, then the start's.
func TestStartUnknownRole(t *testing.T) {
	f := &startFake{}
	r := &startRun{}
	d := Deps{Store: store.Files{}, Policy: func(string) (string, error) { return "", errors.New("unknown role 'x'") }, Stderr: &r.stderr}
	dir := t.TempDir()
	brief := filepath.Join(dir, "b.md")
	if err := os.WriteFile(brief, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := Start(d, Config{NameMax: 32}, Request{Name: "s", Role: "x", PromptFile: brief})
	if err == nil || err.Error() != "s: swarm.sh policy x gave no model and effort (see above); nothing was started" ||
		r.stderr.String() != "swarm: unknown role 'x'\n" || f.n != 0 {
		t.Errorf("error %v, stderr %q; want policy's line then the start's", err, r.stderr.String())
	}
}

// retryable reads herdr's texts for a start that found nothing to start in, line by line, and never a
// start that may have sent the brief.
func TestRetryable(t *testing.T) {
	for _, c := range []struct {
		out  string
		want bool
	}{
		{`{"error":{"code":"pane_not_found"}}`, true},
		{"error: pane w:3 not found", true},
		{"error: subpane w:3 not found", false},
		{"pane  not found", false},
		{"agent_not_found", true},
		{"s: the pane's shell did not take the agent's environment: x", true},
		{`{"error":{"code":"agent_pane_busy"}}`, false},
		{"pane w:3\nnot found", false},
		{"agent_not_found; it may or may not have the brief", false},
	} {
		if got := retryable(c.out); got != c.want {
			t.Errorf("retryable(%q) = %v, want %v", c.out, got, c.want)
		}
	}
}

// startClashList is herdr's list with one agent of this project, under the cut name
// story-with-a-long-slug-past-the- in pane w:9.
var startClashList = []byte(`{"result":{"agents":[{"name":"story-with-a-long-slug-past-the-","pane_id":"w:9"}]}}`)

// A start whose 32-character cut another of the project's agents holds under another full name is
// refused before its name is freed, naming the command, and opens no pane. One whose cut no other name
// holds goes on, and the check reads herdr's list no more often than freeing the name did alone.
func TestStartClash(t *testing.T) {
	f := &startFake{agents: startClashList, records: map[string]string{"t": "w:9 story-with-a-long-slug-past-the-other\n"}}
	run := startTest(t, f, "claude opus high", Request{Command: "story", Role: "code", Name: "story-with-a-long-slug-past-the-limit"})
	want := "story: story-with-a-long-slug-past-the-limit would run as story-with-a-long-slug-past-the-, its first 32 characters"
	if run.err == nil || !strings.HasPrefix(run.err.Error(), want) {
		t.Fatalf("Start = %v, want the clash refusal %q", run.err, want)
	}
	if len(f.log) != 0 {
		t.Errorf("herdr calls %q, want none: a refused start opens no pane", f.log)
	}
	free := &startFake{}
	if run := startTest(t, free, "claude opus high", Request{Command: "story", Role: "code", Name: "story-with-a-long-slug-past-the-limit"}); run.err != nil {
		t.Fatalf("Start with no holder: %v", run.err)
	}
	if free.reads != 2 {
		t.Errorf("herdr's agent list was read %d times, want 2, as free_agent_name read it alone", free.reads)
	}
}

// A conductor's record holds the word conductor, so its start is checked under its full conduct-<epic>,
// read from its tab, against the holder's full name, read from the holder's tab: another epic's
// conductor under the cut is refused, naming conduct.
func TestStartClashConductor(t *testing.T) {
	list := []byte(`{"result":{"agents":[{"name":"conduct-port-agent-starts-with-a","pane_id":"w:9"}]}}`)
	f := &startFake{agents: list, records: map[string]string{"port-agent-starts-with-a-long-name-two": "w:9 conductor\n"}}
	r := Request{Command: "conduct", Role: "conduct", Tab: "port-agent-starts-with-a-long-name-one",
		Name: "conduct-port-agent-starts-with-a", PaneName: agentnames.ConductorRecord}
	run := startTest(t, f, "claude opus high", r)
	want := "conduct: conduct-port-agent-starts-with-a-long-name-one would run as conduct-port-agent-starts-with-a, its first 32" +
		" characters (herdr's limit on an agent name), and conduct-port-agent-starts-with-a-long-name-two already runs under that name"
	if run.err == nil || !strings.HasPrefix(run.err.Error(), want) {
		t.Fatalf("Start = %v, want the clash refusal %q", run.err, want)
	}
}

// The backlog conductor's tab is labelled with its name, which is 32 characters for a project folder of
// 9 or more: a longer name that cuts to it is another agent's, so its start is refused too.
func TestStartClashBacklog(t *testing.T) {
	const backlog = "conduct-backlog-somewhere-abc123"
	list := []byte(`{"result":{"agents":[{"name":"` + backlog + `","pane_id":"w:9"}]}}`)
	f := &startFake{agents: list, records: map[string]string{"t": "w:9 " + backlog + "-and-more\n"}}
	r := Request{Command: "conduct", Role: "conduct", Tab: backlog, Name: backlog, PaneName: agentnames.ConductorRecord}
	run := startTestWith(t, f, "claude opus high", r, agentnames.Conductors{Backlog: backlog})
	want := "conduct: " + backlog + " would run as " + backlog + ", its first 32 characters"
	if run.err == nil || !strings.HasPrefix(run.err.Error(), want) {
		t.Fatalf("Start = %v, want the clash refusal %q", run.err, want)
	}
}
