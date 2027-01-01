package tellqueue

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// Each case's want below is what the bash (agents.sh's tell_queue to tell_queue_later) did with the
// same files, run from a harness that sources those functions with die stubbed.

// queueTestLive is the one pid queueTestStore reads as running; queueTestDead is never running.
const (
	queueTestLive = 4242
	queueTestDead = 999999
	queueTestPid  = 7777 // the caller's $$
)

// queueTestAt is the stopped clock.
var queueTestAt = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// queueTestStore is the real store over a temp folder, with queueTestLive and the caller alive, and a
// Rename that fails when failRename is set.
type queueTestStore struct {
	store.Files
	failRename bool
}

func (s *queueTestStore) Alive(pid int) bool { return pid == queueTestLive || pid == queueTestPid }

func (s *queueTestStore) Rename(oldpath, newpath string) error {
	if s.failRename {
		return errors.New("rename refused")
	}
	return s.Files.Rename(oldpath, newpath)
}

// queueTestRig is Deps over a fresh .swarm/tells, with internal/tells' names, a mkdir lock and a Start
// that records each check it starts.
type queueTestRig struct {
	st      *queueTestStore
	dir     string
	d       Deps
	started []string
}

func newQueueTestRig(t *testing.T) *queueTestRig {
	r := &queueTestRig{st: &queueTestStore{}, dir: filepath.Join(t.TempDir(), ".swarm", "tells")}
	queueTestMust(t, os.MkdirAll(r.dir, 0o755))
	entry := func(name, kind string) string { return filepath.Join(r.dir, name+"."+kind) }
	r.d = Deps{
		Store:     r.st,
		Dir:       r.dir,
		Entry:     entry,
		Sending:   func(name, kind, token string) string { return entry(name, kind) + ".sending." + token },
		Claimed:   func(name, kind, token string) string { return entry(name, kind) + ".claimed." + token },
		Direct:    func(name, kind string, pid int) string { return entry(name, kind) + ".direct." + strconv.Itoa(pid) },
		Sent:      func(name, kind string) string { return entry(name, kind) + ".sent" },
		Tries:     func(name, kind string) string { return entry(name, kind) + ".tries" },
		ListFail:  func(name string) string { return filepath.Join(r.dir, name+".listfail") },
		Later:     func(name string) string { return filepath.Join(r.dir, name+".later") },
		Lock:      func(base string) error { return os.Mkdir(base+".lock", 0o755) },
		Unlock:    func(base string) error { return os.Remove(base + ".lock") },
		CheckLive: func(name string) bool { return queueTestCheckLive(r, name) },
		Pid:       queueTestPid,
		Random:    func() int { return 16449 },
		Now:       func() time.Time { return queueTestAt },
		Start: func(name, token string) (int, error) {
			r.started = append(r.started, name+" "+token)
			return 62641, nil
		},
	}
	return r
}

// queueTestCheckLive is a stand-in for tells.Dir.CheckLive: .later's third word is a live pid.
func queueTestCheckLive(r *queueTestRig, name string) bool {
	data, err := os.ReadFile(r.d.Later(name))
	f := strings.Fields(string(data))
	return err == nil && len(f) == 3 && f[2] == strconv.Itoa(queueTestLive)
}

func (r *queueTestRig) write(t *testing.T, name, data string) {
	t.Helper()
	queueTestMust(t, os.WriteFile(filepath.Join(r.dir, name), []byte(data), 0o644))
}

func (r *queueTestRig) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.dir, name))
	queueTestMust(t, err)
	return string(data)
}

// files lists the queue's folder, sorted, as the harness's ls -A did.
func (r *queueTestRig) files(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(r.dir)
	queueTestMust(t, err)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names
}

func (r *queueTestRig) queue(t *testing.T, slug, pane, born string) string {
	t.Helper()
	msg := filepath.Join(t.TempDir(), "msg")
	queueTestMust(t, os.WriteFile(msg, []byte("hello\n"), 0o644))
	out, err := Queue(r.d, QueueTell{Slug: slug, Name: "b1", Kind: "nudge", File: msg, PaneFrom: pane + " conductor", Born: born})
	queueTestMust(t, err)
	return out
}

const (
	queueTestQueued   = "queued: b1 (busy); delivered when its turn ends, so do not tell it again"
	queueTestReplaced = "replaced: b1's nudge tell, by a newer one sent or queued meanwhile; not sent"
)

// If NewerSent read an equal or an older born as newer, or Queue kept the older of two tells, an agent
// would get a stale tell, or none: two tells of a kind, read in either order, must leave the newer.
func TestQueueKeepsTheNewerInEitherOrder(t *testing.T) {
	cases := []struct {
		name           string
		first, second  string
		wantSecond     string
		wantEntryFirst string
	}{
		{"older first", "100", "200", queueTestQueued, "s2 p2 conductor 200"},
		{"newer first", "200", "100", queueTestReplaced, "s1 p1 conductor 200"},
		{"equal borns: the later queue replaces", "100", "100", queueTestQueued, "s2 p2 conductor 100"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newQueueTestRig(t)
			queueTestEqual(t, queueTestQueued, r.queue(t, "s1", "p1", c.first))
			queueTestEqual(t, c.wantSecond, r.queue(t, "s2", "p2", c.second))
			queueTestEqual(t, c.wantEntryFirst+"\nhello\n", r.read(t, "b1.nudge"))
			queueTestEqual(t, []string{"b1.later", "b1.nudge"}, r.files(t))
		})
	}
}

// If Queue left the kind's .sending.* or .tries, or the stale check's .listfail, the next check would
// send the replaced tell or count its tries short.
func TestQueueDropsSendingTriesAndListfail(t *testing.T) {
	r := newQueueTestRig(t)
	r.write(t, "b1.nudge.sending.7.1", "s p c 50\n")
	r.write(t, "b1.nudge.sending.", "s p c 50\n")
	r.write(t, "b1.nudge.tries", "2\n")
	r.write(t, "b1.listfail", "3\n")
	r.write(t, "b1.later", "1 x "+strconv.Itoa(queueTestDead)+"\n")
	queueTestEqual(t, queueTestQueued, r.queue(t, "s1", "p1", "100"))
	queueTestEqual(t, []string{"b1.later", "b1.nudge"}, r.files(t))
	queueTestEqual(t, "1797584400 7777.16449 62641\n", r.read(t, "b1.later"))
	queueTestEqual(t, []string{"b1 7777.16449"}, r.started)
}

// If the Queued form wrote, a delivery that found the agent busy again would queue its tell twice.
func TestQueueQueuedFormWritesNothing(t *testing.T) {
	r := newQueueTestRig(t)
	out, err := Queue(r.d, QueueTell{Name: "b1", Kind: "nudge", File: "/missing", Born: "100", Queued: true})
	queueTestMust(t, err)
	queueTestEqual(t, queueTestQueued, out)
	queueTestEqual(t, []string{}, r.files(t))
}

// If Queue dropped what holds the tell back, a sender would be told of a turn that never ends; the line for a
// busy agent, which briefs quote, must not take the others' words.
func TestQueueSaysWhatHoldsTheTell(t *testing.T) {
	r := newQueueTestRig(t)
	msg := filepath.Join(t.TempDir(), "msg")
	queueTestMust(t, os.WriteFile(msg, []byte("hello\n"), 0o644))
	tell := QueueTell{Slug: "s1", Name: "b1", Kind: "nudge", File: msg, PaneFrom: "p1 conductor", Born: "100", State: "no state", Until: "look at it"}
	out, err := Queue(r.d, tell)
	queueTestMust(t, err)
	queueTestEqual(t, "queued: b1 (no state); look at it, so do not tell it again", out)
	queueTestEqual(t, "s1 p1 conductor 100\nhello\n", r.read(t, "b1.nudge"), "the entry's format is a busy agent's")

	queueTestMust(t, os.Mkdir(filepath.Join(r.dir, "b1.lock"), 0o755))
	_, err = Queue(r.d, tell)
	queueTestErr(t, err, "tell: b1 (no state): its queue's lock ("+r.dir+"/b1.lock) is held; tell it again")
}

// If a die's words drifted from the bash's, the lead's log and every test that reads them would differ.
func TestQueueDies(t *testing.T) {
	msg := filepath.Join(t.TempDir(), "msg")
	queueTestMust(t, os.WriteFile(msg, []byte("hello\n"), 0o644))
	tell := QueueTell{Slug: "s1", Name: "b1", Kind: "nudge", File: msg, PaneFrom: "p1 conductor", Born: "100"}

	r := newQueueTestRig(t)
	queueTestMust(t, os.Mkdir(filepath.Join(r.dir, "b1.lock"), 0o755))
	_, err := Queue(r.d, tell)
	queueTestErr(t, err, "tell: b1 is busy, and its queue's lock ("+r.dir+"/b1.lock) is held; tell it again")
	queueTestEqual(t, []string{"b1.lock"}, r.files(t), "the temp entry is removed")

	r = newQueueTestRig(t)
	queueTestMust(t, os.Remove(r.dir))
	queueTestMust(t, os.WriteFile(r.dir, nil, 0o644))
	_, err = Queue(r.d, tell)
	queueTestErr(t, err, "tell: b1 is busy, and its tell could not be queued in "+r.dir)

	r = newQueueTestRig(t)
	r.st.failRename = true
	_, err = Queue(r.d, tell)
	queueTestErr(t, err, "tell: b1 is busy, and its tell could not be queued as "+r.dir+"/b1.nudge")
	queueTestEqual(t, []string{}, r.files(t), "the temp entry is removed and the lock let go")
}

// If Unqueue wrote no .sent, made no direct mark, or let a tell go past a newer one or past one on its
// way, a findings round would count twice or an older tell land after a newer one.
func TestUnqueue(t *testing.T) {
	live, dead := strconv.Itoa(queueTestLive), strconv.Itoa(queueTestDead)
	cases := []struct {
		name      string
		files     map[string]string
		want      Code
		wantFiles []string
		wantSent  string
	}{
		{"nothing queued", nil, Ok, []string{"b1.nudge.direct.7777", "b1.nudge.sent"}, "300\n"},
		{"older than the queued one", map[string]string{"b1.nudge": "s p c 400\nhi\n"}, Older, []string{"b1.nudge"}, ""},
		{"a claimed tell on its way", map[string]string{"b1.nudge.claimed." + live + ".5": "s p c 100\n"}, OnItsWay,
			[]string{"b1.nudge.claimed." + live + ".5"}, ""},
		{"a direct tell on its way", map[string]string{"b1.nudge.direct." + live: ""}, OnItsWay, []string{"b1.nudge.direct." + live}, ""},
		{"dead marks: the direct removed, the claimed kept", map[string]string{
			"b1.nudge.direct." + dead: "", "b1.nudge.claimed." + dead + ".5": "s p c 100\n",
			"b1.nudge": "s p c 100\n", "b1.nudge.tries": "1\n", "b1.nudge.sending.8.1": "s p c 1\n",
		}, Ok, []string{"b1.nudge.claimed." + dead + ".5", "b1.nudge.direct.7777", "b1.nudge.sent"}, "300\n"},
		{"an equal sent is not newer", map[string]string{"b1.nudge.sent": "300\n"}, Ok, nil, "300\n"},
		{"older than the sent", map[string]string{"b1.nudge.sent": "301\n"}, Older, nil, "301\n"},
		{"older than one sending", map[string]string{"b1.nudge.sending.9.9": "s p c 301\n"}, Older, nil, ""},
		{"a five-word line and a two-word sent count as none", map[string]string{
			"b1.nudge": "s p c 301 x\n", "b1.nudge.sent": "301 x\n",
		}, Ok, nil, "300\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newQueueTestRig(t)
			for name, data := range c.files {
				r.write(t, name, data)
			}
			queueTestEqual(t, c.want, Unqueue(r.d, "b1", "nudge", "300"))
			if c.wantFiles != nil {
				queueTestEqual(t, c.wantFiles, r.files(t))
			}
			if c.wantSent != "" {
				queueTestEqual(t, c.wantSent, r.read(t, "b1.nudge.sent"))
			}
			queueTestEqual(t, false, queueTestExists(filepath.Join(r.dir, "b1.lock")), "the lock let go")
		})
	}
}

// If Unqueue went on without the lock, two tells could both go at once.
func TestUnqueueLockHeld(t *testing.T) {
	r := newQueueTestRig(t)
	queueTestMust(t, os.Mkdir(filepath.Join(r.dir, "b1.lock"), 0o755))
	queueTestEqual(t, NotTaken, Unqueue(r.d, "b1", "nudge", "300"))
	queueTestEqual(t, []string{"b1.lock"}, r.files(t))
}

// If Inflight kept a dead direct mark, every later tell of the kind would queue behind a tell that
// was killed sending; if it removed a dead claimed one, the lead would lose sight of it.
func TestInflightDeadMarks(t *testing.T) {
	dead := strconv.Itoa(queueTestDead)
	r := newQueueTestRig(t)
	r.write(t, "b1.nudge.direct."+dead, "")
	r.write(t, "b1.nudge.direct.", "")
	r.write(t, "b1.nudge.claimed."+dead+".5", "s p c 100\n")
	queueTestEqual(t, false, Inflight(r.d, "b1", "nudge"))
	queueTestEqual(t, []string{"b1.nudge.claimed." + dead + ".5"}, r.files(t))
}

// If NewerSent read a born that is not digits, or a line read cannot finish, as a time, a tell would be
// dropped as the older for no newer one.
func TestNewerSentReadsOnlyWholeDigitBorns(t *testing.T) {
	r := newQueueTestRig(t)
	queueTestEqual(t, false, NewerSent(r.d, "b1", "nudge", "abc"))
	r.write(t, "b1.nudge.sent", "400")
	queueTestEqual(t, false, NewerSent(r.d, "b1", "nudge", "300"), "a .sent with no newline")
	r.write(t, "b1.nudge.sent", "400\n")
	queueTestEqual(t, true, NewerSent(r.d, "b1", "nudge", "300"))
}

// If Claim claimed past a tell on its way, wrote an older born over a newer .sent, or claimed another
// check's entry, two tells would interleave or a stale one be dropped late.
func TestClaim(t *testing.T) {
	live := strconv.Itoa(queueTestLive)
	cases := []struct {
		name      string
		token     string
		files     map[string]string
		want      Code
		wantFiles []string
		wantSent  string
	}{
		{"a direct tell on its way", "7.1", map[string]string{"b1.nudge.sending.7.1": "s p c 500\n", "b1.nudge.direct." + live: ""},
			OnItsWay, []string{"b1.nudge.direct." + live, "b1.nudge.sending.7.1"}, ""},
		{"another check's claimed tell on its way", "7.1", map[string]string{
			"b1.nudge.sending.7.1": "s p c 500\n", "b1.nudge.claimed." + live + ".2": "s p c 400\n",
		}, OnItsWay, nil, ""},
		{"no sending: replaced first", "7.1", nil, NotTaken, []string{}, ""},
		{"claimed", "7.1", map[string]string{"b1.nudge.sending.7.1": "s p c 500\n"}, Ok,
			[]string{"b1.nudge.claimed.7.1", "b1.nudge.sent"}, "500\n"},
		{"claimed, a newer sent kept", "7.1", map[string]string{"b1.nudge.sending.7.1": "s p c 500\n", "b1.nudge.sent": "600\n"},
			Ok, nil, "600\n"},
		{"an empty token", "", map[string]string{"b1.nudge.sending.": "s p c 500\n"}, NotTaken, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newQueueTestRig(t)
			for name, data := range c.files {
				r.write(t, name, data)
			}
			queueTestEqual(t, c.want, Claim(r.d, "b1", "nudge", c.token))
			if c.wantFiles != nil {
				queueTestEqual(t, c.wantFiles, r.files(t))
			}
			if c.wantSent != "" {
				queueTestEqual(t, c.wantSent, r.read(t, "b1.nudge.sent"))
			}
			queueTestEqual(t, false, queueTestExists(filepath.Join(r.dir, "b1.lock")), "the lock let go")
		})
	}
}

// If Later started a second check while a live one holds .later, two checks would deliver one tell; if
// it started none after the check died, the tell would wait forever.
func TestLater(t *testing.T) {
	r := newQueueTestRig(t)
	liveLine := "1797584000 tok " + strconv.Itoa(queueTestLive) + "\n"
	r.write(t, "b1.later", liveLine)
	r.write(t, "b1.listfail", "2\n")
	Later(r.d, "b1")
	queueTestEqual(t, []string(nil), r.started)
	queueTestEqual(t, liveLine, r.read(t, "b1.later"))
	queueTestEqual(t, []string{"b1.later", "b1.listfail"}, r.files(t))

	r.write(t, "b1.later", "1797584000 tok "+strconv.Itoa(queueTestDead)+"\n")
	Later(r.d, "b1")
	queueTestEqual(t, []string{"b1 7777.16449"}, r.started)
	queueTestEqual(t, "1797584400 7777.16449 62641\n", r.read(t, "b1.later"))
	queueTestEqual(t, []string{"b1.later"}, r.files(t))
}

// If a start that failed left a pid in .later, CheckLive could read some other process as the check.
func TestLaterStartFails(t *testing.T) {
	r := newQueueTestRig(t)
	r.d.Start = func(string, string) (int, error) { return 0, errors.New("no start") }
	Later(r.d, "b1")
	queueTestEqual(t, "1797584400 7777.16449 -\n", r.read(t, "b1.later"))
}

// queueTestMust stops the test on a setup error.
func queueTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// queueTestEqual fails the test when got is not want, naming why when given.
func queueTestEqual(t *testing.T, want, got any, why ...string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: got %#v, want %#v", strings.Join(why, " "), got, want)
	}
}

// queueTestErr fails the test when err is not an error with the text want.
func queueTestErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Errorf("got error %v, want %q", err, want)
	}
}

// queueTestExists says whether anything is at path.
func queueTestExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
