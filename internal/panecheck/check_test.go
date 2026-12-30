package panecheck

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/screen"
)

// checkNone stands for an empty field in the testdata files.
const checkNone = "~"

// checkBound is each herdr call's bound, which checkHerdr holds its callers to.
const checkBound = 10 * time.Second

// checkReaders is how many readers race on one stop.
const checkReaders = 8

// checkPane is the one pane of this project's that every agent here runs in.
const checkPane = "w1:p1"

// checkHerdr is a herdr with one pane showing text ("" a read that fails) and one agent, name, with
// status ("" for an agent it does not list). read, when set, runs in each pane read.
type checkHerdr struct {
	iface.AgentRunner
	t                  *testing.T
	text, name, status string
	read               func()
}

func (h *checkHerdr) ReadPane(pane string, bound time.Duration) (string, bool, error) {
	if pane != checkPane || bound != checkBound {
		h.t.Errorf("ReadPane(%q, %s), want %q within %s", pane, bound, checkPane, checkBound)
	}
	if h.read != nil {
		h.read()
	}
	if h.text == "" {
		return "", false, errors.New("no such pane")
	}
	return h.text, false, nil
}

func (h *checkHerdr) Agents(bound time.Duration) ([]byte, error) {
	if bound != checkBound {
		h.t.Errorf("Agents(%s), want %s", bound, checkBound)
	}
	if h.status == "" {
		return []byte(`{"result":{"agents":[]}}`), nil
	}
	return fmt.Appendf(nil, `{"result":{"agents":[{"name":%q,"pane_id":%q,"agent_status":%q}]}}`, h.name, checkPane, h.status), nil
}

// checkRig is Deps over a project of its own, with the clock at now.
type checkRig struct {
	Deps
	herdr   *checkHerdr
	now     int64
	project string
}

func newCheckRig(t *testing.T) *checkRig {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", "")
	r := &checkRig{herdr: &checkHerdr{t: t}, project: t.TempDir()}
	state := filepath.Join(r.project, "state")
	checkOK(t, os.Mkdir(state, 0o755))
	checkOK(t, os.WriteFile(filepath.Join(state, "tab"), []byte(checkPane+" story-a\n"), 0o644))
	st := store.Files{}
	r.Deps = Deps{
		Store: st, Runner: r.herdr, Now: func() time.Time { return time.Unix(r.now, 0) }, Bound: checkBound,
		PaneDir: filepath.Join(r.project, ".swarm", "panes"), StateDir: state,
		Fields: agentnames.FieldsDeps{Store: st, Agents: "testdata/agents.tsv", Stories: "testdata/none",
			Roles: "code code-opus", Max: 32},
		Events: events.New(st, r.project, filepath.Join(r.project, "no-plugin"), os.Stderr),
		Stop:   screen.Stop, StopID: screen.StopID, Sum: screen.Sum,
	}
	return r
}

// plant leaves name's lock as another reader made it, age seconds before now.
func (r *checkRig) plant(t *testing.T, name string, age int64) string {
	t.Helper()
	lock := filepath.Join(r.PaneDir, name+".lock")
	checkOK(t, os.MkdirAll(lock, 0o755))
	at := time.Unix(r.now-age, 0)
	checkOK(t, os.Chtimes(lock, at, at))
	return lock
}

// incidents is the target and outcome columns of each line of events.tsv, each with its newline, as
// the recorder cut them.
func (r *checkRig) incidents(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for line := range strings.Lines(checkRead(t, filepath.Join(r.project, events.LogFile))) {
		f := strings.Split(line, "\t")
		if len(f) != 5 || f[1] != incident {
			t.Fatalf("events.tsv line %q is no incident of five columns", line)
		}
		b.WriteString(f[2] + "\t" + f[4])
	}
	return b.String()
}

func checkOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// checkRead is path's text, "" when there is no file.
func checkRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

// checkRows is the tab-separated rows of testdata/<file>, its # lines left out.
func checkRows(t *testing.T, file string, columns int) [][]string {
	t.Helper()
	var rows [][]string
	for line := range strings.Lines(checkRead(t, "testdata/"+file)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != columns {
			t.Fatalf("%s row %q has %d columns, want %d", file, line, len(f), columns)
		}
		rows = append(rows, f)
	}
	if len(rows) == 0 {
		t.Fatalf("%s holds no rows", file)
	}
	return rows
}

// checkOr is s, or "" for checkNone.
func checkOr(s string) string {
	if s == checkNone {
		return ""
	}
	return s
}

// checkTime is a row's time, 0 for checkNone.
func checkTime(t *testing.T, s string) int64 {
	t.Helper()
	if s == checkNone {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	checkOK(t, err)
	return n
}

// checkQuote is s as the recorder's q wrote it, and checkNone for "".
func checkQuote(s string) string {
	if s == "" {
		return checkNone
	}
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`).Replace(s)
}

// checkScreen is a step's screen, "" for checkNone.
func checkScreen(t *testing.T, name string) string {
	t.Helper()
	if name == checkNone {
		return ""
	}
	text := checkRead(t, "testdata/screens/"+name+".txt")
	if text == "" {
		t.Fatalf("no screen %s", name)
	}
	return text
}

// checkSum is the checksum of a step's screen, "" for checkNone.
func checkSum(t *testing.T, name string) string {
	t.Helper()
	if name == checkNone {
		return ""
	}
	return screen.Sum(checkScreen(t, name))
}

// If Check or StopKind read, recorded or logged a pane otherwise than pane_check and stop_kind did over
// the steps in testdata/steps.tsv (pane_at kept or moved, a stop before its turn ended, one still on the
// resumed sum, the same stop twice, a new one after a resume, one that scrolls, an empty read, a lock held
// and a stale one), a step would no longer give the recorder's row, and this goes red.
func TestCheckIsPaneCheck(t *testing.T) {
	steps, want := checkRows(t, "steps.tsv", 10), checkRows(t, "expected.tsv", 8)
	if len(steps) != len(want) {
		t.Fatalf("steps.tsv has %d steps and expected.tsv %d rows; change both by hand", len(steps), len(want))
	}
	var r *checkRig
	for i, s := range steps {
		if i == 0 || steps[i-1][0] != s[0] {
			r = newCheckRig(t)
		}
		name := s[1]
		r.herdr.text, r.herdr.name, r.herdr.status = checkScreen(t, s[2]), name, checkOr(s[3])
		r.now = checkTime(t, s[4])
		if s[9] != checkNone {
			r.plant(t, name, checkTime(t, s[9]))
		}
		kind := r.StopKind(name, checkPane)
		before := len(r.incidents(t))
		p := r.Check(Read{Name: name, Target: checkPane, Started: checkTime(t, s[5]), ResumedSum: checkSum(t, s[6]),
			Seen: checkTime(t, s[7]), SeenSum: checkSum(t, s[8])})
		at, lock := "", "gone"
		if p.At != 0 {
			at = strconv.FormatInt(p.At, 10)
		}
		if _, err := os.Lstat(filepath.Join(r.PaneDir, name+".lock")); err == nil {
			lock = "there"
		}
		got := []string{s[0], checkQuote(kind), checkQuote(p.Kind), checkQuote(at), checkQuote(p.Line),
			checkQuote(checkRead(t, filepath.Join(r.PaneDir, name))), lock, checkQuote(r.incidents(t)[before:])}
		if g, w := strings.Join(got, "\t"), strings.Join(want[i], "\t"); g != w {
			t.Errorf("step %d, %s:\n  Check %s\n  bash  %s", i+1, strings.Join(s, " "), g, w)
		}
	}
}

// If Check took no lock, or one that two readers can both hold, several of eight readers of one new stop
// would each log it, and this goes red. Each reader waits in its pane read until all eight are in theirs,
// so all have tried the lock before any lets go of it.
func TestCheckOfEightReadersOneLogsTheStop(t *testing.T) {
	r := newCheckRig(t)
	r.now = 100000
	r.herdr.text, r.herdr.name, r.herdr.status = checkScreen(t, "stop"), "story-a", "idle"
	var in, done sync.WaitGroup
	in.Add(checkReaders)
	r.herdr.read = func() { in.Done(); in.Wait() }
	panes := make([]Pane, checkReaders)
	for i := range panes {
		done.Add(1)
		go func() {
			defer done.Done()
			panes[i] = r.Check(Read{Name: "story-a", Target: checkPane})
		}()
	}
	done.Wait()
	if n := strings.Count(r.incidents(t), "\n"); n != 1 {
		t.Errorf("eight readers of one stop logged %d incidents, want 1:\n%s", n, r.incidents(t))
	}
	for i, p := range panes {
		if p.Kind != screen.KindAPIError || p.At != r.now {
			t.Errorf("reader %d got %+v, want the stop at %d, as each reads with or without the lock", i, p, r.now)
		}
	}
	names, err := os.ReadDir(r.PaneDir)
	checkOK(t, err)
	if len(names) != 1 || names[0].Name() != "story-a" {
		t.Errorf("PANE_DIR holds %v after the readers, want the record alone", names)
	}
}

// If Check moved its lock from PANE_DIR/<name>.lock, a bash reader and a Go one would each hold a lock of
// their own and both log one stop; if it let go before its read, so could two Go ones. This goes red.
func TestCheckHoldsTheLockWhileItReads(t *testing.T) {
	r := newCheckRig(t)
	r.now = 100000
	r.herdr.text, r.herdr.name, r.herdr.status = checkScreen(t, "work1"), "story-a", "working"
	var during []string
	r.herdr.read = func() {
		entries, err := os.ReadDir(r.PaneDir)
		checkOK(t, err)
		for _, e := range entries {
			during = append(during, e.Name())
		}
	}
	r.Check(Read{Name: "story-a", Target: checkPane})
	if len(during) != 1 || during[0] != "story-a.lock" {
		t.Errorf("PANE_DIR holds %q during the read, want story-a.lock alone", during)
	}
}

// If Check read a pane for no agent, its record and lock would be PANE_DIR's own path: this goes red.
func TestCheckOfNoAgentReadsNothing(t *testing.T) {
	r := newCheckRig(t)
	r.herdr.read = func() { t.Error("Check with no name read the pane") }
	if p := r.Check(Read{Target: checkPane}); p != (Pane{}) {
		t.Errorf("Check with no name = %+v, want nothing", p)
	}
	if _, err := os.Lstat(r.PaneDir); err == nil {
		t.Error("Check with no name made PANE_DIR")
	}
}

// If a pane that another project's agent of the same name holds counted, TurnEnded would take that
// agent's status for this one's: this goes red.
func TestCheckTurnEndedReadsOnlyOwnPanes(t *testing.T) {
	r := newCheckRig(t)
	r.herdr.name, r.herdr.status = "story-a", "idle"
	if !r.TurnEnded("story-a") {
		t.Error("TurnEnded of an idle agent in this project's pane = false, want true")
	}
	checkOK(t, os.WriteFile(filepath.Join(r.StateDir, "tab"), []byte("w9:p9 story-a\n"), 0o644))
	if r.TurnEnded("story-a") {
		t.Error("TurnEnded of an agent in a pane this project did not open = true, want false")
	}
}
