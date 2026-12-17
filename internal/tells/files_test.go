package tells

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
)

// filesAt is the stopped clock's start, a whole second, so ages compare exactly.
var filesAt = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

// filesLivePid is the one pid filesStore reads as running.
const filesLivePid = 4242

// filesStore is the real store over a temp folder, counting each mkdir by path, with only filesLivePid
// alive.
type filesStore struct {
	store.Files
	mkdirs  map[string]int
	onMkdir func()
}

func (s *filesStore) MakeDir(path string) error {
	s.mkdirs[path]++
	if s.onMkdir != nil {
		s.onMkdir()
	}
	return s.Files.MakeDir(path)
}

func (s *filesStore) Alive(pid int) bool { return pid == filesLivePid }

// filesRig is a Dir over a fresh .swarm/tells and a stopped clock that each sleep moves on.
type filesRig struct {
	st  *filesStore
	now time.Time
	dir Dir
}

func newFilesRig(t *testing.T) *filesRig {
	r := &filesRig{st: &filesStore{mkdirs: map[string]int{}}, now: filesAt}
	path := filepath.Join(t.TempDir(), ".swarm", "tells")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	r.dir = Dir{Store: r.st, Path: path, Now: func() time.Time { return r.now },
		Sleep: func(d time.Duration) { r.now = r.now.Add(d) }}
	return r
}

// filesWrite writes data to path with its mtime at.
func filesWrite(t *testing.T, path, data string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// If a name method's suffix drifted from bash's, Go and bash would read and write different files for
// one tell: this goes red.
func TestNamesAreBashs(t *testing.T) {
	d := Dir{Path: "/p/.swarm/tells"}
	cases := map[string]string{
		d.Entry("build-x", "nudge"):            "/p/.swarm/tells/build-x.nudge",
		d.Sending("build-x", "nudge", "12.34"): "/p/.swarm/tells/build-x.nudge.sending.12.34",
		d.Claimed("build-x", "nudge", "12.34"): "/p/.swarm/tells/build-x.nudge.claimed.12.34",
		d.Direct("build-x", "nudge", 567):      "/p/.swarm/tells/build-x.nudge.direct.567",
		d.Sent("build-x", "nudge"):             "/p/.swarm/tells/build-x.nudge.sent",
		d.Tries("build-x", "nudge"):            "/p/.swarm/tells/build-x.nudge.tries",
		d.ListFail("build-x"):                  "/p/.swarm/tells/build-x.listfail",
		d.Later("build-x"):                     "/p/.swarm/tells/build-x.later",
		d.Undelivered("build-x", "nudge"):      "/p/.swarm/tells/build-x.nudge.undelivered",
		d.UndeliveredBody("build-x", "nudge"):  "/p/.swarm/tells/build-x.nudge.undelivered.md",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// If Lock took any path but <base>.lock, or with anything but one mkdir, the queue and the inbox would
// not exclude bash's note_lock: this goes red.
func TestLockMakesBaseLock(t *testing.T) {
	r := newFilesRig(t)
	base := filepath.Join(r.dir.Path, "build-x")
	if err := r.dir.Lock(base); err != nil {
		t.Fatalf("Lock = %v, want nil", err)
	}
	if info, err := os.Lstat(base + ".lock"); err != nil || !info.IsDir() {
		t.Fatalf("%s.lock is not a folder: %v", base, err)
	}
	want := map[string]int{base + ".lock": 1}
	if len(r.st.mkdirs) != 1 || r.st.mkdirs[base+".lock"] != 1 {
		t.Errorf("mkdirs = %v, want %v", r.st.mkdirs, want)
	}
	if err := r.dir.Unlock(base); err != nil {
		t.Errorf("Unlock = %v", err)
	}
	if _, err := os.Lstat(base + ".lock"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("after Unlock, %s.lock: %v, want gone", base, err)
	}
}

// If Lock took a held lock, or tried more or fewer than note_lock's 50 times, two tells would both
// hold the queue, or one would give up early: this goes red. Each mkdir takes 50 ms of the clock too, as
// a slow store's does, which a wait by elapsed time would cut short.
func TestLockGivesUpAfterFiftyTries(t *testing.T) {
	r := newFilesRig(t)
	r.st.onMkdir = func() { r.now = r.now.Add(50 * time.Millisecond) }
	base := filepath.Join(r.dir.Path, "build-x")
	if err := os.Mkdir(base+".lock", 0o755); err != nil {
		t.Fatal(err)
	}
	err := r.dir.Lock(base)
	if !errors.Is(err, dirlock.ErrHeld) {
		t.Fatalf("Lock = %v, want an error wrapping dirlock.ErrHeld", err)
	}
	if n := r.st.mkdirs[base+".lock"]; n != 50 {
		t.Errorf("Lock tried %d times, want 50", n)
	}
}

// If Lock never cleared a lock a killed tell left over a minute ago, or cleared a younger one, the
// queue would stay stuck, or two tells would hold it: this goes red. One 50 s old is still under a
// minute when the 4.9 s of tries end.
func TestLockClearsOneOlderThanAMinute(t *testing.T) {
	for _, c := range []struct {
		age  time.Duration
		took bool
	}{{61 * time.Second, true}, {50 * time.Second, false}} {
		r := newFilesRig(t)
		base := filepath.Join(r.dir.Path, "build-x")
		if err := os.Mkdir(base+".lock", 0o755); err != nil {
			t.Fatal(err)
		}
		was := filesAt.Add(-c.age)
		if err := os.Chtimes(base+".lock", was, was); err != nil {
			t.Fatal(err)
		}
		if err := r.dir.Lock(base); (err == nil) != c.took {
			t.Errorf("a lock %s old: Lock = %v, want taken %v", c.age, err, c.took)
		}
	}
}

// If Queued gave the newest first, or ordered a tie other than ls -1tr does (recorded from bash's
// tell_queued on macOS: resume, nudge, findings), a check would send the tells out of order: this goes red.
func TestQueuedOldestFirstTiesAsLs(t *testing.T) {
	r := newFilesRig(t)
	e := func(kind string) string { return r.dir.Entry("build-x", kind) }
	filesWrite(t, e("nudge"), "x\n", filesAt.Add(-3*time.Second))
	filesWrite(t, e("resume"), "x\n", filesAt.Add(-1*time.Second))
	filesWrite(t, e("findings"), "x\n", filesAt.Add(-2*time.Second))
	filesWrite(t, r.dir.Later("build-x"), "x\n", filesAt.Add(-9*time.Second))
	if got, want := r.dir.Queued("build-x"), []string{e("nudge"), e("findings"), e("resume")}; !slices.Equal(got, want) {
		t.Errorf("Queued = %q, want %q", got, want)
	}
	for _, kind := range filesKinds {
		filesWrite(t, e(kind), "x\n", filesAt)
	}
	if got, want := r.dir.Queued("build-x"), []string{e("resume"), e("nudge"), e("findings")}; !slices.Equal(got, want) {
		t.Errorf("a tie: Queued = %q, want %q", got, want)
	}
	if got := r.dir.Queued("other"); len(got) != 0 {
		t.Errorf("Queued(other) = %q, want none", got)
	}
}

// Each .later and whether tell_check_live read a check as live, recorded from the bash with the pid
// its own and the time its date +%s. If CheckLive ignored the pid, the time or the line's form, a dead
// check would hold the queue and no tell would go: this goes red.
func TestCheckLiveAsBash(t *testing.T) {
	now := strconv.FormatInt(filesAt.Unix(), 10)
	ago := func(s int64) string { return strconv.FormatInt(filesAt.Unix()-s, 10) }
	live := strconv.Itoa(filesLivePid)
	for _, c := range []struct {
		name, later string
		want        bool
	}{
		{"ok", now + " tok " + live + "\n", true},
		{"dead pid", now + " tok 999999\n", false},
		{"stale time", ago(601) + " tok " + live + "\n", false},
		{"600 s ago", ago(600) + " tok " + live + "\n", true},
		{"no newline", now + " tok " + live, false},
		{"two fields", now + " tok\n", false},
		{"four fields", now + " tok " + live + " x\n", false},
		{"time not digits", "x" + now + " tok " + live + "\n", false},
		{"tabs and spaces", "\t" + now + "\ttok  " + live + "  \n", true},
		{"empty first line", "\n" + now + " tok " + live + "\n", false},
		{"carriage return", now + " tok " + live + "\r\n", false},
		{"no pid yet", now + " tok -\n", false},
	} {
		r := newFilesRig(t)
		filesWrite(t, r.dir.Later("build-x"), c.later, filesAt)
		if got := r.dir.CheckLive("build-x"); got != c.want {
			t.Errorf("%s: CheckLive(%q) = %v, want %v", c.name, c.later, got, c.want)
		}
	}
	if newFilesRig(t).dir.CheckLive("build-x") {
		t.Error("no .later: CheckLive = true, want false")
	}
}

// Each count file, what tell_count printed and what it left, recorded from the bash. If Count kept a
// count that is not digits, or did not write it back, a check would hand its tells on too soon or
// never: this goes red.
func TestCountAsBash(t *testing.T) {
	for _, c := range []struct {
		name, was string
		missing   bool
		want      int
	}{
		{name: "missing", missing: true, want: 1},
		{name: "four", was: "4\n", want: 5},
		{name: "four no newline", was: "4", want: 5},
		{name: "blank lines", was: "\n\n", want: 1},
		{name: "not digits", was: "x\n", want: 1},
		{name: "two lines", was: "3\n4\n", want: 1},
		{name: "trailing space", was: "3 \n", want: 1},
	} {
		r := newFilesRig(t)
		path := r.dir.Tries("build-x", "nudge")
		if !c.missing {
			filesWrite(t, path, c.was, filesAt)
		}
		if got := r.dir.Count(path); got != c.want {
			t.Errorf("%s: Count = %d, want %d", c.name, got, c.want)
		}
		if data, _ := os.ReadFile(path); string(data) != strconv.Itoa(c.want)+"\n" {
			t.Errorf("%s: the file holds %q, want %q", c.name, data, strconv.Itoa(c.want)+"\n")
		}
	}
}
