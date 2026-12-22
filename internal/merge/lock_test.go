package merge

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// mergeLockURL is the PR the tests' takes wait on.
const mergeLockURL = "https://github.com/o/r/pull/7"

// mergeLockStore is the real store with three seams: which pids run, a MakeDir of the lock that
// fails with makeErr, and a hook that runs after each read of a pid file, given the count of reads
// so far, for another merge that acts between two reads.
type mergeLockStore struct {
	store.Files
	alive     map[int]bool
	lock      string
	makeErr   error
	reads     int
	afterRead func(n int)
}

func (s *mergeLockStore) Alive(pid int) bool { return s.alive[pid] }

func (s *mergeLockStore) MakeDir(path string) error {
	if s.makeErr != nil && path == s.lock {
		return s.makeErr
	}
	return s.Files.MakeDir(path)
}

func (s *mergeLockStore) ReadFile(path string) ([]byte, error) {
	b, err := s.Files.ReadFile(path)
	if strings.HasSuffix(path, "/pid") {
		s.reads++
		if s.afterRead != nil {
			s.afterRead(s.reads)
		}
	}
	return b, err
}

// mergeLockRig is one take on a fresh project: a stopped clock that each nap moves on a second,
// then runs onNap with the count of naps so far, and a look that answers lines in turn, the last
// again past the end, or lookErr.
type mergeLockRig struct {
	t        *testing.T
	st       *mergeLockStore
	o        MergeLockOpts
	lock     string
	now      time.Time
	naps     int
	onNap    func(n int)
	looks    int
	lines    []string
	lookErr  error
	out, err bytes.Buffer
}

func mergeLockNewRig(t *testing.T) *mergeLockRig {
	t.Helper()
	r := &mergeLockRig{t: t, now: time.Now().Truncate(time.Second), lines: []string{"on 100"}}
	r.o = MergeLockOpts{Project: t.TempDir(), Repo: "o/r", Base: "main", Pid: 4242, Pidless: MergeLockPidless, Poll: 20, URL: mergeLockURL, Look: r.look}
	r.lock = r.o.Project + "/.swarm/merge-o-r-main.lock"
	r.st = &mergeLockStore{alive: map[int]bool{}, lock: r.lock}
	return r
}

func (r *mergeLockRig) look() (string, error) {
	r.looks++
	if r.lookErr != nil {
		return "", r.lookErr
	}
	return r.lines[min(r.looks, len(r.lines))-1], nil
}

func (r *mergeLockRig) deps() Deps {
	return Deps{Store: r.st, Now: func() time.Time { return r.now }, Stdout: &r.out, Stderr: &r.err, Sleep: func(d time.Duration) {
		r.now = r.now.Add(d)
		r.naps++
		if r.onNap != nil {
			r.onNap(r.naps)
		}
	}}
}

func (r *mergeLockRig) take(then string) MergeLockTake {
	return TakeMergeLock(r.deps(), r.o, then)
}

// hold makes the lock as another merge left it: pid in its pid file ("" for no file), made age ago.
func (r *mergeLockRig) hold(pid string, age time.Duration) {
	r.t.Helper()
	if err := os.MkdirAll(r.lock, 0o755); err != nil {
		r.t.Fatal(err)
	}
	if pid != "" {
		mergeLockWrite(r.t, r.lock+"/pid", pid+"\n")
	}
	mergeLockAge(r.t, r.lock, r.now.Add(-age))
}

// pid is the lock's pid file, "gone" when it cannot be read.
func (r *mergeLockRig) pid() string {
	b, err := os.ReadFile(r.lock + "/pid")
	if err != nil {
		return "gone"
	}
	return string(b)
}

func mergeLockWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mergeLockAge(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func mergeLockGone(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// mergeLockTakeOver is the line a takeover of the rig's lock prints.
func (r *mergeLockRig) mergeLockTakeOver(pid string) string {
	return "merge: took over " + r.lock + ", left by a merge that died (pid " + pid + ")\n"
}

// If the take stopped making .swarm, writing its pid, or putting each / of the repo and base as a -,
// a free lock would not be taken as bash takes it: red.
func TestMergeLockTakesAFreeLockWithItsPid(t *testing.T) {
	r := mergeLockNewRig(t)
	r.o.Base = "release/1"
	got := r.take("")
	want := r.o.Project + "/.swarm/merge-o-r-release-1.lock"
	if got != (MergeLockTake{Path: want}) {
		t.Fatalf("a free lock: got %+v, want %+v", got, MergeLockTake{Path: want})
	}
	if b, err := os.ReadFile(want + "/pid"); err != nil || string(b) != "4242\n" {
		t.Errorf("the pid file: got %q, %v; want %q", b, err, "4242\n")
	}
	if r.looks != 0 || r.naps != 0 || r.out.Len() != 0 {
		t.Errorf("a free lock: got %d looks, %d naps and %q; want none", r.looks, r.naps, r.out.String())
	}
	FreeMergeLock(r.deps(), got.Path)
	if !mergeLockGone(want) {
		t.Errorf("FreeMergeLock left %s", want)
	}
	FreeMergeLock(r.deps(), "") // a take that holds nothing frees nothing, and does not fail
}

// If the take were not one mkdir, two merges at one lock would hold it at once: red.
func TestMergeLockTwoAtOneLockHoldItOneAtATime(t *testing.T) {
	project := t.TempDir()
	var inside, most atomic.Int32
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			var out bytes.Buffer
			d := Deps{Store: store.Files{}, Now: time.Now, Sleep: func(time.Duration) { time.Sleep(time.Millisecond) }, Stdout: &out, Stderr: &out}
			o := MergeLockOpts{Project: project, Repo: "o/r", Base: "main", Pid: os.Getpid(), Wait: 100000, Pidless: MergeLockPidless, Poll: 20,
				Look: func() (string, error) { return "on 100", nil }}
			for range 5 {
				got := TakeMergeLock(d, o, "")
				if got.Path == "" {
					t.Errorf("a take refused: %+v", got)
					return
				}
				n := inside.Add(1)
				for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
				}
				time.Sleep(5 * time.Millisecond)
				inside.Add(-1)
				FreeMergeLock(d, got.Path)
			}
		})
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Errorf("two takes at one lock: %d held it at once, want 1", most.Load())
	}
}

// If a dead pid's lock were not taken over, or the takeover said nothing or left its .clear, a merge
// that died would hold every later one off: red.
func TestMergeLockTakesOverADeadPid(t *testing.T) {
	r := mergeLockNewRig(t)
	r.hold("777", 0)
	got := r.take("")
	if got.Path != r.lock || got.Refusal != "" || r.pid() != "4242\n" {
		t.Fatalf("a dead pid's lock: got %+v with pid %q; want it taken with 4242", got, r.pid())
	}
	if r.out.String() != r.mergeLockTakeOver("777") {
		t.Errorf("the takeover line: got %q, want %q", r.out.String(), r.mergeLockTakeOver("777"))
	}
	if !mergeLockGone(r.lock + ".clear") {
		t.Errorf("the takeover left %s.clear", r.lock)
	}
}

// If the age test were inverted or off by one, a merge between its mkdir and its pid write would lose
// its lock, or a pidless lock would never be taken over: red.
func TestMergeLockPidlessByAge(t *testing.T) {
	for _, c := range []struct {
		name string
		pid  string // "" for no pid file
		age  time.Duration
		took bool
	}{
		{"no pid, younger than Pidless", "", 9 * time.Second, false},
		{"no pid, Pidless old", "", 10 * time.Second, true},
		{"a pid not all digits, younger", "12x", 9 * time.Second, false},
		{"a pid not all digits, Pidless old", "12x", 10 * time.Second, true},
		{"a pid with a space, Pidless old", " 777", 10 * time.Second, true},
	} {
		r := mergeLockNewRig(t)
		r.st.alive[12], r.st.alive[777] = true, true // a pid read as digits would run, so the lock would be live
		r.hold(c.pid, c.age)
		got := r.take("")
		shown, gone := c.pid, c.pid
		if shown == "" {
			shown, gone = "not yet written", "never written"
		}
		if c.took {
			if got.Path != r.lock || r.out.String() != r.mergeLockTakeOver(gone) {
				t.Errorf("%s: got %+v and %q; want it taken over with %q", c.name, got, r.out.String(), r.mergeLockTakeOver(gone))
			}
			continue
		}
		want := "another swarm.sh merge into main of o/r has held " + r.lock + " (pid " + shown + ") for 0s; nothing was merged: run this again once that merge is done"
		if got != (MergeLockTake{Refusal: want}) || r.out.Len() != 0 {
			t.Errorf("%s: got %+v and %q; want only the refusal %q", c.name, got, r.out.String(), want)
		}
	}
}

// If the take dropped the old .clear's cleanup, a merge that died while it cleared would block the
// lock for good; if it removed a young one, two merges could clear at once: red.
func TestMergeLockRemovesAnOldClear(t *testing.T) {
	r := mergeLockNewRig(t)
	r.o.Wait = 3
	r.hold("777", 0)
	if err := os.Mkdir(r.lock+".clear", 0o755); err != nil {
		t.Fatal(err)
	}
	mergeLockAge(t, r.lock+".clear", r.now.Add(-10*time.Second))
	got := r.take("")
	if got.Path != r.lock || r.out.String() != r.mergeLockTakeOver("777") || r.naps != 1 || !mergeLockGone(r.lock+".clear") {
		t.Errorf("an old .clear: got %+v, %q and %d naps; want it removed, then the lock taken over after one nap", got, r.out.String(), r.naps)
	}

	r = mergeLockNewRig(t)
	r.hold("777", 0)
	if err := os.Mkdir(r.lock+".clear", 0o755); err != nil {
		t.Fatal(err)
	}
	mergeLockAge(t, r.lock+".clear", r.now.Add(-9*time.Second))
	if got := r.take(""); got.Refusal == "" || mergeLockGone(r.lock+".clear") || r.pid() != "777\n" {
		t.Errorf("a young .clear: got %+v with pid %q; want a refusal, the .clear and the lock left", got, r.pid())
	}
}

// If the refusal lost its pid, its wait or the caller's next step, or came before the whole wait,
// a merge would give up early or not say what holds it: red.
func TestMergeLockRefusesALiveLockPastTheWait(t *testing.T) {
	r := mergeLockNewRig(t)
	r.o.Wait = 2
	r.st.alive[555] = true
	r.hold("555", time.Hour)
	got := r.take("wait-pr, then merge again")
	want := "another swarm.sh merge into main of o/r has held " + r.lock + " (pid 555) for 2s; nothing was merged: wait-pr, then merge again"
	if got != (MergeLockTake{Left: "100", Refusal: want}) || r.naps != 2 || r.pid() != "555\n" {
		t.Errorf("a live lock: got %+v after %d naps with pid %q; want %q after 2 and the lock left", got, r.naps, r.pid(), want)
	}
}

// If a MakeDir error that is not fs.ErrExist ended the take, or read as a lock taken, a merge would
// fail or go on unlocked where bash's mkdir 2>/dev/null waits: red.
func TestMergeLockWaitsOnAnyMakeDirError(t *testing.T) {
	r := mergeLockNewRig(t)
	r.o.Wait = 1
	r.st.makeErr = fs.ErrPermission
	got := r.take("")
	want := "another swarm.sh merge into main of o/r has held " + r.lock + " (pid not yet written) for 1s; nothing was merged: run this again once that merge is done"
	if got.Path != "" || got.Refusal != want || r.naps != 1 {
		t.Errorf("a failing mkdir: got %+v after %d naps; want %q after 1", got, r.naps, want)
	}
}

// If the clear dropped its read of the pid under .clear, it would remove a lock another merge took
// afresh between the two reads: red.
func TestMergeLockLeavesALockRetakenBetweenTheReads(t *testing.T) {
	r := mergeLockNewRig(t)
	r.st.alive[888] = true
	r.hold("777", 0)
	r.st.afterRead = func(n int) {
		if n == 1 {
			mergeLockWrite(t, r.lock+"/pid", "888\n")
		}
	}
	got := r.take("")
	if got.Path != "" || r.out.Len() != 0 || r.pid() != "888\n" {
		t.Errorf("a lock retaken as live 888 under .clear: got %+v, %q, pid %q; want no takeover and 888 left", got, r.out.String(), r.pid())
	}
}

// If the clear dropped its still-a-folder check, a lock that went between the reads would be said to
// be taken over by this merge: red.
func TestMergeLockSaysNothingOfALockGoneBetweenTheReads(t *testing.T) {
	for _, after := range []int{1, 2} {
		r := mergeLockNewRig(t)
		r.o.Wait = 5
		r.hold("777", 0)
		r.st.afterRead = func(n int) {
			if n == after {
				if err := os.RemoveAll(r.lock); err != nil {
					t.Fatal(err)
				}
			}
		}
		got := r.take("")
		if got.Path != r.lock || r.out.Len() != 0 || r.pid() != "4242\n" {
			t.Errorf("a dead pid's lock removed after read %d: got %+v and %q; want it taken with no takeover line", after, got, r.out.String())
		}
	}
}

// If the wait looked at the PR on another beat, a merge would look too rarely to see its PR merge
// elsewhere, or spend GitHub's budget: red.
func TestMergeLockLooksAtOnceThenEveryPoll(t *testing.T) {
	for _, c := range []struct{ poll, wait, looks int }{{3, 7, 3}, {0, 4, 4}, {1, 3, 3}} {
		r := mergeLockNewRig(t)
		r.o.Poll, r.o.Wait = c.poll, c.wait
		r.st.alive[555] = true
		r.hold("555", 0)
		got := r.take("")
		if got.Refusal == "" || r.looks != c.looks || r.naps != c.wait {
			t.Errorf("poll %d, wait %d: got %+v, %d looks and %d naps; want a refusal after %d looks and %d naps", c.poll, c.wait, got, r.looks, r.naps, c.looks, c.wait)
		}
	}
}

// If the wait went on past a look that ends the run, a merge would merge a PR merged or closed
// meanwhile, or wait past merge's limit: red.
func TestMergeLockEndsOnALookWhileItWaits(t *testing.T) {
	for line, want := range map[string]MergeLockTake{
		"merged already merged: it merged": {Landed: "already merged: it merged"},
		"closed it is CLOSED":              {Refusal: "it is CLOSED"},
		"limit timed out: past the limit":  {Refusal: "timed out: past the limit"},
	} {
		r := mergeLockNewRig(t)
		r.o.Wait = 5
		r.st.alive[555] = true
		r.hold("555", 0)
		r.lines = []string{line}
		if got := r.take(""); got != want || r.naps != 0 || r.pid() != "555\n" {
			t.Errorf("%q: got %+v after %d naps with pid %q; want %+v at once and the other's lock left", line, got, r.naps, r.pid(), want)
		}
	}
}

// If the take dropped its look after a wait, or kept the lock on a look that ends the run, a PR
// merged between two looks would merge again, or the lock would outlive the run: red.
func TestMergeLockLooksAgainAsItTakesAfterAWait(t *testing.T) {
	for _, c := range []struct {
		line string
		want func(lock string) MergeLockTake
	}{
		{"on 40", func(lock string) MergeLockTake { return MergeLockTake{Path: lock, Left: "40"} }},
		{"merged already merged", func(string) MergeLockTake { return MergeLockTake{Left: "50", Landed: "already merged"} }},
		{"closed it closed", func(string) MergeLockTake { return MergeLockTake{Left: "50", Refusal: "it closed"} }},
	} {
		r := mergeLockNewRig(t)
		r.o.Wait = 5
		r.st.alive[555] = true
		r.hold("555", 0)
		r.lines = []string{"on 50", c.line}
		r.onNap = func(int) { _ = os.RemoveAll(r.lock) }
		got := r.take("")
		want := c.want(r.lock)
		if got != want || r.looks != 2 {
			t.Errorf("a waited take whose look reads %q: got %+v after %d looks; want %+v after 2", c.line, got, r.looks, want)
		}
		if held := !mergeLockGone(r.lock); held != (want.Path != "") {
			t.Errorf("a waited take whose look reads %q: the lock is there: %v, want %v", c.line, held, want.Path != "")
		}
	}
}

// If a look that fails ended the wait, or went by unsaid, one bad read of the PR would end a merge
// or hide why it saw nothing: red.
func TestMergeLockWaitsOnALookThatFails(t *testing.T) {
	for _, c := range []struct {
		line string
		err  error
		says string
	}{
		{"", errors.New("gh: connection reset"), "error gh: connection reset"},
		{"what is this", nil, "what is this"},
		{"on", nil, "on"},
	} {
		r := mergeLockNewRig(t)
		r.o.Wait, r.o.Poll = 2, 0
		r.st.alive[555] = true
		r.hold("555", 0)
		r.lines, r.lookErr = []string{c.line}, c.err
		got := r.take("")
		warn := "warning: could not look at " + mergeLockURL + " from merge's wait (" + c.says + "); waiting on\n"
		if got.Refusal == "" || got.Left != "-" || r.naps != 2 || r.err.String() != strings.Repeat(warn, 2) {
			t.Errorf("a look of %q, %v: got %+v after %d naps and %q; want the wait to go on, left -, warning %q twice", c.line, c.err, got, r.naps, r.err.String(), warn)
		}
	}
}

// If the take did not refuse when .swarm cannot be made, it would wait on a lock it can never take.
func TestMergeLockRefusesWithoutSwarm(t *testing.T) {
	r := mergeLockNewRig(t)
	mergeLockWrite(t, r.o.Project+"/.swarm", "a file, not a folder")
	want := "cannot create " + filepath.Join(r.o.Project, ".swarm") + " for the merge lock; nothing was merged"
	if got := r.take(""); got != (MergeLockTake{Refusal: want}) {
		t.Errorf("no .swarm: got %+v, want %q", got, want)
	}
}
