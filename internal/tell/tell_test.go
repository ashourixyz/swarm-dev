package tell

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
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// tellList is herdr's agent list with b1 in this project's pane w:1 and x1 in another project's w:9.
const tellList = `{"result":{"agents":[{"name":"b1","pane_id":"w:1","agent_status":"idle"},` +
	`{"name":"x1","pane_id":"w:9","agent_status":"working"},{"name":"conduct-e","pane_id":"w:2","agent_status":"idle"}]}}`

// tellFake is a project in a temp dir and a record of what the tell ran through its Deps.
type tellFake struct {
	root, file string
	list       string
	listErr    error
	bounds     []time.Duration
	state      string
	outage     bool
	clear      int
	review     string
	unqueue    int
	claim      int
	sent       []Delivery
	queued     []Queued
	noted      bool
	gone       bool
	handed     [][3]string // what HandNote was given: the name, the file and why
	handErr    error
	born       int64
	gated      bool
}

// tellSetup makes the project: b1 and conduct-e's tab records, an idle b1, and a findings file.
func tellSetup(t *testing.T) *tellFake {
	t.Helper()
	f := &tellFake{root: t.TempDir(), list: tellList, state: "idle", born: 5}
	for _, d := range []string{"state", "board/stories", ".swarm/tells"} {
		tellMust(t, os.MkdirAll(filepath.Join(f.root, d), 0o755))
	}
	tellMust(t, os.WriteFile(filepath.Join(f.root, "state", "b1"), []byte("w:1 b1\nw:2 conduct-e\n"), 0o644))
	f.file = filepath.Join(f.root, "f.md")
	tellMust(t, os.WriteFile(f.file, []byte("\n  \n- fix the test\nmore\n"), 0o644))
	return f
}

// deps is the Deps over f, each func recording its call.
func (f *tellFake) deps() Deps {
	return Deps{
		Store: store.Files{}, Queue: tells.Dir{Store: store.Files{}, Path: filepath.Join(f.root, ".swarm/tells")},
		State: filepath.Join(f.root, "state"), AgentsLog: filepath.Join(f.root, "agents.tsv"),
		Board: filepath.Join(f.root, "board"), Pid: 42,
		Agents: func(b time.Duration) ([]byte, error) {
			f.bounds = append(f.bounds, b)
			return []byte(f.list), f.listErr
		},
		Now:           func() int64 { return f.born },
		ReadState:     func(name, pane string, list []byte) string { return f.state },
		OutageStopped: func(string) bool { return f.outage },
		PaneClear:     func(string) (int, string) { return f.clear, "its pane shows a prompt" },
		ReviewPane:    func([]byte) string { return f.review },
		Enqueue: func(q Queued) Result {
			f.queued = append(f.queued, q)
			return outcome("queued: " + q.Name + " (busy)")
		},
		Replaced: func(name, kind string) Result { return outcome("replaced: " + name + "'s " + kind) },
		Unqueue:  func(string, string, int64) int { return f.unqueue },
		Claim:    func(string, string, string) int { return f.claim },
		NoteGone: func(string, string) bool { return f.gone },
		Note: func(name, file, pane string) Result {
			f.noted = true
			return Result{Line: "noted " + name}
		},
		HandNote: func(name, file, why string) (string, error) {
			f.handed = append(f.handed, [3]string{name, file, why})
			return "/to-lead.md", f.handErr
		},
		Gates: func(slug, name, file string) (string, *Result) {
			f.gated = true
			return "2", nil
		},
		RoundFields: func(r string) []string { return []string{"round=" + r, "verdict=findings"} },
		Deliver: func(d Delivery) Result {
			f.sent = append(f.sent, d)
			return Result{}
		},
	}
}

// tell runs a tell of kind to slug through f.
func (f *tellFake) tell(slug, kind string) Result {
	return Tell(f.deps(), Request{Slug: slug, Kind: kind, File: f.file})
}

// Each state tell_state can read, and how tell_agent ended on it in cmd/swarm's TestMovedTellByStateAndPane
// and TestMovedTellQueuedTellEnds: sent, queued, or refused with its state= field and die text. A refusal that lost
// its state= field, or a state read as another, goes red here.
func TestTellByState(t *testing.T) {
	look := " (herdr agent read b1) before telling it"
	for _, c := range []struct {
		state, die, field string
		clear             int
		sent, queued      bool
	}{
		{state: "idle", sent: true},
		{state: "herdr:idle", sent: true},
		{state: "herdr:done", sent: true},
		{state: "busy", queued: true},
		{state: "herdr:working", queued: true},
		{state: "waiting: dialog open", clear: 1, field: "state=waiting:dialog open",
			die: "b1 is waiting on dialog open, and its pane shows a prompt; answer it (herdr agent read b1), then tell it"},
		{state: "waiting", clear: 1, field: "state=waiting:a prompt",
			die: "b1 is waiting on a prompt, and its pane shows a prompt; answer it (herdr agent read b1), then tell it"},
		{state: "herdr:blocked", clear: 1, field: "state=herdr:blocked",
			die: "b1 is waiting on a prompt, and its pane shows a prompt; answer it (herdr agent read b1), then tell it"},
		{state: "herdr:blocked", sent: true},
		{state: "waiting: x", sent: true},
		{state: "gone", field: "state=gone", die: "could not reach b1: its Claude session has ended (gone); this refusal is final, " +
			"so do not tell it again: its pane w:1 is still open: read it (herdr agent read b1) and close it; after that, " + goneWhereOther},
		{state: "unknown", field: "state=unknown", die: "b1: Claude Code gives no state for its session (unknown); look at it" + look},
		{state: "herdr:unknown", field: "state=herdr:unknown", die: "b1: herdr gives no state for it (unknown); look at it" + look},
		{state: "herdr:half asleep", field: "state=herdr:half asleep", die: "could not reach b1 (status 'half asleep'): is its pane still open?"},
	} {
		f := tellSetup(t)
		f.state, f.clear = c.state, c.clear
		got := f.tell("b1", KindNudge)
		name := c.state + "/" + c.die
		tellEq(t, c.die, got.Die, name)
		if c.field != "" {
			tellEq(t, []string{c.field}, got.Fields, name)
		}
		tellEq(t, c.sent, len(f.sent) == 1, name+": sent")
		tellEq(t, c.queued, len(f.queued) == 1, name+": queued")
		if c.sent {
			tellEq(t, "told b1", got.Line, name)
		}
	}
}

// A busy agent's resume goes now when its pane shows a turn ended on a network error while the network
// answers (outage_stopped); a nudge to it, or a resume with no outage, is queued.
func TestTellResumeAfterOutage(t *testing.T) {
	for _, c := range []struct {
		kind   string
		outage bool
		sent   bool
	}{{KindResume, true, true}, {KindResume, false, false}, {KindNudge, true, false}} {
		f := tellSetup(t)
		f.state, f.outage = "busy", c.outage
		f.tell("b1", c.kind)
		tellEq(t, c.sent, len(f.sent) == 1, "%s outage=%v", c.kind, c.outage)
	}
}

// A queued tell carries the pane and sender, when it read the state, and the file.
func TestTellQueuedEntry(t *testing.T) {
	f := tellSetup(t)
	f.state = "busy"
	tellEq(t, Result{Line: "queued: b1 (busy)", Outcome: true}, f.tell("b1", KindFindings))
	tellEq(t, []Queued{{Slug: "b1", Name: "b1", Kind: KindFindings, File: f.file, PaneFrom: "w:1 conductor", Born: 5}}, f.queued)
}

// The refusals before the state is read keep no state= field.
func TestTellRefusalsBeforeState(t *testing.T) {
	f := tellSetup(t)
	tellEq(t, die("tell: the kind must be findings, nudge or resume, not 'poke' (or note, to a conductor) (swarm.sh tell <slug> <kind> <file>)"), f.tell("b1", "poke"))
	f.file = filepath.Join(f.root, "none.md")
	tellEq(t, die("no such file '"+f.file+"'"), f.tell("b1", KindNudge))
	f = tellSetup(t)
	tellEq(t, die("b1: a note goes only to a conductor (conduct-<epic>); tell a builder findings, nudge or resume"), f.tell("b1", KindNote))
	for _, list := range []string{"", "nope", `{"result":{"agents":[]}}`} {
		f.list = list
		tellEq(t, die("tell: b1 was not told: herdr could not list its agents; tell it again"), f.tell("b1", KindNudge), list)
		tellEq(t, die("tell: conduct-e was not told: herdr could not list its agents; tell it again"), f.tell("conduct-e", KindNote), list)
	}
	f.list, f.listErr = tellList, errors.New("exit 1")
	tellEq(t, die("tell: b1 was not told: herdr could not list its agents; tell it again"), f.tell("b1", KindNudge), "a failed read, whatever it printed")
	tellEq(t, 0, len(f.sent))
	f = tellSetup(t)
	f.file = filepath.Join(f.root, "none.md")
	tellEq(t, die("no such file '"+f.file+"'"), f.tell("conduct-e-done", KindNote))
	tellEq(t, 0, len(f.handed), "notes handed to the lead")
}

// An agent of another project is never told, and the tell reads no state for it.
func TestTellAnotherProjectsAgent(t *testing.T) {
	f := tellSetup(t)
	got := f.tell("x1", KindNudge)
	tellEq(t, die("x1: the agent holding this name is not one this project started; it is never told from here"), got)
	tellEq(t, 0, len(f.sent))
}

// herdr's list is read once, at the bound the caller gives, else TELL_LIST_WAIT.
func TestTellListBound(t *testing.T) {
	f := tellSetup(t)
	f.tell("b1", KindNudge)
	tellEq(t, []time.Duration{ListWait}, f.bounds)
	tellEq(t, 30*time.Second, ListWait)
	f.bounds = nil
	d := f.deps()
	d.Bound = time.Second
	Tell(d, Request{Slug: "b1", Kind: KindNudge, File: f.file})
	tellEq(t, []time.Duration{time.Second}, f.bounds)
}

// A delivery from the queue goes only to the pane it was queued for.
func TestTellQueuedToMovedPane(t *testing.T) {
	f := tellSetup(t)
	got := Tell(f.deps(), Request{Slug: "b1", Kind: KindFindings, File: f.file, Queued: "w:5 conductor tok"})
	tellEq(t, die("b1: its queued findings tell was for pane w:5, and b1 is in w:1 now; it is not sent to another pane"), got)
	tellEq(t, 0, len(f.sent))
	got = Tell(f.deps(), Request{Slug: "b1", Kind: KindFindings, File: f.file, Queued: "w:1 review tok"})
	tellEq(t, "told b1", got.Line)
	tellMustLen(t, 1, len(f.sent))
	tellEq(t, "w:1", f.sent[0].QPane)
	tellEq(t, true, strings.HasPrefix(string(f.sent[0].Msg), "From the review agent:\n\n"), "the queued sender is kept")
}

// tellUnqueue is tell_unqueue over one queue: a tell that read the state before the last one sent is
// the older (2), else it records its born.
type tellUnqueue struct{ sent int64 }

func (u *tellUnqueue) unqueue(_, _ string, born int64) int {
	if u.sent > born {
		return CodeOlder
	}
	u.sent = born
	return CodeGo
}

// Of two direct tells of a kind, the one that read the state first and comes to the queue second is
// replaced; the newer is sent.
func TestTellOlderDirectReplaced(t *testing.T) {
	f := tellSetup(t)
	u := &tellUnqueue{}
	d := f.deps()
	d.Unqueue = u.unqueue
	f.born = 9
	tellEq(t, "told b1", Tell(d, Request{Slug: "b1", Kind: KindNudge, File: f.file}).Line)
	f.born = 4
	tellEq(t, outcome("replaced: b1's nudge"), Tell(d, Request{Slug: "b1", Kind: KindNudge, File: f.file}))
	tellEq(t, 1, len(f.sent))
}

// A tell's born is read before its agent's state: a newer tell sent while the older reads the state wins,
// and the older is replaced. With born read after the state, the older would pass for the newer and be
// sent after it, and this goes red.
func TestTellBornBeforeTheState(t *testing.T) {
	f := tellSetup(t)
	u := &tellUnqueue{}
	d := f.deps()
	d.Unqueue = u.unqueue
	d.Now = func() int64 { f.born++; return f.born }
	r := Request{Slug: "b1", Kind: KindNudge, File: f.file}
	newer := d
	d.ReadState = func(string, string, []byte) string {
		tellEq(t, "told b1", Tell(newer, r).Line, "the newer tell, sent while the older reads the state")
		return "idle"
	}
	tellEq(t, outcome("replaced: b1's nudge"), Tell(d, r), "the older tell")
	tellEq(t, 1, len(f.sent), "tells sent")
}

// Unqueue's four codes: sent with the .direct.<pid> mark removed at the end; a lock not taken; the
// older, replaced; one on its way, queued behind it.
func TestTellUnqueueCodes(t *testing.T) {
	f := tellSetup(t)
	mark := filepath.Join(f.root, ".swarm/tells/b1.nudge.direct.42")
	d := f.deps()
	d.Deliver = func(Delivery) Result {
		_, err := os.Stat(mark)
		tellEq(t, nil, err, "the mark stays while it is sent")
		return Result{}
	}
	d.Unqueue = func(string, string, int64) int { return CodeGo }
	tellMust(t, os.WriteFile(mark, nil, 0o644))
	tellEq(t, "told b1", Tell(d, Request{Slug: "b1", Kind: KindNudge, File: f.file}).Line)
	_, err := os.Stat(mark)
	tellEq(t, true, os.IsNotExist(err), "the mark is removed")

	f.unqueue = CodeLock
	tellEq(t, die("tell: b1 was not told: its queue's lock ("+filepath.Join(f.root, ".swarm/tells")+
		"/b1.lock) could not be taken, so a nudge tell queued earlier could not be replaced; tell it again"), f.tell("b1", KindNudge))
	f.unqueue = CodeOnItsWay
	tellEq(t, outcome("queued: b1 (busy)"), f.tell("b1", KindNudge))
	tellEq(t, "w:1 conductor", f.queued[0].PaneFrom)
	tellEq(t, 0, len(f.sent))
}

// Claim's codes for a delivery from the queue, with their queued: and replaced: outcomes.
func TestTellClaimCodes(t *testing.T) {
	f := tellSetup(t)
	req := Request{Slug: "b1", Kind: KindNudge, File: f.file, Queued: "w:1 conductor 7.1"}
	f.claim = CodeOnItsWay
	tellEq(t, outcome("queued: b1 (a nudge tell is already on its way to it); sent at the next look"), Tell(f.deps(), req))
	f.claim = CodeLock
	tellEq(t, outcome("replaced: b1's queued nudge tell, by a newer one; not sent"), Tell(f.deps(), req))
	tellMust(t, os.WriteFile(filepath.Join(f.root, ".swarm/tells/b1.nudge.sending.7.1"), nil, 0o644))
	tellEq(t, outcome("queued: b1 (its queue's lock is held); sent at the next look"), Tell(f.deps(), req))
	tellEq(t, 0, len(f.sent))
	f.claim = CodeGo
	tellEq(t, "told b1", Tell(f.deps(), req).Line)
}

// The header says who the tell is from: the review agent from review-<slug>'s pane by ReviewPane, and
// the conductor from a pane named review-x whose agents.tsv role is a builder's (ReviewPane gives
// nothing for it), from no pane, or with no list.
func TestTellFrom(t *testing.T) {
	for _, c := range []struct {
		name, pane, review, list, want string
	}{
		{"review pane", "w:3", "b1", tellList, "From the review agent:\n\n"},
		{"review-x pane of a builder", "w:3", "", tellList, "From the conductor:\n\n"},
		{"another slug's review pane", "w:3", "b2", tellList, "From the conductor:\n\n"},
		{"no pane id", "", "b1", tellList, "From the conductor:\n\n"},
	} {
		f := tellSetup(t)
		f.review = c.review
		d := f.deps()
		d.PaneID = c.pane
		Tell(d, Request{Slug: "b1", Kind: KindFindings, File: f.file})
		tellMustLen(t, 1, len(f.sent), c.name)
		tellEq(t, c.want+"\n  \n- fix the test\nmore\n", string(f.sent[0].Msg), c.name)
		tellEq(t, "- fix the test", f.sent[0].Line, c.name)
	}
	f := tellSetup(t)
	f.review = "b1"
	d := f.deps()
	d.PaneID = "w:3"
	d.Agents = func(time.Duration) ([]byte, error) { return nil, errors.New("down") }
	tellEq(t, FromConductor, From(d, "b1"), "no list")
}

// A findings tell runs the gates and logs the round; a gate's stop ends it; another kind runs none.
func TestTellFindingsGates(t *testing.T) {
	f := tellSetup(t)
	got := f.tell("b1", KindFindings)
	tellEq(t, Result{Line: "told b1", Fields: []string{"round=2", "verdict=findings"}}, got)
	f = tellSetup(t)
	f.tell("b1", KindNudge)
	tellEq(t, false, f.gated)
	f.sent = nil
	d := f.deps()
	stop := die("tell: b1 was not told: stepped up")
	d.Gates = func(string, string, string) (string, *Result) { return "", &stop }
	tellEq(t, stop, Tell(d, Request{Slug: "b1", Kind: KindFindings, File: f.file}))
	tellEq(t, 0, len(f.sent))
}

// With goal on, a findings tell reads since before it delivers, and the goal goes after; a failed
// delivery runs no goal.
func TestTellGoal(t *testing.T) {
	f := tellSetup(t)
	var order []string
	d := f.deps()
	d.GoalOn = true
	d.Since = func() string { order = append(order, "since"); return "1.5" }
	d.Deliver = func(Delivery) Result { order = append(order, "deliver"); return Result{} }
	d.Goal = func(slug, since string, dl Delivery, from, round string) Result {
		order = append(order, "goal "+since+" "+from+" "+round)
		return Result{}
	}
	tellEq(t, "told b1", Tell(d, Request{Slug: "b1", Kind: KindFindings, File: f.file}).Line)
	tellEq(t, []string{"since", "deliver", "goal 1.5 conductor 2"}, order)
	order = nil
	d.Deliver = func(Delivery) Result { order = append(order, "deliver"); return die("not sent") }
	tellEq(t, die("not sent"), Tell(d, Request{Slug: "b1", Kind: KindFindings, File: f.file}))
	tellEq(t, false, slices.Contains(order, "goal 1.5 conductor 2"))
}

// A note goes to a live conductor through Note, or is refused as gone.
func TestTellNote(t *testing.T) {
	f := tellSetup(t)
	tellEq(t, Result{Line: "noted conduct-e"}, f.tell("conduct-e", KindNote))
	f.gone, f.noted = true, false
	got := f.tell("conduct-e", KindNote)
	tellEq(t, false, f.noted)
	tellEq(t, []string{"state=gone"}, got.Fields)
	tellEq(t, true, strings.Contains(got.Die, "could not reach conduct-e: its Claude session has ended (gone); "))
}

// A note to a conductor that has retired, that no agent is, or whose session ended goes to the lead with
// why, and the refusal names the lead's file, or, when it could not be written, the error and who has the
// text. A nudge to such a name hands nothing over, nor does a note to a live conductor or to another
// project's. Without one of the hand-offs, its row goes red.
func TestTellNoteToLead(t *testing.T) {
	for _, c := range []struct {
		name, why string
		gone      bool
	}{
		{"conduct-e-done", whyRetired, false}, {"conduct-e-done2", whyRetired, false},
		{"conduct-z", whyNoAgent, false}, {"conduct-e", whyEnded, true},
	} {
		f := tellSetup(t)
		f.gone = c.gone
		got := f.tell(c.name, KindNote)
		tellEq(t, [][3]string{{c.name, f.file, c.why}}, f.handed, c.name)
		tellEq(t, false, f.noted, c.name)
		tellEq(t, true, strings.Contains(got.Die, c.why), got.Die)
		tellEq(t, true, strings.HasSuffix(got.Die, "; the lead has the note's text, in /to-lead.md, so do not send it again"), got.Die)

		f.handErr = errors.New("disk full")
		got = f.tell(c.name, KindNote)
		tellEq(t, true, strings.HasSuffix(got.Die, "; the note could not be handed to the lead (disk full), so only you have its text, in "+f.file), got.Die)
	}

	f := tellSetup(t)
	f.list = strings.Replace(tellList, `"name":"x1"`, `"name":"conduct-x"`, 1)
	tellEq(t, die("conduct-x: the agent holding this name is not one this project started; it is never told from here"), f.tell("conduct-x", KindNote))
	f.tell("conduct-z", KindNudge)
	f.tell("conduct-e", KindNote)
	tellEq(t, 0, len(f.handed), "notes handed to the lead")
}

// tellEq fails the test, going on, when got is not want.
func tellEq(t *testing.T, want, got any, msg ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%v: got %#v, want %#v", msg, got, want)
	}
}

// tellMust stops the test on a setup error.
func tellMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// tellMustLen stops the test when n is not want, as the reads after it would index past the end.
func tellMustLen(t *testing.T, want, n int, msg ...any) {
	t.Helper()
	if n != want {
		t.Fatalf("%v: %d, want %d", msg, n, want)
	}
}
