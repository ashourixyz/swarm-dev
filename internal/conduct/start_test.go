package conduct

import (
	"bytes"
	"cmp"
	"errors"
	"maps"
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
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/notes"
	"github.com/redscaresu/swarm-dev/internal/start"
)

// startCases is where the scenes and bash's recorded runs of them are (its recorder, since deleted).
const startCases = "testdata/start"

// startBacklog is the recorder's stand-in for the backlog conductor's name, whose real one has the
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

// setup writes the board and .swarm/ as the recorder does, with a story for EpicEnv to check when the case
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
		for _, file := range startInbox {
			startWrite(t, inbox+file.ext, "old "+file.ext+"\n")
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
		Now:    func() time.Time { return time.Unix(1797584400, 0) },
		Mover:  store.Files{},
		Lock:   func(string) (func(), error) { return func() {}, nil },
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

// startQ is the recorder's q: s Go-quoted without its quotes, ~ for nothing.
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

// tree is the recorder's tree: each path under .swarm but events.tsv, state and board-state, sorted.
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

// run runs Start over the scene and gives its record in the recorder's form.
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
// steps it called and the files it left, which since bash include the lead's copies of an old inbox's notes. A refusal (bad slug, the backlog's name, no epic file, a bad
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

// startTwice is a project with epic e and a herdr that keeps what starts there: each start opens pane
// w:<n>, records it as a conductor's in tab e, and lists conduct-e there, idle. during, when set, runs
// inside a start, before its agent is listed.
func startTwice(t *testing.T) (f *startFake, d StartDeps, during *func()) {
	t.Helper()
	f = &startFake{c: map[string]string{"arg": "e", "epic": "status: active", "agents": "[]"}}
	f.setup(t)
	d = f.deps(&bytes.Buffer{}, &bytes.Buffer{})
	d.Names.Names = startRenamer{f}
	d.Lock = func(name string) (func(), error) {
		dir := f.proj + "/.swarm/locks/" + name
		if err := dirlock.TakePid(store.Files{}, dir, os.Getpid()); err != nil {
			return nil, err
		}
		return func() { _ = dirlock.ReleasePid(store.Files{}, dir) }, nil
	}
	during = new(func())
	starts := 0
	d.Start = func(q start.Request) error {
		if *during != nil {
			(*during)()
		}
		starts++
		pane := "w:" + strconv.Itoa(starts)
		f.call("start_agent", q.Name)
		startWrite(t, f.proj+"/.swarm/state/e", pane+" "+q.PaneName+"\n")
		f.c["agents"] = `[{"name":"` + q.Name + `","pane_id":"` + pane + `","agent_status":"idle"}]`
		return nil
	}
	return f, d, during
}

// startCount is how many agents f started.
func (f *startFake) startCount() int {
	return strings.Count(startLines(f.calls), "start_agent ")
}

// TestStartSecondWhileFirstRuns: a second start seconds after the first, whose conductor herdr reads
// idle and which has not reported, starts none, says why, and leaves the first its name, its brief and the
// lead's notes to it: its inbox, and the copy a read cut short left.
// Once the first has reported, a start retires it and starts a new one, as does a start once its pane is
// gone with no report. Without the check in running, the second start retires the first: it goes red.
func TestStartSecondWhileFirstRuns(t *testing.T) {
	f, d, _ := startTwice(t)
	if err := Start(d, "e"); err != nil {
		t.Fatalf("first Start = %v", err)
	}
	left := map[string]string{"briefs/conduct-e.md": "the first's brief\n", "inbox/conduct-e.md": "a note\n", "inbox/conduct-e.reading.md": "a note half read\n"}
	for name, text := range left {
		startWrite(t, f.proj+"/.swarm/"+name, text)
	}
	err := Start(d, "e")
	want := "conduct: conduct-e runs already in pane w:1 and has not reported, so no second one was started; to replace it, run swarm.sh close conduct-e first"
	if err == nil || err.Error() != want {
		t.Errorf("second Start = %v, want %q", err, want)
	}
	if n := f.startCount(); n != 1 || len(f.renames) != 0 {
		t.Errorf("%d conductors started, renames %q; want one and none", n, f.renames)
	}
	for name, text := range left {
		if b, _ := os.ReadFile(f.proj + "/.swarm/" + name); string(b) != text {
			t.Errorf("the first's %s is now %q; want %q", name, b, text)
		}
	}

	report := f.proj + "/.swarm/conduct-e.report.md"
	startWrite(t, report, "done\n")
	if err := Start(d, "e"); err != nil {
		t.Fatalf("Start once the first has reported = %v", err)
	}
	if _, err := os.Stat(report); err == nil || f.startCount() != 2 || strings.Join(f.renames, ",") != "w:1 conduct-e-done" {
		t.Errorf("%d started, renames %q, report there %v; want 2, the first retired and its report gone", f.startCount(), f.renames, err == nil)
	}

	f.c["agents"] = "[]"
	if err := Start(d, "e"); err != nil || f.startCount() != 3 {
		t.Errorf("Start once the conductor's pane is gone = %v, %d started; want nil and 3", err, f.startCount())
	}
}

// TestStartThenANoteLands: a note is refused while the first conductor's report is there, and the start
// that replaces it removes that report, so a note to the new conductor lands in its inbox. If Start leaves
// the old report, the second note is refused, and this goes red.
func TestStartThenANoteLands(t *testing.T) {
	f, d, _ := startTwice(t)
	startWrite(t, f.proj+"/.swarm/conduct-e.report.md", "the first's report\n")
	startWrite(t, f.proj+"/note", "start s2\n")
	nd := notes.Deps{
		Store: store.Files{}, Now: func() time.Time { return time.Unix(1797584400, 0) }, Project: f.proj, WakeSecs: 60,
		Lock: func(string) error { return nil }, Unlock: func(string) error { return nil },
		UpgradeState: func(string, string) (string, bool) { return "busy", false },
		Between:      func(string) bool { return false },
		ConductEpic:  func(name string) string { return conductor.Epic(store.Files{}, f.proj, f.proj+"/board", name) },
		StartLater:   func(string, string, string) error { return nil },
		Rand:         func() int { return 1 }, Say: func(string) {},
	}
	inbox := nd.Inbox("conduct-e") + ".md"
	if line, err := notes.Note(nd, "conduct-e", "w:1", f.proj+"/note"); err == nil {
		t.Errorf("a note to the conductor that reported = %q, want a refusal", line)
	}
	if _, err := os.Stat(inbox); err == nil {
		t.Error("the refused note left an inbox")
	}
	if err := Start(d, "e"); err != nil {
		t.Fatalf("Start = %v", err)
	}
	if line, err := notes.Note(nd, "conduct-e", "w:1", f.proj+"/note"); err != nil || line != "noted conduct-e" {
		t.Errorf("a note to the new conductor = %q, %v; want noted conduct-e", line, err)
	}
	if b, _ := os.ReadFile(inbox); !strings.Contains(string(b), "start s2\n") {
		t.Errorf("the new conductor's inbox holds %q, want the note", b)
	}
}

// The notes startNotes leaves: one unread, and one in a read the old conductor had begun.
const (
	startUnread   = "From review-s1 (2026-12-18T08:00:00Z):\n\nstart s2\n\n"
	startHalfRead = "From the lead (2026-12-18T07:00:00Z):\n\nhold s3\n\n"
)

// startNotes writes conduct-e's inbox with an unread note and a read in progress, and gives its base.
func startNotes(t *testing.T, f *startFake) string {
	t.Helper()
	inbox := f.proj + "/.swarm/inbox/conduct-e"
	startWrite(t, inbox+".md", startUnread)
	startWrite(t, inbox+".reading.md", startHalfRead)
	return inbox
}

// TestStartHandsOldNotesToTheLead: a start over an inbox with an unread note and a read in progress leaves
// the lead a file with the whole text of each, the second saying some of it may have been acted on, and no
// old inbox file; a blank one is removed with no file. Without the hand-off this goes red.
func TestStartHandsOldNotesToTheLead(t *testing.T) {
	f, d, _ := startTwice(t)
	inbox := startNotes(t, f)
	if err := Start(d, "e"); err != nil {
		t.Fatalf("Start = %v", err)
	}
	lead := f.proj + "/.swarm/inbox/to-lead-conduct-e-20261218T090000Z"
	for path, want := range map[string]string{
		lead + ".md": "Note for conduct-e from review-s1, not delivered: it was not read when a new conductor started, which was not given it\n\n" +
			"From review-s1 (2026-12-18T08:00:00Z):\n\nstart s2\n\n",
		lead + "-2.md": "Note for conduct-e from the lead, not delivered: the old conductor had begun to read it and may have acted on some of it, " +
			"and the new one was not given it\n\nFrom the lead (2026-12-18T07:00:00Z):\n\nhold s3\n\n",
	} {
		if b, err := os.ReadFile(path); string(b) != want {
			t.Errorf("%s holds %q (%v), want %q", path, b, err, want)
		}
	}
	for _, ext := range []string{".md", ".reading.md"} {
		if _, err := os.Stat(inbox + ext); err == nil {
			t.Errorf("the old inbox %s is still there", inbox+ext)
		}
	}

	f.c["agents"] = "[]"
	startWrite(t, inbox+".md", " \n")
	if err := Start(d, "e"); err != nil {
		t.Fatalf("the second Start = %v", err)
	}
	if left, _ := filepath.Glob(f.proj + "/.swarm/inbox/*"); len(left) != 2 {
		t.Errorf("after a start over a blank inbox, %q; want the two notes to the lead alone", left)
	}
}

// startNoLead is the store whose every exclusive create fails, as a hand-off's write does on a full disk.
type startNoLead struct{ store.Files }

func (startNoLead) CreateExclusive(string, []byte) error { return errors.New("disk full") }

// TestStartKeepsNotesItCannotHandOver: with the hand-off's write failing, both old inbox files stay, stderr
// says so for each, and the conductor still starts. If the start removes one, or fails, this goes red.
func TestStartKeepsNotesItCannotHandOver(t *testing.T) {
	f, d, _ := startTwice(t)
	inbox := startNotes(t, f)
	var errw bytes.Buffer
	d.Err, d.FM.Store = &errw, startNoLead{}
	if err := Start(d, "e"); err != nil || f.startCount() != 1 {
		t.Errorf("Start = %v, %d started; want nil and 1", err, f.startCount())
	}
	for _, ext := range []string{".md", ".reading.md"} {
		if _, err := os.Stat(inbox + ext); err != nil {
			t.Errorf("an old note is gone: %v", err)
		}
		if want := "the notes in " + inbox + ext + " could not be handed to the lead (disk full)"; !strings.Contains(errw.String(), want) {
			t.Errorf("stderr %q, want %q", errw.String(), want)
		}
	}
}

// startNoteMeanwhile is the store under which tell appends a note to the inbox right after the first read of
// an old inbox file (before its remove). With full set, every exclusive create fails, as startNoLead's.
type startNoteMeanwhile struct {
	store.Files
	inbox string
	full  bool
	told  *bool
}

// startMeanwhile is that note, as tell appends it, less AppendLine's newline.
const startMeanwhile = "From the lead (2026-12-18T09:00:00Z):\n\nstart s9\n"

func (s startNoteMeanwhile) ReadFile(path string) ([]byte, error) {
	b, err := s.Files.ReadFile(path)
	if err != nil || *s.told || !strings.HasPrefix(path, s.inbox+".") {
		return b, err
	}
	*s.told = true
	return b, s.AppendLine(s.inbox+".md", startMeanwhile)
}

func (s startNoteMeanwhile) CreateExclusive(path string, data []byte) error {
	if s.full {
		return errors.New("disk full")
	}
	return s.Files.CreateExclusive(path, data)
}

// startInboxIs fails the test unless the files of the inbox whose base is inbox are exactly want: each
// one's extension, with its text.
func startInboxIs(t *testing.T, inbox string, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	files, _ := filepath.Glob(inbox + ".*")
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		got[strings.TrimPrefix(p, inbox)] = string(b)
	}
	if !maps.Equal(got, want) {
		t.Errorf("the inbox holds %q, want %q", got, want)
	}
}

// TestStartKeepsANoteToldMeanwhile: a note told between the read of the old inbox and its remove is in the
// new conductor's inbox, alone, and the old note is with the lead. If the start reads the inbox under the
// name tell appends to, the note goes with the file, and this goes red.
func TestStartKeepsANoteToldMeanwhile(t *testing.T) {
	f, d, _ := startTwice(t)
	inbox := startNotes(t, f)
	d.FM.Store = startNoteMeanwhile{inbox: inbox, told: new(bool)}
	if err := Start(d, "e"); err != nil {
		t.Fatalf("Start = %v", err)
	}
	startInboxIs(t, inbox, map[string]string{".md": startMeanwhile + "\n"})
	lead, err := os.ReadFile(f.proj + "/.swarm/inbox/to-lead-conduct-e-20261218T090000Z.md")
	if err != nil || !strings.HasSuffix(string(lead), "\n\n"+startUnread) {
		t.Errorf("the lead's file holds %q (%v), want the old note last", lead, err)
	}
}

// TestStartFailedHandOverKeepsANoteToldMeanwhile: with the hand-off's write failing and a note told after
// the read, the inbox holds the old note and the new one, and stderr says so. If the old note goes back
// over the new inbox, or stays out of it, this goes red.
func TestStartFailedHandOverKeepsANoteToldMeanwhile(t *testing.T) {
	f, d, _ := startTwice(t)
	inbox := startNotes(t, f)
	var errw bytes.Buffer
	d.Err, d.FM.Store = &errw, startNoteMeanwhile{inbox: inbox, full: true, told: new(bool)}
	if err := Start(d, "e"); err != nil {
		t.Fatalf("Start = %v", err)
	}
	startInboxIs(t, inbox, map[string]string{".md": startMeanwhile + "\n" + startUnread, ".reading.md": startHalfRead})
	want := "warning: the notes in " + inbox + ".md could not be handed to the lead (disk full), so they are in " + inbox + ".md and conduct-e reads them\n"
	if !strings.Contains(errw.String(), want) {
		t.Errorf("stderr %q, want %q", errw.String(), want)
	}
}

// TestStartHandsOverWhatACutStartLeft: the renamed file a start cut short left goes to the lead, as does the
// inbox told since, and a note told while they do stays in the new inbox. If the start leaves that file,
// writes over it, or renames the inbox only after it, this goes red.
func TestStartHandsOverWhatACutStartLeft(t *testing.T) {
	f, d, _ := startTwice(t)
	inbox := startNotes(t, f)
	const cut = "From the lead (2026-12-18T06:00:00Z):\n\nhold s7\n\n"
	startWrite(t, inbox+".md"+startOld+"20261218T063000.000000000Z", cut)
	d.FM.Store = startNoteMeanwhile{inbox: inbox, told: new(bool)}
	if err := Start(d, "e"); err != nil {
		t.Fatalf("Start = %v", err)
	}
	lead := f.proj + "/.swarm/inbox/to-lead-conduct-e-20261218T090000Z"
	for path, want := range map[string]string{lead + ".md": cut, lead + "-2.md": startUnread, lead + "-3.md": startHalfRead} {
		if b, err := os.ReadFile(path); err != nil || !strings.HasSuffix(string(b), "\n\n"+want) {
			t.Errorf("%s holds %q (%v), want %q last", path, b, err, want)
		}
	}
	startInboxIs(t, inbox, map[string]string{".md": startMeanwhile + "\n"})
}

// startRenamer is f's rename with herdr's list following it.
type startRenamer struct{ f *startFake }

func (r startRenamer) RenameAgent(pane, name string, wait time.Duration) error {
	r.f.c["agents"] = strings.ReplaceAll(r.f.c["agents"], `"conduct-e"`, `"`+name+`"`)
	return r.f.RenameAgent(pane, name, wait)
}

// TestStartSecondWhileFirstStarts: a second start before the first's agent is in herdr's list starts
// none and says so, and the first goes on; a failed start lets the lock go. If Start took no lock, or
// kept it, this goes red.
func TestStartSecondWhileFirstStarts(t *testing.T) {
	f, d, during := startTwice(t)
	var second error
	*during = func() { *during = nil; second = Start(d, "e") }
	if err := Start(d, "e"); err != nil {
		t.Fatalf("first Start = %v", err)
	}
	if second == nil || !strings.HasPrefix(second.Error(), "conduct: another swarm.sh conduct is starting conduct-e, so this one started none (") {
		t.Errorf("a Start during the first's = %v, want the refusal of a start under way", second)
	}
	if n := f.startCount(); n != 1 {
		t.Errorf("%d conductors started, want 1", n)
	}
	if _, err := os.Stat(f.proj + "/.swarm/locks/conduct-e"); err == nil {
		t.Error("the start lock is still there once the start returned")
	}
}

// TestStartUnreadList: with herdr's agent list unreadable, what runs is not known, so no agent starts
// though herdr opens the workspace, and an old report, which nobody may have read, is kept.
func TestStartUnreadList(t *testing.T) {
	f, d, _ := startTwice(t)
	d.Names.List = func() []byte { return nil }
	report := f.proj + "/.swarm/conduct-e.report.md"
	startWrite(t, report, "old report\n")
	want := "conduct: herdr could not list its agents, so whether conduct-e runs is not known; none was started"
	if err := Start(d, "e"); err == nil || err.Error() != want || f.startCount() != 0 {
		t.Errorf("Start = %v, %d started; want %q and none", err, f.startCount(), want)
	}
	if b, _ := os.ReadFile(report); string(b) != "old report\n" || len(f.events) != 0 {
		t.Errorf("the old report is now %q, events %q; want it kept and none", b, f.events)
	}
}
