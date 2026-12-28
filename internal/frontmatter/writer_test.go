package frontmatter

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// writerCases holds a folder per case, with what bash's state_set left over it, recorded before the bash
// went. A case holds item.md, the item; where, its folder under the board (stories, epics or hld);
// pairs, one `<key><tab><value>` line per pair; fm, when set_fm was run instead; state, when there is
// one, the state file before; and readonly, when the state file's folder is set to 0555 first. The
// recorded answer is want.state (the state file after, none when it left none), want.err (its stderr)
// and want.rc (its exit status).
const writerCases = "testdata/writer"

// writerRootMark stands in want.err for the temp project's path.
const writerRootMark = "ROOT"

// writerMemLock is an in-memory Lock: one holder per path, a take trying every millisecond until its
// wait has passed. unlocks counts the unlocks called.
type writerMemLock struct {
	mu      sync.Mutex
	held    map[string]bool
	unlocks int
}

func newWriterMemLock() *writerMemLock { return &writerMemLock{held: map[string]bool{}} }

func (l *writerMemLock) take(path string, wait time.Duration) (func() error, error) {
	deadline := time.Now().Add(wait)
	for {
		l.mu.Lock()
		if !l.held[path] {
			l.held[path] = true
			l.mu.Unlock()
			return func() error {
				l.mu.Lock()
				defer l.mu.Unlock()
				delete(l.held, path)
				l.unlocks++
				return nil
			}, nil
		}
		l.mu.Unlock()
		if time.Now().After(deadline) {
			return nil, ErrLockHeld
		}
		time.Sleep(time.Millisecond)
	}
}

// writerProject is a temp project with its board in board/, and a Writer over it.
type writerProject struct {
	t    *testing.T
	root string
	lock *writerMemLock
	w    Writer
}

func newWriterProject(t *testing.T) *writerProject {
	t.Helper()
	root := t.TempDir()
	p := &writerProject{t: t, root: root, lock: newWriterMemLock()}
	p.w = Writer{
		Reader: Reader{Store: store.Files{}, Board: root + "/board", ProjectDir: root},
		Lock:   p.lock.take,
		Wait:   10 * time.Second,
	}
	return p
}

// file makes rel under the project hold text, making its folders, and returns its path.
func (p *writerProject) file(rel, text string) string {
	p.t.Helper()
	path := filepath.Join(p.root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
	return path
}

// state returns the item's state file's bytes, and whether it is there.
func (p *writerProject) state(where, slug string) ([]byte, bool) {
	p.t.Helper()
	b, err := os.ReadFile(filepath.Join(p.root, stateDir, where, slug))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	if err != nil {
		p.t.Fatal(err)
	}
	return b, true
}

// writerStory is a story the unit cases write, with status ready in its front matter.
const writerStory = "---\nstatus: ready\nprs: https://github.com/o/r/pull/1\n---\nbody\n"

// writerReadCase reads one recorded case: its files by name, absent ones missing from the map.
func writerReadCase(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, name := range []string{"where", "item.md", "state", "pairs", "fm", "readonly", "want.state", "want.err", "want.rc"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(b)
	}
	return files
}

// writerPairsOf reads a case's pairs file as bash was handed it: one key and value per line.
func writerPairsOf(text string) []Pair {
	var pairs []Pair
	for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		k, v, _ := strings.Cut(l, "\t")
		pairs = append(pairs, Pair{Key: k, Value: v})
	}
	return pairs
}

// TestWriterMatchesRecordedBash: Set leaves the state file bash's state_set (set_fm, with fm) left over
// each recorded case, or none where it left none, and fails with bash's die text where bash died: a new
// key, a value the item has, a stale @base, two keys, an empty value, a file left empty, duplicate
// lines, a CRLF item, an epic, a file not on the board, an unknown key, and a folder it cannot write.
// Each key it wrote then reads back through GetFM as the value given. If someone changes a rule of the
// awk's, the case that shows that rule goes red.
func TestWriterMatchesRecordedBash(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(writerCases, "*", "pairs"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no recorded cases under %s: %v", writerCases, err)
	}
	for _, pairsFile := range dirs {
		dir := filepath.Dir(pairsFile)
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			c := writerReadCase(t, dir)
			p := newWriterProject(t)
			where := strings.TrimSpace(c["where"])
			item := p.file(filepath.Join("board", where, name+itemSuffix), c["item.md"])
			if before, ok := c["state"]; ok {
				p.file(filepath.Join(stateDir, where, name), before)
			}
			if _, ok := c["readonly"]; ok {
				if os.Geteuid() == 0 {
					t.Skip("root writes a folder with mode 0555")
				}
				folder := filepath.Join(p.root, stateDir, where)
				if err := os.MkdirAll(folder, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(folder, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
			}
			_, p.w.CheckKeys = c["fm"]
			pairs := writerPairsOf(c["pairs"])
			err := p.w.Set(item, pairs)

			if rc := strings.TrimSpace(c["want.rc"]); rc != "0" {
				want := strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(c["want.err"], writerRootMark, p.root), "swarm: "), "\n")
				if err == nil || err.Error() != want {
					t.Fatalf("Set = %v; want bash's %q (exit %s)", err, want, rc)
				}
			} else if err != nil {
				t.Fatalf("Set = %v; bash wrote it", err)
			}
			got, there := p.state(where, name)
			want, wantThere := c["want.state"]
			if there != wantThere || string(got) != want {
				t.Fatalf("state file = %q (there %v); bash left %q (there %v)", got, there, want, wantThere)
			}
			if err != nil {
				return
			}
			for _, pr := range pairs {
				out, _, rerr := p.w.GetFM(item, pr.Key)
				wantOut := pr.Value
				if wantOut != "" {
					wantOut += "\n"
				}
				if rerr != nil || string(out) != wantOut {
					t.Errorf("GetFM(%s) after Set = %q, %v; want %q", pr.Key, out, rerr, wantOut)
				}
			}
		})
	}
}

// writerCountStore counts its WriteAtomic calls, and fails them with fail when that is set.
type writerCountStore struct {
	iface.Store
	writes int
	fail   error
}

func (s *writerCountStore) WriteAtomic(path string, data []byte) error {
	s.writes++
	if s.fail != nil {
		return s.fail
	}
	return s.Store.WriteAtomic(path, data)
}

// TestWriterSetWritesOnce: Set of three pairs is one WriteAtomic, with every pair's line in it. If
// someone writes each pair on its own, the count goes red.
func TestWriterSetWritesOnce(t *testing.T) {
	p := newWriterProject(t)
	st := &writerCountStore{Store: store.Files{}}
	p.w.Store = st
	item := p.file("board/stories/a.md", writerStory)
	if err := p.w.Set(item, []Pair{{"status", "in-review"}, {"attempts", "1"}, {"held_by", "b"}}); err != nil {
		t.Fatal(err)
	}
	if st.writes != 1 {
		t.Errorf("Set of three pairs made %d WriteAtomic calls; want 1", st.writes)
	}
	got, _ := p.state(storiesDir, "a")
	want := "status: in-review\nstatus@base: ready\nattempts: 1\nattempts@base:\nheld_by: b\nheld_by@base:\n"
	if string(got) != want {
		t.Errorf("state file = %q; want %q", got, want)
	}
}

// TestWriterFailedWriteKeepsTheOldBytes: a WriteAtomic that fails makes Set and Write fail with bash's
// text, leaves the state file's bytes and no other file beside it, and Set still lets go of the lock.
// If someone reports the failed write as done, or returns before the unlock, this goes red.
func TestWriterFailedWriteKeepsTheOldBytes(t *testing.T) {
	p := newWriterProject(t)
	errDisk := errors.New("disk full")
	p.w.Store = &writerCountStore{Store: store.Files{}, fail: errDisk}
	item := p.file("board/stories/a.md", writerStory)
	old := "attempts: 1\nattempts@base:\n"
	state := p.file(filepath.Join(stateDir, storiesDir, "a"), old)
	want := "board state: cannot write " + state

	err := p.w.Set(item, []Pair{{"status", "done"}})
	if err == nil || err.Error() != want || !errors.Is(err, errDisk) {
		t.Errorf("Set = %v; want %q wrapping the write's error", err, want)
	}
	if p.lock.unlocks != 1 {
		t.Errorf("Set called the unlock %d times; want 1", p.lock.unlocks)
	}
	if err := p.w.Write(item, state, []Pair{{"status", "done"}}); err == nil || err.Error() != want {
		t.Errorf("Write = %v; want %q", err, want)
	}
	got, _ := p.state(storiesDir, "a")
	if string(got) != old {
		t.Errorf("state file = %q after the failed writes; want its old %q", got, old)
	}
	entries, err := os.ReadDir(filepath.Dir(state))
	if err != nil || len(entries) != 1 {
		t.Errorf("state folder holds %v (%v); want only the state file", entries, err)
	}
}

// TestWriterLockFailures: a lock still held when the wait is over makes Set give up with bash's locked
// text, any other take error with bash's cannot-take text, and an unlock that fails with bash's
// cannot-remove text; a take that fails writes nothing. If someone writes without the lock, or loses
// which text goes with which failure, this goes red.
func TestWriterLockFailures(t *testing.T) {
	p := newWriterProject(t)
	item := p.file("board/stories/a.md", writerStory)
	state := filepath.Join(p.root, stateDir, storiesDir, "a")
	lock := state + ".lock"

	p.lock.held[lock] = true
	p.w.Wait = 0
	err := p.w.Set(item, []Pair{{"status", "done"}})
	want := "board state: " + state + " is locked (" + lock + " is still there after 0s); if no swarm.sh is writing it, remove " + lock + " and run this again"
	if err == nil || err.Error() != want {
		t.Errorf("Set with the lock held = %v; want %q", err, want)
	}
	if _, there := p.state(storiesDir, "a"); there {
		t.Error("Set with the lock held wrote the state file")
	}

	p.w.Lock = func(string, time.Duration) (func() error, error) { return nil, fs.ErrPermission }
	if err := p.w.Set(item, []Pair{{"status", "done"}}); err == nil || err.Error() != "board state: cannot take "+lock {
		t.Errorf("Set with a take that fails = %v; want bash's cannot-take text", err)
	}

	p.w.Lock = func(string, time.Duration) (func() error, error) {
		return func() error { return fs.ErrNotExist }, nil
	}
	if err := p.w.Set(item, []Pair{{"status", "done"}}); err == nil || err.Error() != "board state: cannot remove "+lock+"; remove it by hand" {
		t.Errorf("Set with an unlock that fails = %v; want bash's cannot-remove text", err)
	}
}

// writerSlowStore makes each read of the item wait a little, so writers that do not hold the lock
// all read before any writes.
type writerSlowStore struct {
	iface.Store
	item string
}

func (s writerSlowStore) ReadFile(path string) ([]byte, error) {
	if path == s.item {
		time.Sleep(5 * time.Millisecond)
	}
	return s.Store.ReadFile(path)
}

// TestWriterEightWritersKeepEveryKey: 8 goroutines each Set a different key on one item at once,
// through the lock, and every key is in the state file after. If someone skips the lock, writers read
// the same old file and a later write drops an earlier one's key, and this goes red.
func TestWriterEightWritersKeepEveryKey(t *testing.T) {
	p := newWriterProject(t)
	item := p.file("board/stories/a.md", writerStory)
	p.w.Store = writerSlowStore{Store: store.Files{}, item: item}
	keys := slices.DeleteFunc(SetFMKeys(), func(k string) bool { return k == "status" || k == "prs" })[:8]
	var wg sync.WaitGroup
	errs := make([]error, len(keys))
	for i, k := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = p.w.Set(item, []Pair{{k, "v" + strconv.Itoa(i)}})
		}()
	}
	wg.Wait()
	for i, k := range keys {
		if errs[i] != nil {
			t.Errorf("Set(%s) = %v", k, errs[i])
		}
		out, _, err := p.w.GetFM(item, k)
		if want := "v" + strconv.Itoa(i) + "\n"; err != nil || string(out) != want {
			t.Errorf("GetFM(%s) = %q, %v; want %q: a writer lost it", k, out, err, want)
		}
	}
}
