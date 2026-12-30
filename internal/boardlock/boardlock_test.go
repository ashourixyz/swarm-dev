package boardlock

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// mine is the pid the take under test holds for, and self the process that runs it; deadPid and
// livePid are other processes'.
const (
	mine    = 31337
	self    = 31338
	deadPid = 4242
	livePid = 5151
)

// at is the stopped clock's start, a whole second, so ages compare exactly.
var at = time.Date(2026, 12, 8, 9, 8, 0, 0, time.UTC)

// lockStore is the real store with three seams: which pids run (all but dead), a failing holder
// write, and a hook after each read of a holder file, for another waiter that acts between two looks.
type lockStore struct {
	store.Files
	dead      map[int]bool
	createErr error
	afterRead func(n int)
	reads     int
}

func (s *lockStore) Alive(pid int) bool { return pid > 0 && !s.dead[pid] }

func (s *lockStore) CreateExclusive(path string, data []byte) error {
	if s.createErr != nil {
		return s.createErr
	}
	return s.Files.CreateExclusive(path, data)
}

func (s *lockStore) ReadFile(path string) ([]byte, error) {
	data, err := s.Files.ReadFile(path)
	if strings.HasSuffix(path, "/"+HolderName) && s.afterRead != nil {
		s.reads++
		s.afterRead(s.reads)
	}
	return data, err
}

// rig is a lock folder's path in a fresh folder, a lockStore and a stopped clock that each pause
// moves on, with the stale locks a take broke.
type rig struct {
	t     *testing.T
	dir   string
	st    *lockStore
	now   time.Time
	naps  int
	broke []string
}

func newRig(t *testing.T) *rig {
	return &rig{t: t, dir: filepath.Join(t.TempDir(), "s.lock"), st: &lockStore{dead: map[int]bool{deadPid: true}}, now: at}
}

func (r *rig) deps() Deps {
	return Deps{Store: r.st, Now: func() time.Time { return r.now }, Sleep: func(d time.Duration) { r.now = r.now.Add(d); r.naps++ },
		Pid: mine, Command: "unblock  --startable\te1", Self: self,
		Broke: func(dir string, pid int, command string) {
			r.broke = append(r.broke, strings.TrimSpace(dir+" "+strconv.Itoa(pid)+" "+command))
		}}
}

// plant makes the lock folder as another writer left it, made ago before the clock: with a holder
// file holding text, or none when text is "".
func (r *rig) plant(text string, ago time.Duration) {
	r.t.Helper()
	if err := os.Mkdir(r.dir, 0o755); err != nil {
		r.t.Fatal(err)
	}
	if text != "" {
		if err := os.WriteFile(filepath.Join(r.dir, HolderName), []byte(text), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	age(r.t, r.dir, ago)
}

// age sets path's times to ago before the rig's clock.
func age(t *testing.T, path string, ago time.Duration) {
	t.Helper()
	if err := os.Chtimes(path, at.Add(-ago), at.Add(-ago)); err != nil {
		t.Fatal(err)
	}
}

// holderText is the holder file's content, or "" when it is gone.
func (r *rig) holderText() string {
	data, err := os.ReadFile(filepath.Join(r.dir, HolderName))
	if err != nil {
		return ""
	}
	return string(data)
}

// If a take wrote no holder file, or the wrong pid, time or command in it, a waiter could never tell
// a live holder from a dead one, nor say who left a stale lock; if Release left the holder file or the
// folder, the next write would wait on a lock nobody holds: this goes red.
func TestTakeWritesTheHolderAndReleaseRemovesIt(t *testing.T) {
	r := newRig(t)
	if err := Take(r.deps(), r.dir, 10*time.Second); err != nil {
		t.Fatalf("Take of a free lock = %v, want nil", err)
	}
	if got, want := r.holderText(), "31337 2026-12-08T09:08:00Z unblock --startable e1\n"; got != want {
		t.Errorf("holder file = %q, want %q", got, want)
	}
	if r.naps != 0 || len(r.broke) != 0 {
		t.Errorf("a free lock: %d pauses, broke %v; want none", r.naps, r.broke)
	}
	if err := Release(r.st, r.dir, mine); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	if _, err := os.Stat(r.dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after Release, stat %s = %v; want it gone", r.dir, err)
	}
	if err := Release(r.st, r.dir, mine); !errors.Is(err, ErrNotHolder) {
		t.Errorf("Release of a lock that is gone = %v, want ErrNotHolder, as rmdir failed", err)
	}
}

// If a take broke a lock whose holder still runs, two writers would hold one item's state at once,
// however old the lock; if it gave up before the wait, a write would die while the holder finishes:
// this goes red.
func TestTakeWaitsOnALiveHolderThenSaysHeld(t *testing.T) {
	r := newRig(t)
	held := strconv.Itoa(livePid) + " 2026-12-01T00:00:00Z\n"
	r.plant(held, 7*24*time.Hour)
	if err := Take(r.deps(), r.dir, time.Second); !errors.Is(err, ErrHeld) {
		t.Fatalf("Take of a week-old lock a live pid holds = %v, want ErrHeld", err)
	}
	if r.naps != int(time.Second/Pause) || r.now != at.Add(time.Second) {
		t.Errorf("waited %d pauses to %v; want %d, to the end of the wait", r.naps, r.now, int(time.Second/Pause))
	}
	if got := r.holderText(); got != held || len(r.broke) != 0 {
		t.Errorf("after the wait the holder file is %q and broke is %v; want it as it was, and nothing broken", got, r.broke)
	}
}

// If a take gave up at its first look at a live holder's lock, or never looked again, every write that met
// another would die though the holder lets go in a moment: this goes red.
func TestTakeSucceedsOnceTheHolderReleases(t *testing.T) {
	r := newRig(t)
	r.plant(strconv.Itoa(livePid)+" 2026-12-08T09:07:59Z review s\n", time.Second)
	d := r.deps()
	nap := d.Sleep
	d.Sleep = func(pause time.Duration) {
		if nap(pause); r.naps == 2 {
			if err := Release(r.st, r.dir, livePid); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := Take(d, r.dir, 10*time.Second); err != nil {
		t.Fatalf("Take of a lock let go during its wait = %v, want nil", err)
	}
	if got := r.holderText(); r.naps != 2 || len(r.broke) != 0 || !strings.HasPrefix(got, strconv.Itoa(mine)+" ") {
		t.Errorf("after %d pauses, broke %v, the holder file is %q; want 2, none, and this take's pid %d", r.naps, r.broke, got, mine)
	}
}

// If a take waited out a lock whose holder has died, or broke it without saying so, every later
// write would die on it until someone removed it by hand, as on 2026-12-08: this goes red.
func TestTakeBreaksALockWhoseHolderDied(t *testing.T) {
	r := newRig(t)
	r.plant(strconv.Itoa(deadPid)+" 2026-12-08T09:07:59Z reconcile --x\n", time.Second)
	if err := Take(r.deps(), r.dir, 300*time.Second); err != nil {
		t.Fatalf("Take of a dead pid's lock = %v, want nil", err)
	}
	if r.naps != 0 || strings.Join(r.broke, "|") != r.dir+" 4242 reconcile --x" {
		t.Errorf("%d pauses, broke %v; want none, and %s broken once, naming pid 4242 and its command", r.naps, r.broke, r.dir)
	}
	if got := r.holderText(); !strings.HasPrefix(got, "31337 ") {
		t.Errorf("holder file after the break = %q; want this take's pid", got)
	}
	if _, err := os.Stat(r.dir + ClearSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat %s%s = %v; want no .clear left", r.dir, ClearSuffix, err)
	}
}

// A lock with no holder file was made by a writer older than the holder file, or by one killed
// between its mkdir and its holder write. If a take broke one younger than the wait, it would steal a
// lock a moment after its taker made it; if it never broke an old one, it would wait on it forever:
// this goes red.
func TestTakeBreaksAnEmptyLockOnlyOnceItIsOlderThanTheWait(t *testing.T) {
	young := newRig(t)
	young.plant("", 0)
	if err := Take(young.deps(), young.dir, 200*time.Millisecond); err == nil || len(young.broke) != 0 {
		t.Errorf("an empty lock made now, wait 0.2 s: %v, broke %v; want ErrHeld, as MinAge has not passed", err, young.broke)
	}
	old := newRig(t)
	old.plant("", 11*time.Second)
	if err := Take(old.deps(), old.dir, 10*time.Second); err != nil || strings.Join(old.broke, "|") != old.dir+" 0" {
		t.Errorf("an empty lock 11 s old, wait 10 s: %v, broke %v; want nil, and it broken with no pid", err, old.broke)
	}
	inWait := newRig(t)
	inWait.plant("", 5*time.Second)
	if err := Take(inWait.deps(), inWait.dir, 10*time.Second); err != nil || inWait.naps != 50 {
		t.Errorf("an empty lock 5 s old, wait 10 s: %v after %d pauses; want it broken once it is 10 s old, at the 50th", err, inWait.naps)
	}
	unread := newRig(t)
	unread.plant("being written", 11*time.Second)
	if err := Take(unread.deps(), unread.dir, 10*time.Second); err != nil || strings.Join(unread.broke, "|") != unread.dir+" 0" {
		t.Errorf("a lock 11 s old whose holder file names no pid: %v, broke %v; want it broken as with none", err, unread.broke)
	}
}

// Two waiters can find one stale lock at once. If the second broke it after the first had broken and
// taken it afresh, or broke it while another's .clear is there, or removed that .clear (which could be
// one made afresh a moment before), both could hold it; if a left .clear went unnamed, nobody would
// know to remove it: this goes red.
func TestTakeBreaksOnlyUnderItsClearAndOnlyWhatItRead(t *testing.T) {
	r := newRig(t)
	r.plant(strconv.Itoa(deadPid)+" t\n", time.Second)
	fresh := strconv.Itoa(livePid) + " t\n"
	// Another waiter breaks the lock and takes it afresh between this take's two reads.
	r.st.afterRead = func(n int) {
		if n == 1 {
			if err := os.WriteFile(filepath.Join(r.dir, HolderName), []byte(fresh), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := Take(r.deps(), r.dir, 0); !errors.Is(err, ErrHeld) || len(r.broke) != 0 || r.holderText() != fresh {
		t.Errorf("a lock taken afresh between two reads: %v, broke %v, holder %q; want ErrHeld, nothing broken, the new holder kept", err, r.broke, r.holderText())
	}
	r.st.afterRead = nil

	// While a take breaks a lock, its .clear names the process that runs it, not the lock's holder.
	named := newRig(t)
	named.plant(strconv.Itoa(deadPid)+" t\n", time.Second)
	var owner string
	named.st.afterRead = func(n int) {
		if n == 2 {
			data, _ := os.ReadFile(filepath.Join(named.dir+ClearSuffix, OwnerName))
			owner = string(data)
		}
	}
	err := Take(named.deps(), named.dir, 0)
	if f := strings.Fields(owner); err != nil || len(f) != 2 || f[0] != strconv.Itoa(self) {
		t.Errorf("a break: %v, its .clear's owner file %q; want the lock taken, and the owner pid %d and the time alone", err, owner, self)
	}

	// Another waiter's .clear, its owner file written: no take removes it, whether its owner runs (it
	// may be stopped, or on a machine that slept) or has died; LeftClear names the dead one.
	busy := newRig(t)
	busy.plant(strconv.Itoa(deadPid)+" t\n", time.Second)
	clear := busy.dir + ClearSuffix
	if err := os.Mkdir(clear, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clear, OwnerName), []byte(strconv.Itoa(livePid)+" t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	age(t, clear, time.Hour)
	for _, dead := range []bool{false, true} {
		busy.st.dead[livePid] = dead
		err := Take(busy.deps(), busy.dir, time.Second)
		pid, left := LeftClear(busy.deps(), busy.dir)
		if !errors.Is(err, ErrHeld) || len(busy.broke) != 0 || left != dead || (dead && pid != livePid) {
			t.Errorf("a stale lock with another's hour-old .clear, its owner dead %v: %v, broke %v, LeftClear %d %v; want ErrHeld, nothing broken, and the .clear named left only once its owner died",
				dead, err, busy.broke, pid, left)
		}
		if _, err := os.Stat(filepath.Join(clear, OwnerName)); err != nil {
			t.Errorf("another's .clear, its owner dead %v: stat = %v; want it kept", dead, err)
		}
	}
	// A .clear with no owner file, left by a waiter killed between its mkdir and its owner write: kept,
	// and named left once it is ClearLeft old.
	bare := newRig(t)
	bare.plant(strconv.Itoa(deadPid)+" t\n", time.Second)
	if err := os.Mkdir(bare.dir+ClearSuffix, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, old := range []time.Duration{time.Second, ClearLeft} {
		age(t, bare.dir+ClearSuffix, old)
		err := Take(bare.deps(), bare.dir, 0)
		pid, left := LeftClear(bare.deps(), bare.dir)
		if !errors.Is(err, ErrHeld) || len(bare.broke) != 0 || pid != 0 || left != (old >= ClearLeft) {
			t.Errorf("a stale lock with a bare .clear %v old: %v, broke %v, LeftClear %d %v; want ErrHeld, nothing broken, named left from %v",
				old, err, bare.broke, pid, left, ClearLeft)
		}
	}
	if _, left := LeftClear(newRig(t).deps(), filepath.Join(t.TempDir(), "s.lock")); left {
		t.Error("LeftClear of a lock with no .clear = true, want false")
	}
}

// If a take that cannot write its holder file kept the folder, the lock would be left with no holder
// and every writer would wait on it; if a mkdir that fails for a missing parent read as held, the
// write would die naming a lock that is not there: this goes red.
func TestTakeFailsCleanly(t *testing.T) {
	r := newRig(t)
	r.st.createErr = errors.New("disk full")
	if err := Take(r.deps(), r.dir, time.Second); err == nil || errors.Is(err, ErrHeld) {
		t.Errorf("Take with a holder write that fails = %v; want that error, not ErrHeld", err)
	}
	if _, err := os.Stat(r.dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after a failed holder write, stat %s = %v; want the folder removed", r.dir, err)
	}
	gone := newRig(t)
	gone.dir = filepath.Join(t.TempDir(), "no", "s.lock")
	if err := Take(gone.deps(), gone.dir, time.Second); !errors.Is(err, fs.ErrNotExist) || gone.naps != 0 {
		t.Errorf("Take under a missing folder = %v after %d pauses; want fs.ErrNotExist at once", err, gone.naps)
	}
}

// unblock's deadline can let go of a lock a second time, after its first release, by which time
// another writer may have taken it, or mid-way through another's take. If Release removed a lock
// whose holder file named another pid, or one with no holder file yet, it would hand that writer's
// lock to a third: this goes red.
func TestReleaseLetsGoOnlyOfItsHoldersLock(t *testing.T) {
	other := newRig(t)
	held := strconv.Itoa(livePid) + " t\n"
	other.plant(held, 0)
	if err := Release(other.st, other.dir, mine); !errors.Is(err, ErrNotHolder) || other.holderText() != held {
		t.Errorf("Release of pid %d's lock by %d = %v, holder %q; want ErrNotHolder and the lock kept", livePid, mine, err, other.holderText())
	}
	empty := newRig(t)
	empty.plant("", 0)
	if err := Release(empty.st, empty.dir, mine); !errors.Is(err, ErrNotHolder) {
		t.Errorf("Release of a lock with no holder file = %v, want ErrNotHolder", err)
	}
	if _, err := os.Stat(empty.dir); err != nil {
		t.Errorf("after a refused Release, stat %s = %v; want the lock kept for its taker", empty.dir, err)
	}
}

// If Holding kept a newline, a holder file would be two lines and its command would be lost; if it kept
// a command of any length, one long argument would fill every board-lock line; if it cut a rune in two,
// the events.tsv line would hold bytes that are not UTF-8: this goes red.
func TestHoldingKeepsOneShortLine(t *testing.T) {
	if got := Holding("  tell\ts1 \n findings  f.md "); got != "tell s1 findings f.md" {
		t.Errorf("Holding of a command with tabs, newlines and runs of spaces = %q, want one space each", got)
	}
	long := strings.Repeat("a", MaxCommand-1) + "é and more"
	got := Holding(long)
	if len(got) > MaxCommand || !utf8.ValidString(got) || got != strings.Repeat("a", MaxCommand-1) {
		t.Errorf("Holding of a %d-byte command = %d bytes, valid %v; want the first %d bytes, the cut rune dropped",
			len(long), len(got), utf8.ValidString(got), MaxCommand-1)
	}
}
