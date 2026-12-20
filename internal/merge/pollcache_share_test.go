package merge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// shareArgv is the argv each Share test reads, as the command form passes it, gh first.
var shareArgv = []string{"gh", "pr", "view", "7", "--json", "state"}

// shareStore is the real store that records each write a read makes: a folder, an entry or a lock.
type shareStore struct {
	store.Files
	writes []string
}

func (s *shareStore) MkdirAll(path string) error {
	s.writes = append(s.writes, "mkdir "+path)
	return s.Files.MkdirAll(path)
}

func (s *shareStore) WriteAtomic(path string, data []byte) error {
	s.writes = append(s.writes, "write "+path)
	return s.Files.WriteAtomic(path, data)
}

func (s *shareStore) CreateExclusive(path string, data []byte) error {
	s.writes = append(s.writes, "create "+path)
	return s.Files.CreateExclusive(path, data)
}

// shareFetch is a fetch that counts its calls and returns out and err.
func shareFetch(calls *int, out string, err error) func() (string, error) {
	return func() (string, error) {
		*calls++
		return out, err
	}
}

// shareRig is a Share on a fresh folder through the real store, with a max age of 10 s, a stopped
// clock at t, and a pause that fails the test: no read here waits on another reader's lock.
func shareRig(t *testing.T, st iface.Store, clk *time.Time) Share {
	t.Helper()
	return Share{
		Store: st, Dir: filepath.Join(t.TempDir(), "poll-cache"), Age: 10, Pid: lockPid,
		Pause: func(time.Duration) { t.Errorf("a read paused for another reader's lock; none holds one") },
		Now:   func() time.Time { return *clk },
	}
}

// If Read kept no entry, or took one Age seconds old or more, two readers in one Age would read gh
// twice, or a stale answer would never be read again: this goes red.
func TestShareReadTakesItsEntryUnderAge(t *testing.T) {
	clk := time.Unix(1764000000, 0)
	s := shareRig(t, store.Files{}, &clk)
	calls := 0
	for i := range 2 {
		got, err := s.Read(t.Context(), shareArgv, shareFetch(&calls, "open", nil))
		if err != nil || got != "open" || calls != 1 {
			t.Errorf("read %d = %q, %v after %d fetches; want \"open\" after 1", i+1, got, err, calls)
		}
	}
	clk = clk.Add(time.Duration(s.Age) * time.Second)
	got, err := s.Read(t.Context(), shareArgv, shareFetch(&calls, "merged", nil))
	if err != nil || got != "merged" || calls != 2 {
		t.Errorf("read at Age = %q, %v after %d fetches; want a fresh \"merged\" after 2", got, err, calls)
	}
}

// If Read kept a failed fetch, a reader would take nothing for gh's answer until the entry aged out:
// this goes red.
func TestShareReadKeepsNoFailedFetch(t *testing.T) {
	clk := time.Unix(1764000000, 0)
	s := shareRig(t, store.Files{}, &clk)
	calls, boom := 0, errors.New("gh: boom")
	if _, err := s.Read(t.Context(), shareArgv, shareFetch(&calls, "half", boom)); !errors.Is(err, boom) {
		t.Errorf("a failed fetch's read gave %v; want %v", err, boom)
	}
	got, err := s.Read(t.Context(), shareArgv, shareFetch(&calls, "open", nil))
	if err != nil || got != "open" || calls != 2 {
		t.Errorf("the read after a failed fetch = %q, %v after %d fetches; want a fresh \"open\" after 2", got, err, calls)
	}
}

// If Read ignored its caller's ctx behind another reader's lock, a caller's bound would wait out
// Age and then read gh anyway: this goes red. The pause ends ctx, so the next look must return.
func TestShareReadLockWaitEndsWithTheContext(t *testing.T) {
	clk := time.Unix(1764000000, 0)
	s := shareRig(t, &lockStore{alive: map[int]bool{holderPid: true}}, &clk)
	lk := filepath.Join(s.Dir, pollKey(pollForm(shareArgv, ""))+pollLock)
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lk, []byte(strconv.Itoa(holderPid)), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	bound := errors.New("the caller's bound")
	pauses := 0
	s.Pause = func(d time.Duration) {
		pauses++
		clk = clk.Add(d)
		cancel(bound)
	}
	calls := 0
	_, err := s.Read(ctx, shareArgv, shareFetch(&calls, "open", nil))
	if !errors.Is(err, bound) || pauses != 1 || calls != 0 {
		t.Errorf("a read behind a live lock gave %v after %d pauses and %d fetches; want the bound after 1 pause and no fetch", err, pauses, calls)
	}
}

// If Read's form, key or entry differed from the command form's, a Go caller and the watch's
// _poll-cache reads would each read gh for one argv: this goes red. Both run on the real clock.
func TestShareReadTakesTheCommandFormsEntry(t *testing.T) {
	r := newCmdRig(t, iface.GhResult{Stdout: []byte("from the command form")})
	if code, _ := r.run("10", shareArgv[1:]...); code != 0 || len(r.entries(t)) != 1 {
		t.Fatalf("the command form exited %d with entries %v; want 0 and one entry", code, r.entries(t))
	}
	s := Share{Store: store.Files{}, Dir: r.dir, Age: 10, Pid: lockPid, Pause: func(time.Duration) {}}
	calls := 0
	got, err := s.Read(t.Context(), shareArgv, shareFetch(&calls, "from Read", nil))
	if err != nil || got != "from the command form" || calls != 0 {
		t.Errorf("Read = %q, %v after %d fetches; want the command form's entry and no fetch", got, err, calls)
	}
}

// If a Dir of "" or an Age of 0 still cached, a caller that turned the cache off would take kept
// answers, or write a folder at "": this goes red.
func TestShareReadOffFetchesEveryTimeAndWritesNothing(t *testing.T) {
	for _, row := range []struct {
		name string
		dir  string
		age  int
	}{
		{"no Dir", "", 10},
		{"an Age of 0", filepath.Join(t.TempDir(), "poll-cache"), 0},
	} {
		st := &shareStore{}
		s := Share{Store: st, Dir: row.dir, Age: row.age, Pid: lockPid, Pause: func(time.Duration) {}}
		calls := 0
		for range 2 {
			if got, err := s.Read(t.Context(), shareArgv, shareFetch(&calls, "open", nil)); err != nil || got != "open" {
				t.Errorf("%s: Read = %q, %v; want \"open\"", row.name, got, err)
			}
		}
		if calls != 2 || len(st.writes) != 0 {
			t.Errorf("%s: two reads made %d fetches and wrote %v; want 2 fetches and no write", row.name, calls, st.writes)
		}
		if row.dir != "" {
			if _, err := os.Stat(row.dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s: the folder's stat gave %v; want it never made", row.name, err)
			}
		}
	}
}
