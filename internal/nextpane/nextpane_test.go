package nextpane

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// testHerdr is a herdr with panes w:1, w:2 ... in the order they open, each "<id> <cwd> <workspace>",
// and workspaces "<id> <label>". It logs each call. It refuses every tab with refuseTab, a tab labelled
// refuseLabel and every split with refuseSplit, and gives no workspace list with noList. onCreate runs
// once, inside the first workspace create. Two starts may call it at once.
type testHerdr struct {
	mu                             sync.Mutex
	panes, workspaces              []string
	n                              int
	calls                          []string
	refuseTab, refuseSplit, noList bool
	refuseLabel                    string
	onCreate                       func()
}

var (
	_ iface.Panes      = (*testHerdr)(nil)
	_ iface.Workspaces = (*testHerdr)(nil)
)

// testRefused is a herdr call that failed, saying so on stderr.
var testRefused = iface.HerdrCall{Stderr: "refused\n", Exit: 1, Err: errors.New("exit status 1")}

func (h *testHerdr) open(cwd, ws string) string {
	h.n++
	p := fmt.Sprintf("w:%d", h.n)
	h.panes = append(h.panes, p+" "+cwd+" "+ws)
	return p
}

func (h *testHerdr) log(call string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, call)
}

func (h *testHerdr) TabCreate(ws, cwd, label string) (string, iface.HerdrCall) {
	h.log("tab create " + ws + " " + cwd + " " + label)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.refuseTab || label == h.refuseLabel {
		return "", testRefused
	}
	return h.open(cwd, ws), iface.HerdrCall{}
}

func (h *testHerdr) PaneSplit(pane, dir, cwd string) (string, iface.HerdrCall) {
	h.log("pane split " + pane + " " + dir)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.refuseSplit {
		return "", testRefused
	}
	ws, _, _ := strings.Cut(pane, ":")
	return h.open(cwd, ws), iface.HerdrCall{}
}

func (h *testHerdr) PaneRename(pane, name string) iface.HerdrCall {
	h.log("pane rename " + pane + " " + name)
	return iface.HerdrCall{}
}

func (h *testHerdr) TabRename(tab, label string) iface.HerdrCall {
	h.log("tab rename " + tab + " " + label)
	return iface.HerdrCall{}
}

func (h *testHerdr) TabClose(tab string) iface.HerdrCall {
	h.log("tab close " + tab)
	return iface.HerdrCall{}
}

func (h *testHerdr) PaneClose(string, time.Duration) (string, string, error) { return "", "", nil }

func (h *testHerdr) WorkspaceList(time.Duration) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.noList {
		return nil, testRefused.Err
	}
	var b []string
	for _, w := range h.workspaces {
		id, label, _ := strings.Cut(w, " ")
		b = append(b, fmt.Sprintf(`{"workspace_id":%q,"label":%q}`, id, label))
	}
	return []byte(`{"result":{"workspaces":[` + strings.Join(b, ",") + `]}}`), nil
}

func (h *testHerdr) PaneList(time.Duration) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var b []string
	for _, p := range h.panes {
		f := strings.Fields(p)
		b = append(b, fmt.Sprintf(`{"pane_id":%q,"cwd":%q,"workspace_id":%q}`, f[0], f[1], f[2]))
	}
	return []byte(`{"result":{"panes":[` + strings.Join(b, ",") + `]}}`), nil
}

func (h *testHerdr) WorkspaceCreate(label, _ string, _ time.Duration) iface.HerdrCall {
	h.log("workspace create " + label)
	h.mu.Lock()
	hook := h.onCreate
	h.onCreate = nil
	h.mu.Unlock()
	if hook != nil {
		hook()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.workspaces = append(h.workspaces, "L "+label)
	return iface.HerdrCall{Stdout: `{"result":{"workspace":{"workspace_id":"L"},"tab":{"tab_id":"L:t"}}}`}
}

func (h *testHerdr) WorkspaceRename(string, string, time.Duration) iface.HerdrCall {
	return iface.HerdrCall{}
}

// testScene is a project dir, its request for tab t in workspace w, and the deps over h.
func testScene(t *testing.T, h *testHerdr) (Deps, Request, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	project := filepath.Join(dir, "proj")
	must(t, os.MkdirAll(project, 0o755))
	errs := &bytes.Buffer{}
	now := time.Now()
	d := Deps{Store: store.Files{}, Panes: h, Workspaces: h, Stderr: errs,
		Now: func() time.Time { return now }, Sleep: func(p time.Duration) { now = now.Add(p) }}
	r := Request{Project: project, StateDir: project + "/.swarm/state", LeadDir: project + "/.swarm/lead",
		Sep: " · ", PerTab: 4, HerdrWorkspace: "w", Tab: "t", Cwd: project}
	return d, r, errs
}

func testRecord(t *testing.T, r Request, tab string) string {
	t.Helper()
	data, err := os.ReadFile(r.StateDir + "/" + tab)
	must(t, err)
	return string(data)
}

// Five panes in tab t: the 2nd splits the 1st right, the 3rd the 1st down, the 4th the 2nd down, and
// the 5th opens t-2. Each is renamed and recorded with its name.
func TestNextPaneLayout(t *testing.T) {
	h := &testHerdr{}
	d, r, _ := testScene(t, h)
	for i := 1; i <= 5; i++ {
		r.Name = fmt.Sprintf("a%d", i)
		pane, err := NextPane(d, r)
		must(t, err)
		same(t, fmt.Sprintf("w:%d", i), pane)
	}
	var opens []string
	for _, c := range h.calls {
		if !strings.HasPrefix(c, "pane rename") {
			opens = append(opens, c)
		}
	}
	same(t, []string{"tab create w " + r.Project + " t", "pane split w:1 right", "pane split w:1 down",
		"pane split w:2 down", "tab create w " + r.Project + " t-2"}, opens)
	same(t, "w:1 a1\nw:2 a2\nw:3 a3\nw:4 a4\n", testRecord(t, r, "t"))
	same(t, "w:5 a5\n", testRecord(t, r, "t-2"))
}

// A tab whose recorded panes are in another workspace has no room, and a pane herdr no longer has is
// pruned from its record before the count.
func TestNextPaneStaleAndDead(t *testing.T) {
	h := &testHerdr{panes: []string{"x:1 /p x", "w:9 /p w"}, n: 9}
	d, r, _ := testScene(t, h)
	must(t, os.MkdirAll(r.StateDir, 0o755))
	must(t, os.WriteFile(r.StateDir+"/t", []byte("x:1 old\n"), 0o644))
	must(t, os.WriteFile(r.StateDir+"/t-2", []byte("w:8 gone\nw:9 kept\n"), 0o644))
	pane, err := NextPane(d, r)
	must(t, err)
	same(t, "w:10", pane)
	same(t, []string{"pane split w:9 right"}, h.calls)
	same(t, "x:1 old\n", testRecord(t, r, "t"))
	same(t, "w:9 kept\nw:10\n", testRecord(t, r, "t-2"))
}

// A tab herdr will not open dies naming the tab, and a new lead-agents workspace's placeholder is closed
// all the same, with herdr's own error on stderr.
func TestNextPaneRefused(t *testing.T) {
	h := &testHerdr{refuseTab: true}
	d, r, errs := testScene(t, h)
	r.Lead = true
	_, err := NextPane(d, r)
	same(t, "herdr could not open a pane in tab t", fmt.Sprint(err))
	same(t, true, slicesHas(h.calls, "tab close L:t"))
	same(t, "refused\n", errs.String())
}

// A split herdr refuses dies naming the tab, says herdr's error, and leaves the tab's record as it was. If
// the pane that never opened were recorded, every later start in the tab would split no pane.
func TestNextPaneSplitRefused(t *testing.T) {
	h := &testHerdr{panes: []string{"w:1 /p w"}, refuseSplit: true}
	d, r, errs := testScene(t, h)
	r.Name = "s1"
	must(t, os.MkdirAll(r.StateDir, 0o755))
	must(t, os.WriteFile(r.StateDir+"/t", []byte("w:1 conductor\n"), 0o644))
	pane, err := NextPane(d, r)
	same(t, "", pane)
	same(t, "herdr could not open a pane in tab t", fmt.Sprint(err))
	same(t, []string{"pane split w:1 right"}, h.calls)
	same(t, "w:1 conductor\n", testRecord(t, r, "t"))
	same(t, "refused\n", errs.String())
}

// A lead start with no record makes `proj · lead-agents`, records it, opens the pane there and closes the
// placeholder; the next start reuses it from the record and makes none.
func TestNextPaneLeadStart(t *testing.T) {
	h := &testHerdr{}
	d, r, _ := testScene(t, h)
	r.Lead = true
	pane, err := NextPane(d, r)
	must(t, err)
	same(t, "w:1", pane)
	same(t, []string{"workspace create proj · lead-agents", "tab create L " + r.Project + " t", "tab close L:t"}, h.calls)
	rec, err := os.ReadFile(r.LeadDir + "/agents-workspace")
	must(t, err)
	same(t, "L\tproj · lead-agents\n", string(rec))
	same(t, false, exists(r.LeadDir+"/agents-workspace.lock"))
	h.calls = nil
	r.Tab = "u"
	_, err = NextPane(d, r)
	must(t, err)
	same(t, []string{"tab create L " + r.Project + " u"}, h.calls)
}

// A lead start outside the project keeps the new workspace's placeholder, relabelled lead-agents, ahead
// of the agent's pane, so the workspace's folder stays the project's.
func TestNextPaneLeadOutside(t *testing.T) {
	h := &testHerdr{}
	d, r, _ := testScene(t, h)
	r.Lead, r.Cwd = true, "/elsewhere"
	_, err := NextPane(d, r)
	must(t, err)
	same(t, []string{"workspace create proj · lead-agents", "tab rename L:t lead-agents", "tab create L /elsewhere t"}, h.calls)
}

// A lock a killed start left over a minute ago is cleared and taken; a younger one holds the start for
// the lock's wait, and the agent opens in the caller's workspace, saying why.
func TestNextPaneLock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		age     time.Duration
		ws, why string
	}{
		{"stale", 2 * time.Minute, "L", ""},
		{"held", 0, "w", "another agent start has held the lead-agents workspace record (%s/agents-workspace.lock) for 20 s; the agent opens in this workspace instead"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &testHerdr{}
			d, r, errs := testScene(t, h)
			r.Lead = true
			lock := r.LeadDir + "/agents-workspace.lock"
			must(t, os.MkdirAll(lock, 0o755))
			at := d.Now().Add(-tc.age)
			must(t, os.Chtimes(lock, at, at))
			_, err := NextPane(d, r)
			must(t, err)
			same(t, true, slicesHas(h.calls, "tab create "+tc.ws+" "+r.Project+" t"))
			if tc.why == "" {
				same(t, "", errs.String())
				same(t, false, exists(lock))
				return
			}
			same(t, "swarm: "+fmt.Sprintf(tc.why, r.LeadDir)+"\n", errs.String())
		})
	}
}

// LeadStarts is true only with HERDR_ENV 1, a socket at HERDR_SOCKET_PATH, the plugin's hooks and a
// session that is the lead's (no agent's, in a project), and false once any one of those goes. "no hooks"
// is a plugin copy with bin/ alone.
func TestLeadStarts(t *testing.T) {
	// A short folder, as a socket's path may have 104 bytes at most.
	dir, err := os.MkdirTemp("", "np")
	must(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock, file, home, project := dir+"/sock", dir+"/file", dir+"/home", dir+"/proj"
	ln, err := net.Listen("unix", sock)
	must(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	must(t, os.WriteFile(file, nil, 0o644))
	must(t, os.MkdirAll(home+"/hooks", 0o755))
	must(t, os.WriteFile(home+"/hooks/hooks.json", nil, 0o644))
	must(t, os.MkdirAll(dir+"/bin-alone/bin", 0o755))
	must(t, os.MkdirAll(project+"/.claude/swarm", 0o755))
	must(t, os.WriteFile(project+"/.claude/swarm/config", nil, 0o644))
	lead := LeadEnv{HerdrEnv: "1", Socket: sock, Home: home, Cwd: project}
	same(t, true, LeadStarts(git.Repo{}, store.Files{}, lead))
	for name, change := range map[string]func(e *LeadEnv){
		"no HERDR_ENV": func(e *LeadEnv) { e.HerdrEnv = "" },
		"no socket":    func(e *LeadEnv) { e.Socket = file },
		"no hooks":     func(e *LeadEnv) { e.Home = dir + "/bin-alone" },
		"an agent":     func(e *LeadEnv) { e.Agent = "s" },
		"no project":   func(e *LeadEnv) { e.Cwd = home },
	} {
		e := lead
		change(&e)
		if LeadStarts(git.Repo{}, store.Files{}, e) {
			t.Errorf("%s: LeadStarts is true", name)
		}
	}
}

// projectPane takes the project and its own story worktrees, never another repo's.
func TestProjectPane(t *testing.T) {
	same(t, true, projectPane("/a/app", "/a/app/"))
	same(t, true, projectPane("/a/app", "/a/app-wt/s1"))
	same(t, false, projectPane("/a/app", "/a/web-wt/s1"))
	same(t, false, projectPane("/a/app", "/a/app/sub"))
}

// must stops the test on err.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// same fails the test when got is not want.
func same(t *testing.T, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("want %#v\n got %#v", want, got)
	}
}

func slicesHas(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
