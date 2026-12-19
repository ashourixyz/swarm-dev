package idleclose

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// idleAt is the stopped clock's start, a whole second.
var idleAt = time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)

// The waiter's own pid (the parent swarm.sh's) and the pid of the command it waits on.
const (
	idleSelf = 4242
	idlePid  = "777"
)

// The Claude Code lists a case gives: its session busy, waiting on a prompt, idle, or gone from the list.
const (
	idleBusy    = `[{"sessionId":"sid-1","status":"busy"}]`
	idleWaiting = `[{"sessionId":"sid-1","status":"waiting","waitingFor":"permission"}]`
	idleIdle    = `[{"sessionId":"sid-1","status":"idle"}]`
	idleGone    = `[]`
)

// idleStore is the real store over the case's project, with kill -0 answered by the rig.
type idleStore struct {
	store.Files
	alive func(pid int) bool
}

func (s idleStore) Alive(pid int) bool { return s.alive(pid) }

// idleRig is Deps over a temp project, a stopped clock that each sleep moves on, and fakes that log
// each read and close in calls and each event line in events, as events.tsv's close-when-idle rows read.
type idleRig struct {
	t          *testing.T
	now        time.Time
	aliveUntil time.Time // the command runs while the clock is before it
	claude     string    // Claude Code's list; claudeErr fails the call
	claudeErr  bool
	herdr      string // herdr's agent list; herdrErr fails the call
	herdrErr   bool
	between    bool
	collected  func(name string) bool
	shutOK     bool
	paneEnd    PaneEnd
	paneErr    error
	firstRead  time.Time
	calls      []string
	events     []string
	out        strings.Builder
	proj       string
	deps       Deps
}

func newIdleRig(t *testing.T) *idleRig {
	r := &idleRig{t: t, now: idleAt, aliveUntil: idleAt, claude: idleIdle, shutOK: true, proj: t.TempDir(),
		collected: func(string) bool { return false }}
	r.write(".swarm/agents.tsv", "2026-11-01T00:00:00Z\treview\treview-a\tclaude\tm\ta\tsid-1\n"+
		"2026-11-01T00:00:00Z\tconduct\tconduct-e\tclaude\tm\te\tsid-1\n")
	r.write(".swarm/closing/review-a.pid", "4242\n")
	r.write(".swarm/closing/conduct-e.pid", "4242\n")
	r.deps = Deps{
		Store:      idleStore{alive: func(int) bool { return r.now.Before(r.aliveUntil) }},
		Out:        &r.out,
		Now:        func() time.Time { return r.now },
		Sleep:      func(d time.Duration) { r.now = r.now.Add(d) },
		StateDir:   filepath.Join(r.proj, ".swarm", "state"),
		ClosingDir: filepath.Join(r.proj, ".swarm", "closing"),
		AgentsLog:  filepath.Join(r.proj, ".swarm", "agents.tsv"),
		Self:       idleSelf, IdleSecs: 1200, CmdSecs: 1200, Poll: 5 * time.Second,
		ClaudeAgents:    r.claudeAgents,
		Agents:          r.agents,
		HerdrStatus:     r.herdrStatus,
		Between:         func(name string) bool { r.log("between " + name); return r.between },
		ConductEpic:     func(name string) string { return strings.TrimPrefix(name, conductorPrefix) },
		ConductorReport: func(name string) string { return r.proj + "/.swarm/" + name + ".report.md" },
		ReportCollected: func(name, _ string, tried bool) bool { r.log("collected " + name); return tried && r.collected(name) },
		Event:           func(name, outcome string) { r.events = append(r.events, "close-when-idle "+name+" "+outcome) },
	}
	r.deps.Closers = Closers{
		Shut: func(name string) bool { r.log("shut " + name); return r.shutOK },
		ClosePane: func(pane, who string) (PaneEnd, error) {
			r.log("close-pane " + pane + " " + who)
			return r.paneEnd, r.paneErr
		},
	}
	return r
}

func (r *idleRig) write(rel, text string) {
	r.t.Helper()
	p := filepath.Join(r.proj, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *idleRig) log(call string) {
	if r.firstRead.IsZero() {
		r.firstRead = r.now
	}
	r.calls = append(r.calls, call)
}

func (r *idleRig) claudeAgents() ([]byte, error) {
	r.log("claude")
	if r.claudeErr {
		return nil, errors.New("claude agents failed")
	}
	return []byte(r.claude), nil
}

func (r *idleRig) agents() ([]byte, error) {
	r.log("herdr")
	if r.herdrErr {
		return nil, errors.New("herdr agent list failed")
	}
	return []byte(r.herdr), nil
}

// herdrStatus is list_field's read over the project's own panes, as the wiring gives it.
func (r *idleRig) herdrStatus(list []byte, agent string) string {
	v, err := agentnames.Field(list, agentnames.OwnPanes(store.Files{}, r.deps.StateDir),
		agentnames.Query{Name: agent, Field: agentnames.FieldStatus})
	if err != nil {
		return ""
	}
	return v
}

// herdrHas sets herdr's list to one agent, name in pane with status; an empty status lists none.
func (r *idleRig) herdrHas(name, pane, status string) {
	r.herdr = `{"result":{"agents":[]}}`
	if status != "" {
		r.herdr = `{"result":{"agents":[{"name":"` + name + `","pane_id":"` + pane + `","agent_status":"` + status + `"}]}}`
	}
}

// review lays retired review-a's record, pane w:r as <record>, and waits on it.
func (r *idleRig) review(record string) error {
	r.write(".swarm/state/a", "w:r "+record+"\n")
	return Wait(r.deps, "review-a", "w:r", idlePid)
}

// conductor lays conductor <name>'s record, pane w:c, and waits on it.
func (r *idleRig) conductor(name string) error {
	r.write(".swarm/state/e", "w:c conductor\n")
	return Wait(r.deps, name, "w:c", idlePid)
}

func (r *idleRig) eventsAre(want ...string) {
	r.t.Helper()
	if !reflect.DeepEqual(r.events, want) && !(len(want) == 0 && len(r.events) == 0) {
		r.t.Errorf("events:\n got %q\nwant %q", r.events, want)
	}
}

func (r *idleRig) called(call string) bool { return slices.Contains(r.calls, call) }

func (r *idleRig) pidFile(name string) bool {
	_, err := os.Stat(filepath.Join(r.proj, ".swarm", "closing", name+".pid"))
	return err == nil
}

func TestWaitUsage(t *testing.T) {
	for _, c := range [][3]string{{"", "w:r", "1"}, {"review-a", "", "1"}, {"review-a", "w:r", ""}, {"review-a", "w:r", "12a"}, {"review-a", "w:r", "-1"}} {
		r := newIdleRig(t)
		if err := Wait(r.deps, c[0], c[1], c[2]); !errors.Is(err, ErrUsage) {
			t.Errorf("Wait(%q): got %v, want the usage die", c, err)
		}
		if len(r.calls) != 0 || !r.pidFile("review-a") {
			t.Errorf("Wait(%q) read %q or removed the pid file", c, r.calls)
		}
	}
	if ErrUsage.Error() != "usage: swarm.sh _close-when-idle <name> <pane> <pid>" {
		t.Errorf("the usage die says %q", ErrUsage)
	}
}

// The command still running past CLOSE_CMD_SECONDS: nothing read, and the left open line.
func TestWaitCommandStillRunning(t *testing.T) {
	r := newIdleRig(t)
	r.aliveUntil = idleAt.Add(24 * time.Hour)
	if err := r.review("review-a-done"); err != nil {
		t.Fatal(err)
	}
	r.eventsAre("close-when-idle review-a left open: the command that retired it (pid 777) was still running 1200s later; close its pane w:r with swarm.sh tidy --yes once it is done")
	if len(r.calls) != 0 {
		t.Errorf("read %q while the command ran", r.calls)
	}
	if got := r.now.Sub(idleAt); got < 1200*time.Second || got >= 1205*time.Second {
		t.Errorf("left open after %v, want 1200s", got)
	}

	r = newIdleRig(t)
	r.aliveUntil = idleAt.Add(24 * time.Hour)
	if err := r.conductor("conduct-e"); err != nil {
		t.Fatal(err)
	}
	r.eventsAre("close-when-idle conduct-e left open: the merge that landed its Finish PR (pid 777) was still running 1200s later; close it with swarm.sh close conduct-e once it is done")
}

// Nothing is read while the command runs, and CLOSE_IDLE_SECONDS counts from its exit.
func TestWaitReadsOnceTheCommandExits(t *testing.T) {
	r := newIdleRig(t)
	r.aliveUntil = idleAt.Add(100 * time.Second)
	r.claude = idleBusy
	if err := r.review("review-a-done"); err != nil {
		t.Fatal(err)
	}
	if r.firstRead.Before(r.aliveUntil) {
		t.Errorf("first read at %v, before the command exited at %v", r.firstRead, r.aliveUntil)
	}
	if got := r.now.Sub(r.aliveUntil); got < 1200*time.Second || got >= 1205*time.Second {
		t.Errorf("left open %v after the command exited, want 1200s", got)
	}
	r.eventsAre("close-when-idle review-a left open: it was still busy 1200s after the command that retired it exited; close its pane w:r with swarm.sh tidy --yes once it is done")
}

func TestWaitClosesReviewPane(t *testing.T) {
	for _, c := range []struct{ name, record string }{
		{"review-a", "review-a-done"},
		{"review-a", "review-a-done2"},
		{"review-a", "review-a-done9"},
		{"review-a-very-long-story-slug-here", "review-a-very-long-story-sl-done"},
		{"review-a-very-long-story-slug-here", "review-a-very-long-story-s-done3"},
	} {
		r := newIdleRig(t)
		r.write(".swarm/agents.tsv", "2026-11-01T00:00:00Z\treview\t"+c.name+"\tclaude\tm\ta\tsid-1\n")
		r.write(".swarm/state/a", "w:r "+c.record+"\n")
		if err := Wait(r.deps, c.name, "w:r", idlePid); err != nil {
			t.Fatal(err)
		}
		if !r.called("close-pane w:r " + c.record) {
			t.Errorf("%s as %s: no close of w:r, calls %q", c.name, c.record, r.calls)
		}
		r.eventsAre("close-when-idle " + c.name + " closed (pane w:r)")
	}
}

// The pane's record naming another agent: nothing closed, and the line says what it names.
func TestWaitRecordNamesAnother(t *testing.T) {
	for _, c := range []struct{ name, pane, record, want string }{
		{"review-a", "w:r", "w:r review-b-done", "pane w:r is no longer recorded as retired review-a (its record says 'review-b-done'), so nothing was closed\n"},
		{"review-a", "w:r", "w:r review-a", "pane w:r is no longer recorded as retired review-a (its record says 'review-a'), so nothing was closed\n"},
		{"review-a", "w:r", "w:r review-a-done1", "pane w:r is no longer recorded as retired review-a (its record says 'review-a-done1'), so nothing was closed\n"},
		{"review-a", "w:r", "w:r review-a-done22", "pane w:r is no longer recorded as retired review-a (its record says 'review-a-done22'), so nothing was closed\n"},
		{"review-a", "w:r", "w:x review-a-done", "pane w:r is no longer recorded as retired review-a (its record says ''), so nothing was closed\n"},
		{"review-a", "w:r", "w:r review-a-done\nw:r review-b-done", "pane w:r is no longer recorded as retired review-a (its record says 'review-a-done\nreview-b-done'), so nothing was closed\n"},
		{"conduct-e", "w:c", "w:c conduct-e", "pane w:c is no longer recorded as conduct-e's (its record says 'conduct-e'), so nothing was closed\n"},
		{"conduct-e", "w:c", "w:c conductor extra", "pane w:c is no longer recorded as conduct-e's (its record says ''), so nothing was closed\n"},
	} {
		r := newIdleRig(t)
		r.write(".swarm/state/a", c.record+"\n")
		if err := Wait(r.deps, c.name, c.pane, idlePid); err != nil {
			t.Fatal(err)
		}
		if r.out.String() != c.want {
			t.Errorf("record %q: printed %q, want %q", c.record, r.out.String(), c.want)
		}
		r.eventsAre()
		if len(r.calls) != 0 {
			t.Errorf("record %q: read or closed %q", c.record, r.calls)
		}
	}
}

// The session busy, waiting or unknown, whatever herdr says: nothing closed, herdr not read, and
// the left open line gives the session's state.
func TestWaitSessionFirst(t *testing.T) {
	for _, s := range []struct{ list, word string }{{idleBusy, "busy"}, {idleWaiting, "waiting: permission"}, {"", "unknown"}} {
		for _, h := range []string{"idle", "done", ""} {
			r := newIdleRig(t)
			r.deps.IdleSecs = 1
			r.claude, r.claudeErr = s.list, s.list == ""
			r.herdrHas("review-a-done", "w:r", h)
			if err := r.review("review-a-done"); err != nil {
				t.Fatal(err)
			}
			r.eventsAre("close-when-idle review-a left open: it was still " + s.word + " 1s after the command that retired it exited; close its pane w:r with swarm.sh tidy --yes once it is done")
			if r.called("herdr") || r.called("close-pane w:r review-a-done") {
				t.Errorf("session %s, herdr %q: calls %q", s.word, h, r.calls)
			}
			if !strings.Contains(r.out.String(), "read "+s.word+"\n") {
				t.Errorf("session %s: printed %q", s.word, r.out.String())
			}
		}
	}
}

// herdr answers where the session says herdr (none recorded) or gone: idle, done or no agent closes,
// working is left open, named.
func TestWaitHerdrForNoSession(t *testing.T) {
	for _, s := range []string{"herdr", "gone"} {
		for _, h := range []struct{ status, read string }{{"idle", "herdr:idle"}, {"done", "herdr:done"}, {"", "herdr:"}, {"working", "herdr:working"}} {
			r := newIdleRig(t)
			r.deps.IdleSecs = 1
			if s == "herdr" {
				r.write(".swarm/agents.tsv", "")
			} else {
				r.claude = idleGone
			}
			r.herdrHas("review-a-done", "w:r", h.status)
			if err := r.review("review-a-done"); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(r.out.String(), "read "+h.read+"\n") {
				t.Errorf("session %s, herdr %q: printed %q", s, h.status, r.out.String())
			}
			if h.status == "working" {
				r.eventsAre("close-when-idle review-a left open: it was still working 1s after the command that retired it exited; close its pane w:r with swarm.sh tidy --yes once it is done")
				continue
			}
			r.eventsAre("close-when-idle review-a closed (pane w:r)")
		}
	}
}

// herdr's list failing, or answering with what does not parse as one, reads as unknown, never as no
// agent: nothing closed.
func TestWaitHerdrListUnreadable(t *testing.T) {
	for _, c := range []struct {
		fail bool
		list string
	}{{true, ""}, {false, `{"result":{}}`}, {false, `not json`}, {false, `[]`}, {false, `{"result":[]}`}} {
		r := newIdleRig(t)
		r.deps.IdleSecs = 5
		r.claude = idleGone
		r.herdrErr, r.herdr = c.fail, c.list
		if err := r.conductor("conduct-e"); err != nil {
			t.Fatal(err)
		}
		r.eventsAre("close-when-idle conduct-e left open: it was still unknown 5s after the merge that landed its Finish PR exited; close it with swarm.sh close conduct-e once it is done")
		if !strings.Contains(r.out.String(), "read herdr:unknown\n") || r.called("shut conduct-e") {
			t.Errorf("list %q failing %v: printed %q, calls %q", c.list, c.fail, r.out.String(), r.calls)
		}
	}
}

// A conductor reads herdr under its own name, not its record's conductor, which herdr has no agent
// called: working there keeps it open, done closes it.
func TestWaitConductorHerdrName(t *testing.T) {
	for _, c := range []struct{ status, want string }{
		{"working", "close-when-idle conduct-e left open: it was still working 1s after the merge that landed its Finish PR exited; close it with swarm.sh close conduct-e once it is done"},
		{"done", "close-when-idle conduct-e closed (pane w:c)"},
	} {
		r := newIdleRig(t)
		r.deps.IdleSecs = 1
		r.claude = idleGone
		r.collected = func(string) bool { return true }
		r.herdrHas("conduct-e", "w:c", c.status)
		if err := r.conductor("conduct-e"); err != nil {
			t.Fatal(err)
		}
		r.eventsAre(c.want)
	}
}

// A conductor closes only once its report is collected: uncollected it is left open, then once
// collected under its full conduct-<epic> (herdr holds the name cut) Shut closes it.
func TestWaitConductorCollected(t *testing.T) {
	r := newIdleRig(t)
	r.deps.IdleSecs = 1
	if err := r.conductor("conduct-e"); err != nil {
		t.Fatal(err)
	}
	r.eventsAre("close-when-idle conduct-e left open: its report was still not collected 1s after the merge that landed its Finish PR exited; collect it, and its close closes it")
	if r.called("shut conduct-e") {
		t.Errorf("shut before its report was collected: %q", r.calls)
	}

	const cut, full = "conduct-a-very-long-epic-slug-fo", "conduct-a-very-long-epic-slug-for-cut-names"
	r = newIdleRig(t)
	r.deps.ConductEpic = func(string) string { return "a-very-long-epic-slug-for-cut-names" }
	r.write(".swarm/agents.tsv", "2026-11-01T00:00:00Z\tconduct\t"+cut+"\tclaude\tm\te\tsid-1\n")
	collectAt := idleAt.Add(60 * time.Second)
	r.collected = func(name string) bool { return name == full && !r.now.Before(collectAt) }
	if err := r.conductor(cut); err != nil {
		t.Fatal(err)
	}
	r.eventsAre("close-when-idle " + cut + " closed (pane w:c)")
	if !r.called("shut "+cut) || r.now.Before(collectAt) {
		t.Errorf("shut at %v, before the collect at %v, or not at all: %q", r.now, collectAt, r.calls)
	}
	if !r.called("collected "+cut) || !strings.Contains(r.out.String(), "read idle\n") {
		t.Errorf("the report was not looked for under the cut name: %q", r.calls)
	}
}

// A conductor busy with only its own waits (Between) is between turns, and closes; busy with
// another task live, it is left open.
func TestWaitConductorBetween(t *testing.T) {
	for _, between := range []bool{true, false} {
		r := newIdleRig(t)
		r.deps.IdleSecs = 1
		r.claude, r.between = idleBusy, between
		r.collected = func(string) bool { return true }
		if err := r.conductor("conduct-e"); err != nil {
			t.Fatal(err)
		}
		if between {
			r.eventsAre("close-when-idle conduct-e closed (pane w:c)")
			continue
		}
		r.eventsAre("close-when-idle conduct-e left open: it was still busy 1s after the merge that landed its Finish PR exited; close it with swarm.sh close conduct-e once it is done")
	}
	// A review agent's busy is never read as between.
	r := newIdleRig(t)
	r.deps.IdleSecs = 1
	r.claude, r.between = idleBusy, true
	if err := r.review("review-a-done"); err != nil {
		t.Fatal(err)
	}
	if r.called("between review-a") || len(r.events) != 1 || !strings.Contains(r.events[0], "still busy") {
		t.Errorf("review-a busy: calls %q, events %q", r.calls, r.events)
	}
}

// A pane herdr cannot close is left open with a line; one whose record went is said, with no line.
func TestWaitPaneNotClosed(t *testing.T) {
	r := newIdleRig(t)
	r.paneEnd = PaneKept
	if err := r.review("review-a-done"); err != nil {
		t.Fatal(err)
	}
	r.eventsAre("close-when-idle review-a left open: herdr could not close its pane w:r; close it with swarm.sh tidy --yes")

	r = newIdleRig(t)
	r.paneEnd = PaneNoRecord
	if err := r.review("review-a-done"); err != nil {
		t.Fatal(err)
	}
	r.eventsAre()
	if !strings.HasSuffix(r.out.String(), "pane w:r left its tab record while it was closed, so nothing was closed\n") {
		t.Errorf("printed %q", r.out.String())
	}

	r = newIdleRig(t)
	r.shutOK = false
	r.collected = func(string) bool { return true }
	if err := r.conductor("conduct-e"); err != nil {
		t.Fatal(err)
	}
	r.eventsAre("close-when-idle conduct-e left open: its pane w:c could not be closed (see .swarm/closing/conduct-e.log); close it with swarm.sh close conduct-e")

	// A die inside close_pane ends the waiter there: no line, and the pid file kept.
	r = newIdleRig(t)
	r.paneErr = errors.New("close_pane died")
	if err := r.review("review-a-done"); !errors.Is(err, r.paneErr) {
		t.Errorf("got %v, want close_pane's die", err)
	}
	r.eventsAre()
	if !r.pidFile("review-a") {
		t.Error("the pid file went after a die")
	}
}

// The pid file goes only while it holds the waiter's own pid, its trailing newlines aside.
func TestWaitPidFile(t *testing.T) {
	for _, c := range []struct {
		text string
		kept bool
	}{{"4242\n", false}, {"4242", false}, {"4242\n\n", false}, {"999\n", true}, {"42420\n", true}, {" 4242\n", true}} {
		r := newIdleRig(t)
		r.write(".swarm/closing/review-a.pid", c.text)
		if err := r.review("review-a-done"); err != nil {
			t.Fatal(err)
		}
		if r.pidFile("review-a") != c.kept {
			t.Errorf("pid file %q: kept %v, want %v", c.text, !c.kept, c.kept)
		}
	}
	r := newIdleRig(t)
	if err := os.Remove(filepath.Join(r.proj, ".swarm", "closing", "review-a.pid")); err != nil {
		t.Fatal(err)
	}
	if err := r.review("review-a-done"); err != nil {
		t.Fatal(err)
	}
	r.eventsAre("close-when-idle review-a closed (pane w:r)")
}
