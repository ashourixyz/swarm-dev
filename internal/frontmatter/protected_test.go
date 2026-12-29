package frontmatter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// protectedCases holds a folder per case, with what bash's protected_record left over it, recorded
// before the bash went. Its files are writerCases', with args in place of pairs: one line
// `<pr-url><tab><head><tab><what>`, what empty for a drop.
const protectedCases = "testdata/protected"

// protectedNow is the epoch second bash's date printed when the cases were recorded.
const protectedNow = 1767000000

// TestProtectedMatchesRecordedBash: Protected leaves the state file bash's protected_record left over
// each recorded case, or none where it left none, and fails with bash's die text where bash died: a
// first entry, a second PR's entry kept beside the first, an entry replaced (moved last, the others in
// order), a drop that keeps pull/10 beside pull/1, a drop of the last entry, a drop with no entry that
// leaves a stale status line a write would remove, an item not on the board, and a state folder it
// cannot write. If someone drops the other entries on a set, or writes on a drop with none, a case goes
// red.
func TestProtectedMatchesRecordedBash(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(protectedCases, "*", "args"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no recorded cases under %s: %v", protectedCases, err)
	}
	for _, argsFile := range dirs {
		dir := filepath.Dir(argsFile)
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			c := writerReadCase(t, dir)
			args, err := os.ReadFile(argsFile)
			if err != nil {
				t.Fatal(err)
			}
			p := newWriterProject(t)
			where := strings.TrimSpace(c["where"])
			item := p.file(filepath.Join("board", where, name+itemSuffix), c["item.md"])
			if before, ok := c["state"]; ok {
				p.file(filepath.Join(stateDir, where, name), before)
			}
			if _, ok := c["readonly"]; ok {
				protectedReadOnly(t, filepath.Join(p.root, stateDir, where))
			}
			f := strings.Split(strings.TrimSuffix(string(args), "\n"), "\t")
			if len(f) != 3 {
				t.Fatalf("args %q; want <url><tab><head><tab><what>", args)
			}
			err = p.w.Protected(item, f[0], f[1], f[2], protectedNow)

			if rc := strings.TrimSpace(c["want.rc"]); rc != "0" {
				want := strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(c["want.err"], writerRootMark, p.root), "swarm: "), "\n")
				if err == nil || err.Error() != want {
					t.Fatalf("Protected = %v; want bash's %q (exit %s)", err, want, rc)
				}
			} else if err != nil {
				t.Fatalf("Protected = %v; bash wrote it", err)
			}
			got, there := p.state(where, name)
			want, wantThere := c["want.state"]
			if there != wantThere || string(got) != want {
				t.Fatalf("state file = %q (there %v); bash left %q (there %v)", got, there, want, wantThere)
			}
		})
	}
}

// protectedReadOnly makes folder and sets it to 0555 for the test, skipping as root, who writes it anyway.
func protectedReadOnly(t *testing.T, folder string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root writes a folder with mode 0555")
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
}

// TestProtectedDropWithNoneWritesNothing: a drop of a PR with no entry calls no WriteAtomic, whether
// the item has other entries or no state file, and makes no state file. If someone writes on every
// drop, the count goes red.
func TestProtectedDropWithNoneWritesNothing(t *testing.T) {
	p := newWriterProject(t)
	st := &writerCountStore{Store: store.Files{}}
	p.w.Store = st
	item := p.file("board/stories/a.md", writerStory)
	if err := p.w.Protected(item, "https://github.com/o/r/pull/1", "abc", "", protectedNow); err != nil {
		t.Fatal(err)
	}
	if _, there := p.state(storiesDir, "a"); there || st.writes != 0 {
		t.Errorf("drop with no state file: state there %v, %d writes; want none and 0", there, st.writes)
	}
	p.file(filepath.Join(stateDir, storiesDir, "a"), "protected: https://github.com/o/r/pull/10 h 1 x\nprotected@base:\n")
	if err := p.w.Protected(item, "https://github.com/o/r/pull/1", "abc", "", protectedNow); err != nil {
		t.Fatal(err)
	}
	if st.writes != 0 {
		t.Errorf("drop of pull/1 beside pull/10's entry made %d writes; want 0", st.writes)
	}
}

// TestProtectedReadThatFailsFailsTheDrop: with the state file unreadable, a drop and a set each fail
// with bash's cannot-write text, the read's error beneath it, and leave the state file as it was. Bash's
// drop said it could not read and exited 0; if the Go read the failure as no entries, as bash did, the
// drop would pass and this goes red.
func TestProtectedReadThatFailsFailsTheDrop(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 0000")
	}
	p := newWriterProject(t)
	item := p.file("board/stories/a.md", writerStory)
	old := "protected: https://github.com/o/r/pull/1 h 1 x\nprotected@base:\n"
	state := p.file(filepath.Join(stateDir, storiesDir, "a"), old)
	if err := os.Chmod(state, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(state, 0o644) })
	want := "board state: cannot write " + state
	for _, what := range []string{"", "hooks/"} {
		err := p.w.Protected(item, "https://github.com/o/r/pull/1", "abc", what, protectedNow)
		if err == nil || err.Error() != want || errors.Unwrap(err) == nil {
			t.Errorf("Protected(what %q) on an unreadable state file = %v; want %q with the read's error beneath", what, err, want)
		}
	}
	if err := os.Chmod(state, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.state(storiesDir, "a"); string(got) != old {
		t.Errorf("state file = %q; want its old %q", got, old)
	}
	if p.lock.unlocks != 2 {
		t.Errorf("the unlock ran %d times; want 2, once a record", p.lock.unlocks)
	}
}

// TestProtectedTwoWritersKeepBothEntries: two goroutines each record a different PR's hold on one item
// at once, and both entries are in its protected: state after. Each read of the item waits a little, so
// writers that skip the lock both read no entries, and the later write drops the earlier one's entry:
// this goes red.
func TestProtectedTwoWritersKeepBothEntries(t *testing.T) {
	p := newWriterProject(t)
	item := p.file("board/stories/a.md", writerStory)
	p.w.Store = writerSlowStore{Store: store.Files{}, item: item}
	urls := []string{"https://github.com/o/r/pull/1", "https://github.com/o/r/pull/2"}
	errs := make([]error, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = p.w.Protected(item, u, "abc", "hooks/", protectedNow)
		}()
	}
	wg.Wait()
	out, _, err := p.w.GetFM(item, protectedKey)
	if err != nil {
		t.Fatal(err)
	}
	for i, u := range urls {
		if errs[i] != nil {
			t.Errorf("Protected(%s) = %v", u, errs[i])
		}
		if !strings.Contains(string(out), u+" abc 1767000000 hooks/") {
			t.Errorf("protected: %q; want %s's entry: a writer lost it", out, u)
		}
	}
}

// TestProtectedEntriesMatchOnTheWholeURL: an entry is url's only when its first word is url itself, so
// pull/1's drop keeps pull/10's and pull/1x's; empty entries are dropped, and a word that is the whole
// entry still matches. If someone matched on a prefix, this goes red.
func TestProtectedEntriesMatchOnTheWholeURL(t *testing.T) {
	const u = "https://github.com/o/r/pull/1"
	v := u + "0 h 1 a | " + u + " h 2 b |  | " + u + "x h 3 c | " + u
	out, write := protectedEntries(v, u, "")
	if want := u + "0 h 1 a | " + u + "x h 3 c"; out != want || !write {
		t.Errorf("protectedEntries drop = %q, %v; want %q, true", out, write, want)
	}
	if _, write := protectedEntries(u+"0 h 1 a", u, ""); write {
		t.Error("a drop with only pull/10's entry would write; want no write")
	}
}
