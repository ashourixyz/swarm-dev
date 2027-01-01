package outsidecheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/notify"
)

// The lead the tests check, and the watcher's pid.
const (
	leadTestSession = "sess-a"
	leadTestPid     = 101
	leadTestWatcher = 303
	leadTestPane    = "w1:p1"
	leadTestStart   = "Thu Dec 31 13:49:49 2026"
)

var leadTestNow = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// leadTestStore is the real store, whose running pids are the test's.
type leadTestStore struct {
	store.Files
	alive map[int]bool
}

func (s leadTestStore) Alive(pid int) bool { return s.alive[pid] }

// leadRig is one project with a stopped clock. Its lead is alive, its watcher polled just now, herdr
// lists the lead alone and nothing waits, until a test says otherwise.
type leadRig struct {
	t     *testing.T
	dir   string
	now   time.Time
	alive map[int]bool

	ps     string
	psErr  error
	agents string
	agErr  error
	waits  []notify.Item
	wErr   error
	asked  int // the calls of Agents and Waits
}

func newLeadRig(t *testing.T) *leadRig {
	r := &leadRig{t: t, dir: t.TempDir(), now: leadTestNow, alive: map[int]bool{leadTestPid: true},
		ps: leadTestPs(leadTestPid, leadTestStart), agents: leadTestList(leadTestPane, leadTestSession)}
	r.leads(leadTestPid, leadTestStart)
	r.seen(0)
	return r
}

func leadTestPs(pid int, start string) string {
	return fmt.Sprintf("    1 Thu Dec 31 09:00:00 2026\n%5d %s\n", pid, start)
}

// leadTestList is herdr's list of one agent.
func leadTestList(pane, session string) string {
	return fmt.Sprintf(`{"result":{"agents":[{"pane_id":%q,"agent_session":{"value":%q}}]}}`, pane, session)
}

func (r *leadRig) write(path, text string) {
	r.t.Helper()
	full := filepath.Join(r.dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// leads writes the lead file's one row.
func (r *leadRig) leads(pid int, start string) {
	r.t.Helper()
	r.write(".swarm/lead/leads.tsv", fmt.Sprintf("claim\t%s\t%d\t%s\t2026-12-31T13:50:00Z\n", leadTestSession, pid, start))
}

// seen writes the watch's last poll, ago before the clock's start.
func (r *leadRig) seen(ago time.Duration) {
	r.t.Helper()
	r.write(".swarm/lead/seen", "")
	at := leadTestNow.Add(-ago)
	if err := os.Chtimes(r.dir+leadSeenFile, at, at); err != nil {
		r.t.Fatal(err)
	}
}

// event is an events.tsv line, ago before the clock's start.
func leadTestEvent(ago time.Duration, command, target, pane string) string {
	return leadTestNow.Add(-ago).Format(time.RFC3339) + "\t" + command + "\t" + target + "\t" + pane + "\tok\n"
}

// die ends the lead's process.
func (r *leadRig) die() { r.ps, r.alive = leadTestPs(7, leadTestStart), map[int]bool{} }

// live brings it back, with a poll just now.
func (r *leadRig) live() {
	r.seen(leadTestNow.Sub(r.now))
	r.ps, r.alive = leadTestPs(leadTestPid, leadTestStart), map[int]bool{leadTestPid: true}
}

func (r *leadRig) deps() LeadDeps {
	return LeadDeps{
		File: notify.File{Store: leadTestStore{alive: r.alive}, Project: r.dir, Now: func() time.Time { return r.now },
			Sleep: func(d time.Duration) { r.now = r.now.Add(d) }},
		State:   r.dir + "/.swarm/state",
		Ps:      func() (string, error) { return r.ps, r.psErr },
		Command: func(int) (string, error) { return "bash /plugin/bin/swarm.sh wait --lead", nil },
		Agents:  func() ([]byte, error) { r.asked++; return []byte(r.agents), r.agErr },
		Waits:   func() ([]notify.Item, error) { r.asked++; return r.waits, r.wErr },
	}
}

// run is a run that ends with no error.
func (r *leadRig) run() LeadReport {
	r.t.Helper()
	rep, err := Lead(r.deps())
	if err != nil {
		r.t.Fatalf("Lead: %v", err)
	}
	return rep
}

// goneTwice is the second run of a lead that is gone.
func (r *leadRig) goneTwice() LeadReport {
	r.t.Helper()
	r.die()
	if rep := r.run(); rep.State != LeadGone || !rep.Hold {
		r.t.Fatalf("the first run of a gone lead = %+v, want gone and a hold", rep)
	}
	r.now = r.now.Add(5 * time.Minute)
	return r.run()
}

func leadTestPR(n int) notify.Item {
	return notify.Item{Kind: next.WaitMerge, Slug: fmt.Sprintf("story-%d", n), Link: fmt.Sprintf("https://github.com/o/r/pull/%d", n)}
}

// If a failed ps read as a dead lead, a busy machine would tell the user that a working lead has ended; if
// a pid given to another process read as the lead, or the quiet limit moved, a stopped one would go unseen:
// this goes red.
func TestLeadState(t *testing.T) {
	failed := errors.New("ps cut at 5 s")
	for _, c := range []struct {
		name  string
		set   func(*leadRig)
		want  LeadState
		err   error
		kinds []next.WaitKind
	}{
		{"alive with a watcher", func(r *leadRig) {
			r.seen(20 * time.Minute)
			r.write(".swarm/lead/pid", fmt.Sprint(leadTestWatcher))
			r.alive[leadTestWatcher] = true
		}, LeadAlive, nil, []next.WaitKind{notify.LeadGone, notify.LeadQuiet}},
		{"quiet for 14 minutes", func(r *leadRig) { r.seen(14 * time.Minute) }, LeadAlive, nil, []next.WaitKind{notify.LeadGone, notify.LeadQuiet}},
		{"quiet for 15 minutes", func(r *leadRig) { r.seen(15 * time.Minute) }, LeadQuiet, nil, []next.WaitKind{notify.LeadGone}},
		{"it never ran wait --lead", func(r *leadRig) { _ = os.Remove(r.dir + leadSeenFile) }, LeadAlive, nil, []next.WaitKind{notify.LeadGone, notify.LeadQuiet}},
		{"a dead pid", (*leadRig).die, LeadGone, nil, nil},
		{"a live pid at another start", func(r *leadRig) { r.ps = leadTestPs(leadTestPid, "Thu Dec 31 13:49:50 2026") }, LeadGone, nil, nil},
		{"a live pid with no start recorded", func(r *leadRig) { r.leads(leadTestPid, "-") }, LeadAlive, nil, []next.WaitKind{notify.LeadQuiet}},
		{"a live pid ps gives no start", func(r *leadRig) { r.ps = "  101 \n" }, LeadAlive, nil, []next.WaitKind{notify.LeadQuiet}},
		{"a pid of 0", func(r *leadRig) { r.leads(0, "-") }, LeadUnknown, nil, nil},
		{"no lead file", func(r *leadRig) { _ = os.Remove(r.dir + "/.swarm/lead/leads.tsv") }, LeadUnknown, nil, nil},
		{"a ps that fails", func(r *leadRig) { r.ps, r.psErr = "", failed }, LeadAlive, failed, []next.WaitKind{notify.LeadQuiet}},
		{"a ps that fails over a dead pid, long quiet", func(r *leadRig) {
			r.die()
			r.seen(time.Hour)
			r.psErr = failed
		}, LeadAlive, failed, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newLeadRig(t)
			c.set(r)
			rep, err := Lead(r.deps())
			if rep.State != c.want || !errors.Is(err, c.err) || !slices.Equal(rep.Kinds, c.kinds) {
				t.Errorf("Lead = %+v, %v; want state %d, kinds %q and error %v", rep, err, c.want, c.kinds, c.err)
			}
		})
	}
}

// If the texts of two starts were compared, a job with no LANG would call every lead a terminal started
// gone: this goes red.
func TestLeadStartFromAnotherLocale(t *testing.T) {
	r := newLeadRig(t)
	r.leads(leadTestPid, "Thu 31 Dec 13:49:49 2026")
	if rep := r.run(); rep.State != LeadAlive {
		t.Errorf("a row of `Thu 31 Dec` beside a ps of `Thu Dec 31` = %+v, want alive", rep)
	}
}

// If a lead that polls cost a herdr call or a read of the board, every project would pay for both each 5
// minutes: this goes red.
func TestLeadThatPollsAsksNothing(t *testing.T) {
	r := newLeadRig(t)
	r.run()
	if _, err := os.Stat(r.dir + "/.swarm/notified.tsv"); r.asked != 0 || err == nil {
		t.Errorf("%d reads of herdr and the list, and notified.tsv's stat gives %v; want no read and no file", r.asked, err)
	}
}

// If the first run gave the item, one bad read would notify; if the row outlived a lead that is back, its next
// stop would skip the hold: this goes red.
func TestLeadGoneOnTwoRuns(t *testing.T) {
	r := newLeadRig(t)
	r.waits = []notify.Item{leadTestPR(1)}
	r.die()
	first := r.run()
	if first.State != LeadGone || !first.Hold || len(first.Items) != 0 {
		t.Fatalf("the first run = %+v, want gone, a hold and no item", first)
	}
	r.now = leadTestNow.Add(5 * time.Minute)
	want := notify.Item{Kind: notify.LeadGone, Slug: leadTestSession, Link: "101", Since: leadTestNow}
	for range 2 { // the item is the same in each run of one stop, so it notifies once
		rep := r.run()
		if rep.Hold || len(rep.Items) != 1 || rep.Items[0].Kind != want.Kind || rep.Items[0].Slug != want.Slug ||
			rep.Items[0].Link != want.Link || !rep.Items[0].Since.Equal(want.Since) {
			t.Fatalf("a later run = %+v, want the one item %+v and no hold", rep, want)
		}
		r.now = r.now.Add(5 * time.Minute)
	}
	r.psErr = errors.New("ps cut at 5 s") // it proves nothing, so the stop goes on
	_, _ = Lead(r.deps())
	r.psErr = nil
	if rep := r.run(); rep.Hold {
		t.Errorf("after a ps that failed = %+v, want no new hold", rep)
	}
	r.live()
	if rep := r.run(); rep.State != LeadAlive || len(rep.Items) != 0 {
		t.Fatalf("a run with the lead back = %+v, want alive and no item", rep)
	}
	r.die()
	if rep := r.run(); !rep.Hold || len(rep.Items) != 0 {
		t.Errorf("the first run of the next stop = %+v, want a hold and no item", rep)
	}
}

// If a stop notified with nobody at work and nothing to do, closing a finished project would; if a list
// that could not be read counted as empty, a real stop would stay silent: this goes red.
func TestLeadStopThatMatters(t *testing.T) {
	const builder = "w2:p4"
	pane := func(r *leadRig) { r.write(".swarm/state/story-a", builder+" story-a\n") }
	for _, c := range []struct {
		name string
		set  func(*leadRig)
		want int
	}{
		{"no agent and nothing waits", func(*leadRig) {}, 0},
		{"no herdr server", func(r *leadRig) { pane(r); r.agErr = fmt.Errorf("exit 1: %w", ErrNoHerdr) }, 0},
		{"the project's pane holds no agent", pane, 0},
		{"an agent of another project", func(r *leadRig) { r.agents = leadTestList(builder, "sess-b") }, 0},
		{"the lead itself, still listed in a pane of the project", func(r *leadRig) { pane(r); r.agents = leadTestList(builder, leadTestSession) }, 0},
		{"a blocked story alone", func(r *leadRig) { r.waits = []notify.Item{{Kind: next.WaitBlocked, Slug: "story-b"}} }, 0},
		{"an agent", func(r *leadRig) { pane(r); r.agents = leadTestList(builder, "sess-b") }, 1},
		{"a herdr list that timed out", func(r *leadRig) { r.agErr = context.DeadlineExceeded }, 1},
		{"a herdr list of no known form", func(r *leadRig) { r.agents = `{"result":{}}` }, 1},
		{"a PR that waits", func(r *leadRig) { r.waits = []notify.Item{leadTestPR(1)} }, 1},
		{"a PR already notified", func(r *leadRig) {
			r.waits = []notify.Item{leadTestPR(1)}
			d := notify.Deps{File: r.deps().File, Post: func(string, string) error { return nil }}
			if got, err := notify.Send(d, r.waits, notify.Read{}); err != nil || got[next.WaitMerge] != 1 {
				r.t.Fatalf("Send = %v, %v; want the PR posted", got, err)
			}
		}, 1},
		{"a board that could not be read", func(r *leadRig) { r.wErr = errors.New("EACCES") }, 1},
		{"merge rows that could not be read", func(r *leadRig) { r.waits = []notify.Item{{Kind: next.WaitMergeUnread, Slug: "story-c"}} }, 1},
	} {
		check := func(t *testing.T, rep LeadReport, state LeadState, kind next.WaitKind) {
			t.Helper()
			if rep.State != state || len(rep.Items) != c.want || slices.Contains(rep.Kinds, kind) != (c.want == 1) {
				t.Errorf("Lead = %+v, want state %d, %d items and %q read only with one", rep, state, c.want, kind)
			}
		}
		t.Run("gone: "+c.name, func(t *testing.T) {
			r := newLeadRig(t)
			c.set(r)
			check(t, r.goneTwice(), LeadGone, notify.LeadGone)
		})
		t.Run("quiet: "+c.name, func(t *testing.T) {
			r := newLeadRig(t)
			r.seen(20 * time.Minute)
			r.write(".swarm/events.tsv", leadTestEvent(time.Hour, "lead", leadTestSession, leadTestPane)) // with no list, the pane comes from here
			c.set(r)
			check(t, r.run(), LeadQuiet, notify.LeadQuiet)
		})
	}
}

// If the last poll alone decided, a lead in a long turn of work would read as quiet; if one whose events
// cannot be found did, the user would hear of a stop nobody saw: this goes red.
func TestLeadPaneFromTheLog(t *testing.T) {
	took := leadTestEvent(time.Hour, "lead", leadTestSession, leadTestPane)
	for _, c := range []struct {
		name   string
		events string
		want   LeadState
		known  bool
	}{
		{"its newest event is 2 minutes old", took + leadTestEvent(2*time.Minute, "merge", "story-a", leadTestPane), LeadAlive, true},
		{"another pane's is", took + leadTestEvent(2*time.Minute, "merge", "story-a", "w9:p9"), LeadQuiet, false},
		{"no pane is known", leadTestEvent(time.Hour, "lead", "sess-b", leadTestPane), LeadAlive, false},
		{"its newest lead line has no pane", took + leadTestEvent(50*time.Minute, "lead", leadTestSession, "-"), LeadAlive, false},
		{"no events.tsv", "", LeadAlive, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newLeadRig(t)
			r.seen(20 * time.Minute)
			r.agErr = ErrNoHerdr
			if c.events != "" {
				r.write(".swarm/events.tsv", c.events)
			}
			rep := r.run()
			if rep.State != c.want || len(rep.Items) != 0 || slices.Contains(rep.Kinds, notify.LeadQuiet) != c.known {
				t.Errorf("Lead = %+v, want state %d, no item and the quiet kind read: %v", rep, c.want, c.known)
			}
		})
	}
}

// If since came from the last 15 minutes alone, it would jump back to the last poll once the lead's last
// event is older, and one stop would notify twice: this goes red.
func TestLeadQuietSinceHolds(t *testing.T) {
	r := newLeadRig(t)
	r.seen(30 * time.Minute)
	r.write(".swarm/events.tsv", leadTestEvent(15*time.Minute, "merge", "story-a", leadTestPane))
	r.waits = []notify.Item{leadTestPR(1)}
	want := leadTestNow.Add(-15 * time.Minute)
	for range 3 {
		rep := r.run()
		if len(rep.Items) != 1 || rep.Items[0].Kind != notify.LeadQuiet || !rep.Items[0].Since.Equal(want) {
			t.Fatalf("at %s: Lead = %+v, want one quiet item since %s", r.now.Sub(leadTestNow), rep, want)
		}
		r.now = r.now.Add(5 * time.Minute)
	}
}
