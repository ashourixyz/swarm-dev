package agentnames

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// freeAgent is one agent in freeFakeHerdr's list.
type freeAgent struct {
	Name   string `json:"name"`
	Pane   string `json:"pane_id"`
	Status string `json:"agent_status,omitempty"`
	Cwd    string `json:"cwd,omitempty"`
}

// freeFakeHerdr is a herdr whose agent list is agents, and whose rename renames the agent in a pane, unless
// refuse is set or stuck keeps the old name; each call is logged.
type freeFakeHerdr struct {
	agents        []freeAgent
	refuse, stuck bool
	calls         []string
}

func (h *freeFakeHerdr) list() []byte {
	h.calls = append(h.calls, "agent list")
	out, _ := json.Marshal(map[string]any{"result": map[string]any{"agents": h.agents}})
	return out
}

func (h *freeFakeHerdr) RenameAgent(pane, name string, _ time.Duration) error {
	h.calls = append(h.calls, "agent rename "+pane+" "+name)
	if h.refuse {
		return errors.New("exit status 1")
	}
	for i := range h.agents {
		if h.agents[i].Pane == pane && !h.stuck {
			h.agents[i].Name = name
		}
	}
	return nil
}

// renames is the renames h was asked for.
func (h *freeFakeHerdr) renames() []string {
	var out []string
	for _, c := range h.calls {
		if strings.HasPrefix(c, "agent rename ") {
			out = append(out, c)
		}
	}
	return out
}

// freeProject is a project whose tab t records s in pane w:9, with a codex brief beside it, and Deps
// over h and a Claude Code list of sessions (failed when sessions is "fail").
func freeProject(t *testing.T, h *freeFakeHerdr, agentsTSV, sessions string) Deps {
	t.Helper()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	freeWrite(t, filepath.Join(state, "t"), "w:1 lead\nw:9 s\n")
	freeWrite(t, filepath.Join(state, "codex-brief-s.md"), "Review s.\nw:9 s is the pane\n")
	freeWrite(t, filepath.Join(root, "panes", "s"), "seen\n")
	freeWrite(t, filepath.Join(root, "agents.tsv"), agentsTSV)
	return Deps{
		Store: store.Files{}, Names: h, List: h.list,
		Sessions: func() (string, bool) { return sessions, sessions != "fail" },
		State:    state, Panes: filepath.Join(root, "panes"), Retired: filepath.Join(root, "log", "retired.tsv"),
		Agents: filepath.Join(root, "agents.tsv"), Max: 32,
	}
}

func freeWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func freeRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return "missing"
	}
	return string(data)
}

// TestFreeNameRetiresFinished holds the retirement of a finished holder: herdr renames it by pane, only
// the pane's tab record line takes the new name (the brief's prose is kept), retired.tsv logs it and its
// pane record moves. With the rename by name, or with every file's text rewritten, it goes red.
func TestFreeNameRetiresFinished(t *testing.T) {
	h := &freeFakeHerdr{agents: []freeAgent{{Name: "s", Pane: "w:9", Status: "idle"}}}
	d := freeProject(t, h, "", "[]")
	if err := FreeName(d, "s"); err != nil {
		t.Fatalf("FreeName = %v; want nil", err)
	}
	if got := h.renames(); !slices.Equal(got, []string{"agent rename w:9 s-done"}) {
		t.Errorf("renames = %q; want the one by pane", got)
	}
	if got := freeRead(t, filepath.Join(d.State, "t")); got != "w:1 lead\nw:9 s-done\n" {
		t.Errorf("tab record = %q", got)
	}
	if got := freeRead(t, filepath.Join(d.State, "codex-brief-s.md")); got != "Review s.\nw:9 s is the pane\n" {
		t.Errorf("codex brief = %q; want it unchanged", got)
	}
	if got := freeRead(t, d.Retired); got != "w:9\ts-done\ts\n" {
		t.Errorf("retired.tsv = %q", got)
	}
	if got := freeRead(t, filepath.Join(d.Panes, "s-done")); got != "seen\n" {
		t.Errorf("pane record s-done = %q; want s's moved", got)
	}
}

// TestFreeNameRefusals holds every refusal and that none renames: another project's holder (naming
// where it runs), and each state of this project's holder that is not finished.
func TestFreeNameRefusals(t *testing.T) {
	const sid = "11111111-2222-3333-4444-555555555555"
	tsv := "2026-12-01\tbuilder\ts\tclaude\tsonnet\thigh\t" + sid + "\n"
	cases := []struct {
		name, status, tsv, sessions, want string
		other                             bool
	}{
		{"another project's", "working", "", "[]", "s: an agent this project did not start (no tab record in .swarm/state) holds this name (herdr agent list; it runs in /elsewhere); it is never retired from here. Wait for it to finish, or close its pane", true},
		{"herdr working", "working", "", "[]", "s: an agent with this name is still working; wait for it, or use another name", false},
		{"session busy", "idle", tsv, `[{"sessionId":"` + sid + `","status":"busy"}]`, "s: an agent with this name is still working; wait for it, or use another name", false},
		{"session waiting", "idle", tsv, `[{"sessionId":"` + sid + `","status":"waiting","waitingFor":"approve Bash"}]`, "s: an agent with this name is waiting on approve Bash; answer it (herdr agent read s), or use another name", false},
		{"herdr blocked", "blocked", "", "[]", "s: an agent with this name is waiting on a prompt; answer it (herdr agent read s), or use another name", false},
		{"claude failed", "idle", tsv, "fail", "s: Claude Code gives no state for the session holding this name (unknown); look at it (herdr agent read s), or use another name", false},
		{"herdr no status", "", "", "[]", "s: herdr gives no state for the agent holding this name (unknown); look at it (herdr agent read s), or use another name", false},
		{"herdr other", "starting", "", "[]", "s: the agent holding this name is 'starting', not finished, so it is not retired; look at it (herdr agent read s), or use another name", false},
	}
	for _, c := range cases {
		a := freeAgent{Name: "s", Pane: "w:9", Status: c.status}
		if c.other {
			a = freeAgent{Name: "s", Pane: "x:1", Status: c.status, Cwd: "/elsewhere"}
		}
		h := &freeFakeHerdr{agents: []freeAgent{a}}
		err := FreeName(freeProject(t, h, c.tsv, c.sessions), "s")
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: FreeName = %v; want %q", c.name, err, c.want)
		}
		if got := h.renames(); len(got) != 0 {
			t.Errorf("%s: renames = %q; want none", c.name, got)
		}
	}
}

// TestFreeNameFree holds a name no agent holds: free at once, with one list read and nothing renamed.
// A finished session whose herdr agent is gone is no holder either.
func TestFreeNameFree(t *testing.T) {
	h := &freeFakeHerdr{agents: []freeAgent{{Name: "other", Pane: "w:1", Status: "idle"}}}
	if err := FreeName(freeProject(t, h, "", "[]"), "s"); err != nil || len(h.renames()) != 0 {
		t.Errorf("FreeName = %v, renames %q; want nil and none", err, h.renames())
	}
}

// TestRetireSuffix holds the first free suffix in any project: with s-done and s-done2 held (one in
// another project), s is renamed s-done3; a long name is cut to 26 bytes before -done<N>.
func TestRetireSuffix(t *testing.T) {
	h := &freeFakeHerdr{agents: []freeAgent{{Name: "s", Pane: "w:9", Status: "idle"},
		{Name: "s-done", Pane: "w:7", Status: "idle"}, {Name: "s-done2", Pane: "x:2", Status: "done"}}}
	line, err := Retire(freeProject(t, h, "", "[]"), "s")
	if err != nil || line != "retired s as s-done3" {
		t.Errorf("Retire = %q, %v; want retired s as s-done3", line, err)
	}
	long := strings.Repeat("a", 32)
	h = &freeFakeHerdr{agents: []freeAgent{{Name: long, Pane: "w:9"}, {Name: long[:27] + "-done", Pane: "w:3"}}}
	if line, _ := Retire(freeProject(t, h, "", "[]"), long+"-extra"); line != "retired "+long+"-extra as "+long[:26]+"-done2" {
		t.Errorf("Retire of a long name = %q", line)
	}
}

// TestRetireFailures holds a rename herdr refuses (records kept, nothing logged), a name herdr still
// holds after the rename, and an agent this project did not start, which is not retired.
func TestRetireFailures(t *testing.T) {
	h := &freeFakeHerdr{agents: []freeAgent{{Name: "s", Pane: "w:9", Status: "idle"}}, refuse: true}
	d := freeProject(t, h, "", "[]")
	if _, err := Retire(d, "s"); err == nil || err.Error() != "s: herdr could not rename it to s-done, so its name is not free; close its pane (herdr agent list)" {
		t.Errorf("Retire with the rename refused = %v", err)
	}
	if got := freeRead(t, filepath.Join(d.State, "t")); got != "w:1 lead\nw:9 s\n" || freeRead(t, d.Retired) != "missing" {
		t.Errorf("after a refused rename the record is %q; want it kept and nothing logged", got)
	}
	h = &freeFakeHerdr{agents: []freeAgent{{Name: "s", Pane: "w:9", Status: "idle"}}, stuck: true}
	if err := FreeName(freeProject(t, h, "", "[]"), "s"); err == nil || err.Error() != "s: the name is still taken after retiring it; close its pane (herdr agent list), or use another name" {
		t.Errorf("FreeName with the name still held = %v", err)
	}
	h = &freeFakeHerdr{agents: []freeAgent{{Name: "s", Pane: "x:1", Status: "idle"}}}
	if line, err := Retire(freeProject(t, h, "", "[]"), "s"); err != nil || line != "no agent this project started is called s; nothing to retire" || len(h.renames()) != 0 {
		t.Errorf("Retire of another project's agent = %q, %v, renames %q", line, err, h.renames())
	}
}

// TestRetireOldName holds retired.tsv's old name: a conductor line logs the name given.
func TestRetireOldName(t *testing.T) {
	h := &freeFakeHerdr{agents: []freeAgent{{Name: "conduct-e", Pane: "w:9", Status: "idle"}}}
	d := freeProject(t, h, "", "[]")
	freeWrite(t, filepath.Join(d.State, "t"), "w:9 conductor\n")
	if _, err := Retire(d, "conduct-e"); err != nil || freeRead(t, d.Retired) != "w:9\tconduct-e-done\tconduct-e\n" {
		t.Errorf("Retire = %v, retired.tsv %q", err, freeRead(t, d.Retired))
	}
}

// TestReadState holds read_state's words: a session's state, waiting with what it waits for, gone,
// unknown when Claude Code's list fails, and herdr's status for an agent with no session.
func TestReadState(t *testing.T) {
	const sid = "11111111-2222-3333-4444-555555555555"
	tsv := "2026-12-01\tbuilder\ts\tclaude\tsonnet\thigh\t" + sid + "\n"
	cases := []struct{ tsv, sessions, want string }{
		{tsv, `[{"sessionId":"` + sid + `","status":"idle"}]`, "idle"},
		{tsv, `[{"sessionId":"` + sid + `","status":"waiting","waitingFor":"input"}]`, "waiting: input"},
		{tsv, `[{"sessionId":"` + sid + `","status":"waiting"}]`, "waiting"},
		{tsv, `[]`, "gone"},
		{tsv, "fail", "unknown"},
		{"", "[]", "herdr:working"},
		{strings.Replace(tsv, "claude", "codex", 1), "[]", "herdr:working"},
	}
	for _, c := range cases {
		h := &freeFakeHerdr{agents: []freeAgent{{Name: "s", Pane: "w:9", Status: "working"}}}
		if got := ReadState(freeProject(t, h, c.tsv, c.sessions), "s"); got != c.want {
			t.Errorf("ReadState(%q, %q) = %q; want %q", c.tsv, c.sessions, got, c.want)
		}
	}
}

// TestFreeRewrite holds retire_agent's awk over one file: a two-word line naming the pane, tab-separated
// too, becomes "<pane> <new>"; a three-word one and other panes stay; every line ends in a newline.
func TestFreeRewrite(t *testing.T) {
	out, held := freeRewrite("w:9\tx\nw:9 a b\nw:1 y\n\nlast", "w:9", "x-done")
	if out != "w:9 x-done\nw:9 a b\nw:1 y\n\nlast\n" || held != "x" {
		t.Errorf("freeRewrite = %q, %q", out, held)
	}
	if out, held := freeRewrite("", "w:9", "x-done"); out != "" || held != "" {
		t.Errorf("freeRewrite of nothing = %q, %q", out, held)
	}
}

// freeClashA and freeClashB share their first 32 characters, freeClashCut.
const (
	freeClashA   = "clash-start-with-a-slug-past-the-cut-one"
	freeClashB   = "clash-start-with-a-slug-past-the-cut-two"
	freeClashCut = "clash-start-with-a-slug-past-the"
)

// freeClashProject is freeProject with tab t recording <holder> in pane w:9, where herdr lists an idle
// agent under freeClashCut.
func freeClashProject(t *testing.T, holder string) (Deps, *freeFakeHerdr) {
	t.Helper()
	h := &freeFakeHerdr{agents: []freeAgent{{Name: freeClashCut, Pane: "w:9", Status: "idle"}}}
	d := freeProject(t, h, "", "[]")
	freeWrite(t, filepath.Join(d.State, "t"), "w:9 "+holder+"\n")
	return d, h
}

// FreeNameUnclashed refuses, retiring nothing, when an idle agent of another full name holds the cut,
// naming the command; with the holder's full name its own, it retires the holder as FreeName does,
// reading herdr's list no more often than FreeName alone.
func TestFreeNameUnclashed(t *testing.T) {
	s := Start{Command: "conduct", Name: freeClashA, Max: 32}
	d, h := freeClashProject(t, freeClashB)
	err := FreeNameUnclashed(d, freeClashCut, s, Conductors{})
	want := "conduct: " + freeClashA + " would run as " + freeClashCut + ", its first 32 characters"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("FreeNameUnclashed = %v, want the clash refusal %q", err, want)
	}
	if got := h.renames(); len(got) != 0 {
		t.Errorf("renames %q, want none: a clash retires nothing", got)
	}
	own, oh := freeClashProject(t, freeClashA)
	if err := FreeNameUnclashed(own, freeClashCut, s, Conductors{}); err != nil {
		t.Fatalf("FreeNameUnclashed with its own holder: %v", err)
	}
	alone, ah := freeClashProject(t, freeClashA)
	if err := FreeName(alone, freeClashCut); err != nil {
		t.Fatalf("FreeName: %v", err)
	}
	if !slices.Equal(oh.calls, ah.calls) {
		t.Errorf("herdr calls %q, want FreeName's alone %q", oh.calls, ah.calls)
	}
}
