package resend

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
)

// The pass tests' fixed values: the session every agent has, its time stamps, the pid a marker names.
const (
	passTestSession = "11111111-2222-3333-4444-555555555555"
	passTestAt      = "2026-12-23T10:00:00Z"
	passTestPid     = 4242
	passTestBacklog = "<backlog>"
	passTestPaste   = "╭───╮\n│ Claude Code │\n╰───╯\n\n────\n❯ [Pasted text #1 +40 lines]\n────\n"
	passTestClear   = "╭───╮\n│ Claude Code │\n╰───╯\n\n────\n❯ \n────\n"
)

// passTestNow is the clock the pass reads: two minutes after the deliveries.
var passTestNow = time.Date(2026, 12, 23, 10, 2, 0, 0, time.UTC)

// passCase is one testdata/pass file: a fixture of tests/diff_fixtures_resend.sh, and what the bash
// pass did on it.
type passCase struct {
	Fixture string
	Agents  []struct{ Name, Pane, Status, Box string }
	Own     string
	Events  [][3]string // command, target, outcome
	Resent  []string
	Markers map[string]string
	// ReadFails fails every pane read, as resend_stub 1 does.
	ReadFails bool
	Want      struct {
		Calls   []string
		Resent  []string // nil: no resent file
		Events  [][3]string
		Markers map[string]string
	}
}

// passWorld is one pass's project in a temp folder, and the fakes the pass runs.
type passWorld struct {
	t      *testing.T
	dir    string
	d      PassDeps
	boxes  map[string]string // each pane's text
	calls  []string
	busy   int // how many times Busy was asked
	events int // how many lines events.tsv had before the pass
}

// passNew is a project with c's agents, events, resent lines and markers, its session logs empty.
func passNew(t *testing.T, c passCase) *passWorld {
	t.Helper()
	dir := t.TempDir()
	proj := filepath.Join(dir, "proj")
	projects := filepath.Join(dir, "projects")
	passMust(t, os.MkdirAll(filepath.Join(proj, ".swarm/briefs"), 0o755))
	passMust(t, os.MkdirAll(filepath.Join(projects, "proj"), 0o755))
	passMust(t, os.WriteFile(filepath.Join(projects, "proj", passTestSession+".jsonl"), nil, 0o644))
	w := &passWorld{t: t, dir: dir, boxes: map[string]string{}}
	var list []map[string]string
	var agents string
	for _, a := range c.Agents {
		item := map[string]string{"name": a.Name, "pane_id": a.Pane}
		if a.Status != "-" {
			item["agent_status"] = a.Status
		}
		list = append(list, item)
		agents += "2026-10-26\tcode\t" + a.Name + "\tclaude\topus\thigh\t" + passTestSession + "\n"
		w.boxes[a.Pane] = a.Box
	}
	w.write(".swarm/agents.tsv", agents)
	w.write(".swarm/events.tsv", "")
	for _, e := range c.Events {
		w.event(e[0], e[1], e[2])
	}
	w.events = len(c.Events)
	if c.Resent != nil {
		w.write(".swarm/lead/resend", passTestTimes(strings.Join(c.Resent, "\n")+"\n"))
	}
	for stem, body := range c.Markers {
		w.write(".swarm/briefs/"+stem+".unsent", body)
	}
	data, err := json.Marshal(map[string]any{"result": map[string]any{"agents": list}})
	passMust(t, err)
	reads := filepath.Join(dir, "reads")
	passMust(t, os.MkdirAll(reads, 0o755))
	w.d = PassDeps{
		Store: store.Files{}, Events: events.New(store.Files{}, proj, dir, io.Discard), Project: proj,
		Agents: data, AgentsOK: true, Own: c.Own, Backlog: passTestBacklog, NameMax: 64,
		Projects: projects, Slack: "420", Reads: reads, Deadline: passTestNow.Add(20 * time.Second),
		Pid: passTestPid, Now: func() time.Time { return passTestNow },
		Upgrade: func() string { return "" },
		PS:      func(bool) (string, bool) { return "", true },
	}
	w.d.Busy = func(ps, name string, backlog bool) bool {
		passEq(t, name == passTestBacklog, backlog, "the backlog flag for "+name)
		w.busy++
		return ps != "" && strings.Contains(ps, " "+name)
	}
	w.d.ReadPane = func(pane string, wait time.Duration) (string, error) {
		passEq(t, HerdrWait, wait, "herdr wait")
		w.calls = append(w.calls, "herdr agent read "+pane+" --source recent-unwrapped")
		if c.ReadFails {
			return "", errors.New("exit 1")
		}
		return w.boxes[pane], nil
	}
	w.d.Enter = func(pane string, wait time.Duration) error {
		passEq(t, HerdrWait, wait, "herdr wait")
		w.calls = append(w.calls, "herdr pane send-keys "+pane+" Enter")
		return nil
	}
	return w
}

// passTestTimes puts the fixed delivery time and pid where a recording masked them.
func passTestTimes(s string) string {
	return strings.NewReplacer("<time>", passTestAt, "<pid>", strconv.Itoa(passTestPid)).Replace(s)
}

func (w *passWorld) path(rel string) string { return filepath.Join(w.dir, "proj", rel) }

func (w *passWorld) write(rel, body string) {
	w.t.Helper()
	passMust(w.t, os.MkdirAll(filepath.Dir(w.path(rel)), 0o755))
	passMust(w.t, os.WriteFile(w.path(rel), []byte(body), 0o644))
}

// event adds an events.tsv line at the delivery time, as resend_event does.
func (w *passWorld) event(cmd, target, outcome string) {
	w.t.Helper()
	f, err := os.OpenFile(w.path(".swarm/events.tsv"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	passMust(w.t, err)
	_, err = f.WriteString(passTestAt + "\t" + cmd + "\t" + target + "\tw:lead\t" + outcome + "\n")
	passMust(w.t, err)
	passMust(w.t, f.Close())
}

// resent is the resent file's lines, nil when there is none.
func (w *passWorld) resent() []string {
	data, err := os.ReadFile(w.path(".swarm/lead/resend"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// added is the command, target and outcome (without its tail) of each line the pass added to events.tsv.
func (w *passWorld) added() [][3]string {
	data, err := os.ReadFile(w.path(".swarm/events.tsv"))
	passMust(w.t, err)
	out := [][3]string{}
	lines := strings.SplitAfter(string(data), "\n")
	for _, l := range lines[w.events : len(lines)-1] {
		l = strings.TrimSuffix(l, "\n")
		f := strings.Split(l, "\t")
		if len(f) != 5 {
			w.t.Fatalf("events.tsv line %q has %d columns", l, len(f))
		}
		o, _, _ := strings.Cut(f[4], events.Sep)
		out = append(out, [3]string{f[1], f[2], o})
	}
	return out
}

// markers is each .unsent marker's stem and content.
func (w *passWorld) markers() map[string]string {
	out := map[string]string{}
	paths, err := filepath.Glob(w.path(".swarm/briefs/*.unsent"))
	passMust(w.t, err)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		passMust(w.t, err)
		out[strings.TrimSuffix(filepath.Base(p), ".unsent")] = string(data)
	}
	return out
}

// passLoad reads testdata/pass/<name>.json.
func passLoad(t *testing.T, name string) passCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "pass", name+".json"))
	passMust(t, err)
	var c passCase
	passMust(t, json.Unmarshal(data, &c))
	return c
}

// The cases of tests/diff_fixtures_resend.sh, as the bash pass ran them: each testdata/pass file was
// recorded once, at main d1e181a0a, with `tests/diff_run.sh --keep <dir> <tree> <tree> <fixture>...`,
// and holds the pane calls, the resent file, the resend lines and the markers that run left. The
// recording's <time> and <pid> masks stand for the fixture's delivery time and the wait's pid.
func TestPassRecorded(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "pass", "*.json"))
	passMust(t, err)
	passEq(t, 6, len(paths), "testdata/pass files")
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".json")
		t.Run(name, func(t *testing.T) {
			c := passLoad(t, name)
			w := passNew(t, c)
			w.d.Pass()
			passEq(t, c.Want.Calls, w.calls, "calls")
			var want []string
			if c.Want.Resent != nil {
				want = strings.Split(passTestTimes(strings.Join(c.Want.Resent, "\n")), "\n")
			}
			passEq(t, want, w.resent(), "resent")
			passEq(t, append([][3]string{}, c.Want.Events...), w.added(), "added events")
			markers := map[string]string{}
			for k, v := range c.Want.Markers {
				markers[k] = passTestTimes(v)
			}
			passEq(t, markers, w.markers(), "markers")
			if name == "resend_backlog" {
				passEq(t, 2, w.busy, "Busy asks, before the read and before the Enter")
			}
		})
	}
}

// passOne is one idle builder, rsa in w:p1, with a new story delivery and box in its pane.
func passOne(t *testing.T, box string) *passWorld {
	c := passCase{Own: "w:p1", Events: [][3]string{{"story", "rsa", "ok"}}}
	c.Agents = append(c.Agents, struct{ Name, Pane, Status, Box string }{"rsa", "w:p1", "idle", box})
	return passNew(t, c)
}

// passLine is rsa's delivery key, ended by end.
func passLine(end string) string { return "rsa\t" + passTestAt + "\tstory\t1" + end }

// A paste with no turn since: pending is in the resent file before the one Enter, then the resend
// line through the Appender, then resent and the done line.
func TestPassSendsEnter(t *testing.T) {
	w := passOne(t, passTestPaste)
	enter := w.d.Enter
	var atEnter []string
	w.d.Enter = func(pane string, wait time.Duration) error {
		atEnter = w.resent()
		return enter(pane, wait)
	}
	w.d.Pass()
	passEq(t, []string{passLine(passPending)}, atEnter, "resent at the Enter")
	passEq(t, []string{"herdr agent read w:p1 --source recent-unwrapped", "herdr pane send-keys w:p1 Enter"}, w.calls, "calls")
	passEq(t, [][3]string{{"resend", "rsa", "ok"}}, w.added(), "added events")
	passEq(t, []string{passLine(passPending), passLine(keyResent), passLine("")}, w.resent(), "resent")
	passExists(t, true, filepath.Join(w.d.Reads, "w:p1"))
	passExists(t, true, filepath.Join(w.d.Reads, "w:p1"+passSent))
}

// A clear box is done: its line and no Enter.
func TestPassClearBox(t *testing.T) {
	w := passOne(t, passTestClear)
	w.d.Pass()
	passEq(t, []string{"herdr agent read w:p1 --source recent-unwrapped"}, w.calls, "calls")
	passEq(t, []string{passLine("")}, w.resent(), "resent")
	passEq(t, [][3]string{}, w.added(), "added events")
}

// A failed read leaves <pane>.fail and nothing in the resent file.
func TestPassReadFails(t *testing.T) {
	for name, read := range map[string]func(string, time.Duration) (string, error){
		"failed": func(string, time.Duration) (string, error) { return passTestPaste, errors.New("exit 1") },
		"empty":  func(string, time.Duration) (string, error) { return "\n\n", nil },
	} {
		t.Run(name, func(t *testing.T) {
			w := passOne(t, passTestPaste)
			w.d.ReadPane = read
			w.d.Pass()
			passExists(t, true, filepath.Join(w.d.Reads, "w:p1"+passFailed))
			passExists(t, false, filepath.Join(w.d.Reads, "w:p1"))
			passEq(t, []string(nil), w.resent(), "resent")
			passEq(t, [][3]string{}, w.added(), "added events")
		})
	}
}

// A delivery that started between the first process read and the fresh one gets no Enter, and the
// line is left for the next poll.
func TestPassDeliveryBetweenReads(t *testing.T) {
	w := passOne(t, passTestPaste)
	var fresh []bool
	w.d.PS = func(f bool) (string, bool) {
		fresh = append(fresh, f)
		if f {
			return "bash swarm.sh tell rsa findings x", true
		}
		return "", true
	}
	w.d.Pass()
	passEq(t, []bool{false, true}, fresh, "fresh reads")
	passEq(t, []string{"herdr agent read w:p1 --source recent-unwrapped"}, w.calls, "calls")
	passEq(t, []string(nil), w.resent(), "resent")
}

// A fresh process read that fails gets no Enter either.
func TestPassFreshReadFails(t *testing.T) {
	w := passOne(t, passTestPaste)
	w.d.PS = func(f bool) (string, bool) { return "", !f }
	w.d.Pass()
	passEq(t, 1, len(w.calls), "calls")
	passEq(t, []string(nil), w.resent(), "resent")
}

// events.tsv grown since Rows read it (a delivery that began and ended while the pane was read)
// skips the Enter.
func TestPassEventsGrown(t *testing.T) {
	w := passOne(t, passTestPaste)
	read := w.d.ReadPane
	w.d.ReadPane = func(pane string, wait time.Duration) (string, error) {
		w.event("tell:nudge", "rsa", "ok")
		return read(pane, wait)
	}
	w.d.Pass()
	passEq(t, []string{"herdr agent read w:p1 --source recent-unwrapped"}, w.calls, "calls")
	passEq(t, []string(nil), w.resent(), "resent")
}

// A failed Enter logs its outcome and leaves the line pending only.
func TestPassEnterFails(t *testing.T) {
	w := passOne(t, passTestPaste)
	w.d.Enter = func(string, time.Duration) error { return errors.New("exit 1") }
	w.d.Pass()
	passEq(t, [][3]string{{"resend", "rsa", "herdr could not send Enter to w:p1"}}, w.added(), "added events")
	passEq(t, []string{passLine(passPending)}, w.resent(), "resent")
}

// The read after the Enter that still finds the paste and no turn writes rechecked and the marker.
func TestPassAfterMarks(t *testing.T) {
	w := passOne(t, passTestPaste)
	w.write(".swarm/lead/resend", strings.Join([]string{passLine(passPending), passLine(keyResent), passLine("")}, "\n")+"\n")
	w.d.Pass()
	passEq(t, []string{"herdr agent read w:p1 --source recent-unwrapped"}, w.calls, "calls")
	passEq(t, passLine(keyRechecked), w.resent()[3], "resent")
	passEq(t, map[string]string{"rsa": "rsa w:p1 builder\npid " + strconv.Itoa(passTestPid) + "\n"}, w.markers(), "markers")
}

// A marker the after read cannot write gets no rechecked line, so the next poll reads the pane again.
func TestPassAfterMarkFails(t *testing.T) {
	w := passOne(t, passTestPaste)
	before := []string{passLine(passPending), passLine(keyResent), passLine("")}
	w.write(".swarm/lead/resend", strings.Join(before, "\n")+"\n")
	w.d.Store = passNoRename{store.Files{}}
	w.d.Pass()
	passEq(t, before, w.resent(), "resent")
	passEq(t, map[string]string{}, w.markers(), "markers")
}

// passNoRename is a store that cannot rename a file over another.
type passNoRename struct{ store.Files }

func (passNoRename) Rename(string, string) error { return errors.New("no") }

// A clear box takes an idle agent's marker down.
func TestPassClearTakesMarker(t *testing.T) {
	w := passOne(t, passTestClear)
	w.write(".swarm/briefs/rsa.unsent", "rsa w:p1 builder\npid 1\n")
	w.d.Pass()
	passEq(t, map[string]string{}, w.markers(), "markers")
}

// A busy agent is not read.
func TestPassBusyNotRead(t *testing.T) {
	w := passOne(t, passTestPaste)
	w.d.PS = func(bool) (string, bool) { return "bash swarm.sh story rsa", true }
	w.d.Pass()
	passEq(t, []string(nil), w.calls, "calls")
	passEq(t, []string(nil), w.resent(), "resent")
}

// No read starts at or past the deadline: the first read takes the clock past it, and the second
// agent is left for the next poll.
func TestPassDeadline(t *testing.T) {
	c := passCase{Own: "w:p1 w:p2", Events: [][3]string{{"story", "rsa", "ok"}, {"story", "rsb", "ok"}}}
	for _, n := range []string{"rsa", "rsb"} {
		c.Agents = append(c.Agents, struct{ Name, Pane, Status, Box string }{n, "w:p" + map[string]string{"rsa": "1", "rsb": "2"}[n], "idle", passTestClear})
	}
	w := passNew(t, c)
	now := passTestNow
	w.d.Now = func() time.Time { return now }
	read := w.d.ReadPane
	w.d.ReadPane = func(pane string, wait time.Duration) (string, error) {
		now = w.d.Deadline
		return read(pane, wait)
	}
	w.d.Pass()
	passEq(t, []string{"herdr agent read w:p1 --source recent-unwrapped"}, w.calls, "calls")
}

// Nothing is read without the poll's list, while an upgrade runs, or with no process list.
func TestPassReadsNothing(t *testing.T) {
	for name, set := range map[string]func(*PassDeps){
		"no list":    func(d *PassDeps) { d.AgentsOK = false },
		"upgrade":    func(d *PassDeps) { d.Upgrade = func() string { return "- pid 1, log x" } },
		"no ps":      func(d *PassDeps) { d.PS = func(bool) (string, bool) { return "", false } },
		"none idle":  func(d *PassDeps) { d.Agents = []byte(`{"result":{"agents":[]}}`) },
		"bad list":   func(d *PassDeps) { d.Agents = []byte(`idle`) },
		"no lead":    func(d *PassDeps) { d.Store = passNoMkdir{store.Files{}} },
		"past start": func(d *PassDeps) { d.Deadline = passTestNow },
	} {
		t.Run(name, func(t *testing.T) {
			w := passOne(t, passTestPaste)
			set(&w.d)
			w.d.Pass()
			passEq(t, []string(nil), w.calls, "calls")
			passEq(t, []string(nil), w.resent(), "resent")
		})
	}
}

// passNoMkdir is a store that cannot make a folder.
type passNoMkdir struct{ store.Files }

func (passNoMkdir) MkdirAll(string) error { return errors.New("no") }

// passMust fails the test at once on err.
func passMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// passEq fails the test when got is not want.
func passEq(t *testing.T, want, got any, what string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s:\n got %#v\nwant %#v", what, got, want)
	}
}

// passExists fails the test when path's being there is not want.
func passExists(t *testing.T, want bool, path string) {
	t.Helper()
	if _, err := os.Stat(path); (err == nil) != want {
		t.Errorf("%s there: %v, want %v", path, err == nil, want)
	}
}
