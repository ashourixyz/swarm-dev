package tellhandoff

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
)

// handoffRecorded is what testdata/record.sh recorded from bash's tell_undelivered.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/tellhandoff/testdata/record.sh
const handoffRecorded = "testdata/undelivered.tsv"

// handoffRootMark stands for the temp root in the recorded lines.
const handoffRootMark = "<ROOT>"

// handoffNow is the time record.sh's date stub gives.
var handoffNow = time.Date(2026, 12, 18, 9, 8, 7, 0, time.UTC)

// handoffFixture is a project in a temp dir with a tell queue under queueDir, a lock made with
// mkdir as note_lock makes it, and the queued order and live checks a test sets.
type handoffFixture struct {
	t      *testing.T
	root   string
	queued map[string][]string
	live   map[string]bool
	locked []string
	deps   Deps
}

func newHandoffFixture(t *testing.T, queueDir string) *handoffFixture {
	t.Helper()
	root := t.TempDir()
	queue := filepath.Join(root, queueDir)
	for _, dir := range []string{queue, filepath.Join(root, ".swarm")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	st := store.Files{}
	fx := &handoffFixture{t: t, root: root, queued: map[string][]string{}, live: map[string]bool{}}
	fx.deps = Deps{
		Store:  st,
		Mover:  st,
		Events: events.New(st, root, root, io.Discard),
		Now:    func() time.Time { return handoffNow },
		Queue:  queue,
		Lock: func(base string) error {
			fx.locked = append(fx.locked, filepath.Base(base))
			return st.MakeDir(base + lockSuffix)
		},
		Queued:    func(name string) []string { return fx.queued[name] },
		CheckLive: func(name string) bool { return fx.live[name] },
	}
	return fx
}

// path is name's path in the queue.
func (fx *handoffFixture) path(name string) string {
	return fx.deps.Queue + "/" + name
}

// write puts data at name in the queue, dated then.
func (fx *handoffFixture) write(name, data string, then time.Time) string {
	fx.t.Helper()
	p := fx.path(name)
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		fx.t.Fatal(err)
	}
	if err := os.Chtimes(p, then, then); err != nil {
		fx.t.Fatal(err)
	}
	return p
}

// read is what name in the queue holds, or "<gone>".
func (fx *handoffFixture) read(name string) string {
	fx.t.Helper()
	data, err := os.ReadFile(fx.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return "<gone>"
	}
	if err != nil {
		fx.t.Fatal(err)
	}
	return string(data)
}

// events is each events.tsv line's command, target and outcome, space-joined.
func (fx *handoffFixture) events() []string {
	fx.t.Helper()
	f, err := os.Open(filepath.Join(fx.root, events.LogFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		fx.t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var got []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		got = append(got, cols[1]+" "+cols[2]+" "+cols[4])
	}
	return got
}

// Each act form, and the path with a space and an apostrophe, as bash wrote them: a why that picked
// another form, a time not in UTC, or a path quoted otherwise than printf %q goes red.
func TestUndeliveredLinesMatchBash(t *testing.T) {
	data, err := os.ReadFile(handoffRecorded)
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		why, rest, _ := strings.Cut(row, "\t")
		line, outcome, _ := strings.Cut(rest, "\t")
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			fx := newHandoffFixture(t, "it's a q/.swarm/tells")
			if q := quote(fx.root); q != fx.root {
				t.Fatalf("the temp root %s needs quoting (%s), so the recorded lines cannot stand for it", fx.root, q)
			}
			fx.deps.Undelivered("b1", "st-x", "findings", []byte("body\n"), why, true)
			want := strings.ReplaceAll(line, handoffRootMark, fx.root) + "\n"
			if got := fx.read("b1.findings.undelivered"); got != want {
				t.Errorf("for %q the line is\n%q\nbash wrote\n%q", why, got, want)
			}
			if got := fx.read("b1.findings.undelivered.md"); got != "body\n" {
				t.Errorf("the text is %q, want %q", got, "body\n")
			}
			if got, want := fx.events(), []string{"tell:findings st-x " + outcome}; !slices.Equal(got, want) {
				t.Errorf("logged %q, want %q", got, want)
			}
			if got := fx.read("b1.lock"); got != "<gone>" {
				t.Errorf("the lock is still there after Undelivered")
			}
		})
	}
}

// handoffLockMover is the store's MoveNew, noting at each move whether lock was there.
type handoffLockMover struct {
	store.Files
	lock string
	held []bool
}

func (m *handoffLockMover) MoveNew(oldpath, newpath string) error {
	_, err := os.Stat(m.lock)
	m.held = append(m.held, err == nil)
	return m.Files.MoveNew(oldpath, newpath)
}

// Requeue puts the tell back with its age, under the queue's lock, with the lock free or held past its
// wait, and never over a newer one: a Requeue that skipped a held lock, moved the tell without the
// lock, wrote over the newer tell or let go of another's lock goes red. cmd/swarm's TestMovedTellQueuedTellEnds
// drives the same put-back from outside, where no stub sees the move.
func TestRequeue(t *testing.T) {
	then := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name        string
		held, newer bool
		want        string
	}{
		{name: "lock free", want: "old\n"},
		{name: "lock held", held: true, want: "old\n"},
		{name: "a newer one queued", newer: true, want: "newer\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newHandoffFixture(t, ".swarm/tells")
			sending := fx.write("b1.findings.sending.1.2", "old\n", then)
			if tc.newer {
				fx.write("b1.findings", "newer\n", then.Add(time.Hour))
			}
			if tc.held {
				if err := os.Mkdir(fx.path("b1.lock"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			mover := &handoffLockMover{lock: fx.path("b1.lock")}
			fx.deps.Mover = mover
			fx.deps.Requeue("b1", fx.path("b1.findings"), sending)
			if !slices.Equal(mover.held, []bool{true}) {
				t.Errorf("at each move the queue's lock was there: %v, want [true]", mover.held)
			}
			if got := fx.read("b1.findings"); got != tc.want {
				t.Errorf("b1.findings holds %q, want %q", got, tc.want)
			}
			if got := fx.read("b1.findings.sending.1.2"); got != "<gone>" {
				t.Errorf("the tell on its way is still there: %q", got)
			}
			if info, err := os.Stat(fx.path("b1.findings")); err == nil && !tc.newer && !info.ModTime().Equal(then) {
				t.Errorf("the tell put back is dated %v, want %v", info.ModTime(), then)
			}
			if _, err := os.Stat(fx.path("b1.lock")); (err == nil) != tc.held {
				t.Errorf("the lock is there: %v, want %v", err == nil, tc.held)
			}
		})
	}
}

// One claimed tell and two queued go to the lead claimed first, with its own why, then the queued
// oldest first, each taken out of the queue with its tries: a Handoff that handed the claimed one on
// last, or gave it the caller's why, goes red.
func TestHandoffHandsTheClaimedTellFirst(t *testing.T) {
	fx := newHandoffFixture(t, ".swarm/tells")
	then := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	fx.write("b1.findings.claimed.7.8", "st-x w1-2 review 100\nfound\n", then)
	resume := fx.write("b1.resume", "st-x w1-2 conductor 200\nresume\n", then)
	nudge := fx.write("b1.nudge", "st-x w1-2 conductor 300\nnudge\n", then.Add(time.Minute))
	fx.write("b1.nudge.tries", "2\n", then)
	fx.queued["b1"] = []string{resume, nudge}
	fx.deps.Handoff("b1", "herdr gave its check no agent list", false)
	want := []string{
		"tell:findings st-x undelivered: its check stopped while a delivery of it ran, so b1 may or may not have the brief",
		"tell:resume st-x undelivered: herdr gave its check no agent list",
		"tell:nudge st-x undelivered: herdr gave its check no agent list",
	}
	if got := fx.events(); !slices.Equal(got, want) {
		t.Errorf("handed on\n%q\nwant\n%q", got, want)
	}
	for name, want := range map[string]string{
		"b1.findings.claimed.7.8": "<gone>", "b1.resume": "<gone>", "b1.nudge": "<gone>", "b1.nudge.tries": "<gone>",
		"b1.findings.undelivered.md": "found\n", "b1.resume.undelivered.md": "resume\n", "b1.nudge.undelivered.md": "nudge\n",
	} {
		if got := fx.read(name); got != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
}

// With live, Handoff leaves the queue to a live check; and a tell on its way goes back first, so it
// is handed on as a queued one.
func TestHandoffLiveAndOnItsWay(t *testing.T) {
	fx := newHandoffFixture(t, ".swarm/tells")
	then := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	fx.write("b1.findings.sending.1.2", "st-x w1-2 review 100\nfound\n", then)
	fx.queued["b1"] = []string{fx.path("b1.findings")}
	fx.live["b1"] = true
	fx.deps.Handoff("b1", "why", true)
	if got := fx.events(); got != nil {
		t.Errorf("handed on %q with a live check", got)
	}
	fx.live["b1"] = false
	fx.deps.Handoff("b1", "why", true)
	if got, want := fx.events(), []string{"tell:findings st-x undelivered: why"}; !slices.Equal(got, want) {
		t.Errorf("handed on %q, want %q", got, want)
	}
	if got := fx.read("b1.findings.sending.1.2"); got != "<gone>" {
		t.Errorf("the tell on its way is still there: %q", got)
	}
}

// Strays hands on the tells of an agent whose check stopped and skips one whose check is live,
// without taking its lock: a Strays that ignored CheckLive goes red, even though Stray looks again
// under the lock.
func TestStraysSkipsALiveCheck(t *testing.T) {
	fx := newHandoffFixture(t, ".swarm/tells")
	then := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	fx.queued["b1"] = []string{fx.write("b1.findings", "st-a w1-1 review 100\nlive\n", then)}
	fx.queued["b2"] = []string{fx.write("b2.nudge", "st-b w1-2 conductor 100\nstray\n", then)}
	fx.write("b2.later", "1 tok 99\n", then)
	fx.live["b1"] = true
	fx.deps.Strays()
	if got, want := fx.events(), []string{"tell:nudge st-b undelivered: " + strayWhy}; !slices.Equal(got, want) {
		t.Errorf("handed on %q, want %q", got, want)
	}
	if got := fx.read("b1.findings"); got != "st-a w1-1 review 100\nlive\n" {
		t.Errorf("the live check's tell holds %q", got)
	}
	if got, want := fx.locked, []string{"b2", "b2"}; !slices.Equal(got, want) {
		t.Errorf("took the queue locks of %q, want %q: the handoff's, then the undelivered line's", got, want)
	}
}

// Take gives the line and text of a tell for its pane and puts it on its way; for another pane it
// takes nothing. Drop hands a tell for its pane to the lead with its tries gone, and Unsend takes a
// tell on its way away once.
func TestTakeDropUnsend(t *testing.T) {
	fx := newHandoffFixture(t, ".swarm/tells")
	then := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	entry := fx.write("b1.findings", "st-x w1-2 review 100\nfound\n", then)
	body := filepath.Join(fx.root, "body")
	if _, ok := fx.deps.Take("b1", entry, body, "w9-9", "t"); ok {
		t.Errorf("Take for another pane took the tell")
	}
	top, ok := fx.deps.Take("b1", entry, body, "w1-2", "t")
	if !ok || top != "st-x w1-2 review 100" {
		t.Errorf("Take = %q, %v; want the line, true", top, ok)
	}
	if got, err := os.ReadFile(body); err != nil || string(got) != "found\n" {
		t.Errorf("the body holds %q (%v), want %q", got, err, "found\n")
	}
	if got := fx.read("b1.findings.sending.t"); got != "st-x w1-2 review 100\nfound\n" {
		t.Errorf("the tell on its way holds %q", got)
	}
	if !fx.deps.Unsend("b1", fx.path("b1.findings.sending.t")) || fx.deps.Unsend("b1", fx.path("b1.findings.sending.t")) {
		t.Errorf("Unsend did not take the tell on its way away exactly once")
	}
	fx.write("b1.nudge", "st-x w1-2 conductor 100\nnudge\n", then)
	fx.write("b1.nudge.tries", "1\n", then)
	fx.deps.Drop("b1", fx.path("b1.nudge"), "w1-2", "b1 is no longer in pane w1-2")
	if got, want := fx.events(), []string{"tell:nudge st-x undelivered: b1 is no longer in pane w1-2"}; !slices.Equal(got, want) {
		t.Errorf("Drop logged %q, want %q", got, want)
	}
	for _, name := range []string{"b1.nudge", "b1.nudge.tries"} {
		if got := fx.read(name); got != "<gone>" {
			t.Errorf("%s is still there after Drop: %q", name, got)
		}
	}
}
