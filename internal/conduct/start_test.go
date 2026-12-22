package conduct

import (
	"bytes"
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/start"
)

// startCases is where the scenes and bash's recorded runs of them are (testdata/start/record.sh).
const startCases = "testdata/start"

// startBacklog is record.sh's stand-in for the backlog conductor's name, whose real one has the
// project's path hash in it.
const startBacklog = "BACKLOG"

// startFake is one scene's case file as fakes, and what the run did.
type startFake struct {
	c             map[string]string
	proj, epic    string
	lists         int
	calls, events []string
	renames       []string
}

// startCase reads a .case file: <key><TAB><value> lines, # lines skipped, \n in a value a newline.
func startCase(t *testing.T, path string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c := map[string]string{"arg": "e", "epic": "status: active", "placeholder": "t0"}
	for l := range strings.SplitSeq(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "\t"); ok && !strings.HasPrefix(k, "#") {
			c[k] = strings.ReplaceAll(v, `\n`, "\n")
		}
	}
	if c["placeholder"] == "none" {
		c["placeholder"] = ""
	}
	return c
}

func startWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setup writes the board and .swarm/ as record.sh does, with a story for EpicEnv to check when the case
// has names or an env refusal, and the tab record and agents.tsv FreeNameUnclashed reads.
func (f *startFake) setup(t *testing.T) {
	t.Helper()
	f.proj = t.TempDir()
	f.epic = f.c["arg"]
	if f.epic == startBacklogArg {
		f.epic = conductor.Backlog
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(f.proj+"/board/epics", 0o755))
	must(os.MkdirAll(f.proj+"/.swarm/state", 0o755))
	if f.c["epic"] != "none" && f.epic != conductor.Backlog {
		startWrite(t, f.proj+"/board/epics/"+f.epic+".md", "---\n"+f.c["epic"]+"\n---\n")
	}
	if f.c["backlog_file"] != "" {
		startWrite(t, f.proj+"/board/epics/backlog.md", "---\nstatus: active\n---\n")
	}
	if f.c["names"] != "" || f.c["env"] != "" {
		epic := "epic: " + f.epic + "\n"
		if f.epic == conductor.Backlog {
			epic = ""
		}
		startWrite(t, f.proj+"/board/stories/s1.md", "---\n"+epic+"status: ready\n---\n")
	}
	if at := f.c["report"]; at != "" {
		report := f.proj + "/.swarm/conduct-" + f.epic + ".report.md"
		startWrite(t, report, "old report\n")
		when, err := time.ParseInLocation("200601021504.05", at, time.UTC)
		must(err)
		must(os.Chtimes(report, when, when))
	}
	if f.c["inbox"] != "" {
		inbox := f.proj + "/.swarm/inbox/" + conductor.Name(f.proj, f.epic)
		must(os.MkdirAll(inbox+".lock", 0o755))
		for _, ext := range startInbox {
			startWrite(t, inbox+ext, "old "+ext+"\n")
		}
	}
	if file, line, ok := strings.Cut(f.c["records"], "\t"); ok {
		startWrite(t, f.proj+"/.swarm/state/"+file, line+"\n")
	}
}

func (f *startFake) call(s ...string) { f.calls = append(f.calls, strings.Join(s, " ")) }

// RenameAgent is herdr's agent rename, which only a retirement runs.
func (f *startFake) RenameAgent(pane, name string, _ time.Duration) error {
	f.renames = append(f.renames, pane+" "+name)
	return nil
}

// err is the case's error for key, nil when it has none.
func (f *startFake) err(key string) error {
	if f.c[key] == "" {
		return nil
	}
	return errors.New(f.c[key])
}

// deps is StartDeps over the scene: herdr's agent list is the case's agents, each read counted.
func (f *startFake) deps(out, errw *bytes.Buffer) StartDeps {
	r := frontmatter.Reader{Store: store.Files{}, Board: f.proj + "/board", ProjectDir: f.proj}
	lock := func(string, time.Duration) (func() error, error) {
		if f.c["set_err"] != "" {
			return nil, errors.New("held")
		}
		return func() error { return nil }, nil
	}
	swarm := f.proj + "/.swarm"
	names := agentnames.Deps{Store: store.Files{}, Names: f,
		List: func() []byte {
			f.lists++
			return []byte(`{"result":{"agents":` + cmp.Or(f.c["agents"], "[]") + `}}`)
		},
		Sessions: func() (string, bool) { return "[]", true },
		State:    swarm + "/state", Panes: swarm + "/panes", Retired: swarm + "/retired.tsv", Agents: swarm + "/agents.tsv", Max: 32}
	return StartDeps{FM: frontmatter.Writer{Reader: r, Lock: lock, CheckKeys: true}, Names: names, Kinds: envKinds,
		Sep: " · ", Out: out, Err: errw,
		Stop:   func() (string, bool) { return f.c["stop"], f.c["stop"] != "" },
		Claude: func() error { return f.err("claude") },
		StoryEnv: func(string) (string, error) {
			if err := f.err("env"); err != nil {
				return "", err
			}
			return f.c["names"], nil
		},
		Brief: func(epic string) (string, error) { return "brief for " + epic + "\n", nil },
		Event: func(command, target, outcome string) { f.events = append(f.events, command+"\t"+target+"\t"+outcome) },
		Workspace: func(label string) (string, string, error) {
			f.call("epic_workspace", label)
			if err := f.err("ws_err"); err != nil {
				return "", f.c["ws_herdr"], err
			}
			return "w1\tproj · " + label + "\t" + f.c["placeholder"] + "\n", f.c["ws_herdr"], nil
		},
		TabClose: func(tab string) { f.call("herdr tab close", tab) },
		Start: func(q start.Request) error {
			f.call("start_agent", q.Tab, q.Name, q.Cwd, q.Role, q.PromptFile, q.PaneName, q.Names, "ws="+q.PaneWorkspace)
			if q.Command != startCommand || !q.ClaudeChecked || q.HerdrChecked || q.OuterRetry {
				return errors.New("start_agent's request: " + strconv.Quote(q.Command) + ", claude checked " +
					strconv.FormatBool(q.ClaudeChecked) + ", herdr checked " + strconv.FormatBool(q.HerdrChecked))
			}
			if err := f.err("start"); err != nil {
				return err
			}
			out.WriteString(q.Name + " w:9 claude:opus:high\n")
			return nil
		},
	}
}

// startQ is record.sh's q: s Go-quoted without its quotes, ~ for nothing.
func startQ(s string) string {
	if s == "" {
		return "~"
	}
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`).Replace(s)
}

// startLines is lines, each ended by a newline, as a file holds them.
func startLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// tree is record.sh's tree: each path under .swarm but events.tsv, state and board-state, sorted.
func (f *startFake) tree(t *testing.T) string {
	t.Helper()
	root := f.proj + "/.swarm"
	var paths []string
	err := filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		rel := strings.TrimPrefix(p, root+"/")
		switch {
		case err != nil:
			return err
		case p == root:
			return nil
		case rel == "state" || rel == "board-state":
			return filepath.SkipDir
		case rel != "events.tsv":
			paths = append(paths, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		if info, err := os.Stat(root + "/" + p); err == nil && info.IsDir() {
			b.WriteString("dir " + p + "\n")
			continue
		}
		data, _ := os.ReadFile(root + "/" + p)
		b.WriteString("file " + p + " " + startQ(string(data)) + "\n")
	}
	return b.String()
}

// run runs Start over the scene and gives its record in record.sh's form.
func (f *startFake) run(t *testing.T) string {
	t.Helper()
	f.setup(t)
	var out, errw bytes.Buffer
	d := f.deps(&out, &errw)
	rc := 0
	if err := Start(d, f.c["arg"]); err != nil {
		rc = 1
		errw.WriteString(startDie + err.Error() + "\n")
	}
	var b strings.Builder
	b.WriteString("rc " + strconv.Itoa(rc) + "\n")
	for _, kv := range [][2]string{{"stdout", out.String()}, {"stderr", errw.String()}, {"events", startLines(f.events)}, {"calls", startLines(f.calls)}} {
		b.WriteString(kv[0] + " " + startQ(kv[1]) + "\n")
	}
	b.WriteString(f.tree(t))
	status := "~"
	if epic := d.FM.Board + startEpics + f.epic + startMD; d.FM.Store.IsFile(epic) {
		v, _, err := d.FM.GetFM(epic, startStatus)
		if err != nil {
			t.Fatal(err)
		}
		status = startQ(string(v))
	}
	b.WriteString("status " + status + "\n")
	return strings.NewReplacer(conductor.Name(f.proj, conductor.Backlog), startBacklog, f.proj, "/proj").Replace(b.String())
}

// TestStart holds Start to bash's recorded run of each scene: the exit, what it printed, its events, the
// steps it called and the files it left. A refusal (bad slug, the backlog's name, no epic file, a bad
// parent:, the lead agents' label, the merge-rule stop, no Claude Code, an env refusal, a name clash, a
// held name) writes no file and opens no workspace; stop-first to clash are the order, each with every
// later check failing too.
func TestStart(t *testing.T) {
	cases, err := filepath.Glob(startCases + "/*.case")
	if err != nil || len(cases) == 0 {
		t.Fatalf("no cases under %s: %v", startCases, err)
	}
	for _, path := range cases {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".case"), func(t *testing.T) {
			want, err := os.ReadFile(strings.TrimSuffix(path, ".case") + ".want")
			if err != nil {
				t.Fatal(err)
			}
			f := &startFake{c: startCase(t, path)}
			if got := f.run(t); got != string(want) {
				t.Errorf("Start's run:\n%s\nwant bash's:\n%s", got, want)
			}
		})
	}
}

// TestStartBacklogCut refuses an epic whose conductor's name would be the backlog conductor's, though
// the epic is not named backlog.
func TestStartBacklogCut(t *testing.T) {
	f := &startFake{c: map[string]string{}}
	f.proj = t.TempDir()
	epic := strings.TrimPrefix(conductor.Name(f.proj, conductor.Backlog), startPrefix)
	err := Start(f.deps(&bytes.Buffer{}, &bytes.Buffer{}), epic)
	want := "conduct: " + epic + " would take the backlog conductor's name; run conduct --backlog, or rename " + f.proj + "/board/epics/" + epic + ".md"
	if err == nil || err.Error() != want {
		t.Errorf("Start(%s) = %v, want %q", epic, err, want)
	}
}

// TestStartClashOneRead: another epic's idle conductor whose name cuts to this one's is refused as a
// clash and left running, not retired, on one read of herdr's list. The held name (this epic's own
// conductor, working) is refused on as many reads as FreeName alone takes, so the clash check adds none.
func TestStartClashOneRead(t *testing.T) {
	const one, two = "a-long-epic-slug-past-the-cut-one", "a-long-epic-slug-past-the-cut-two"
	cut := agentnames.Cut(startPrefix+one, 32)
	f := &startFake{c: startCase(t, startCases+"/clash.case")}
	f.c["agents"] = `[{"name":"` + cut + `","pane_id":"w:5","agent_status":"idle"}]`
	f.setup(t)
	err := Start(f.deps(&bytes.Buffer{}, &bytes.Buffer{}), one)
	if err == nil || !strings.HasPrefix(err.Error(), "conduct: conduct-"+one+" would run as "+cut+", its first 32 characters") ||
		!strings.Contains(err.Error(), "conduct-"+two+" already runs under that name") {
		t.Fatalf("Start(%s) = %v, want the clash refusal naming conduct-%s", one, err, two)
	}
	if len(f.renames) != 0 || f.lists != 1 || len(f.calls) != 0 {
		t.Errorf("renames %q, herdr list reads %d, calls %q: want no rename, one read and no workspace", f.renames, f.lists, f.calls)
	}

	held := &startFake{c: startCase(t, startCases+"/held.case")}
	held.setup(t)
	if err := Start(held.deps(&bytes.Buffer{}, &bytes.Buffer{}), "e"); err == nil || err.Error() != held.c["free"] {
		t.Fatalf("Start(e) = %v, want the held name's refusal %q", err, held.c["free"])
	}
	alone := &startFake{c: held.c}
	alone.setup(t)
	d := alone.deps(&bytes.Buffer{}, &bytes.Buffer{})
	if err := agentnames.FreeName(d.Names, startPrefix+"e"); err == nil {
		t.Fatal("FreeName frees a name its working holder has")
	}
	if held.lists != alone.lists || len(held.renames) != 0 {
		t.Errorf("herdr list reads %d, renames %q: want FreeName's alone, %d, and no rename", held.lists, held.renames, alone.lists)
	}
}
