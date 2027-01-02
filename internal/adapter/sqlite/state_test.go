package sqlite

import (
	"database/sql"
	"io/fs"
	"maps"
	"os"
	"strings"
	"testing"
	"time"
)

// stateWant fails unless State gives want, a size for a fine store alone, which is its file's, and why in one
// line that starts with said for any store with something wrong.
func stateWant(t *testing.T, r Record, want State, said string) {
	t.Helper()
	var wantSize int64
	if want == StateFine {
		info, err := os.Stat(r.filePath())
		if err != nil {
			t.Fatal(err)
		}
		wantSize = info.Size()
	}
	state, size, why := r.State()
	if state != want || size != wantSize {
		t.Errorf("State gives %q and %d bytes (%v), want %q and %d", state, size, why, want, wantSize)
	}
	if (why == nil) != (said == "") || why != nil && (!strings.HasPrefix(why.Error(), said) || strings.Contains(why.Error(), "\n")) {
		t.Errorf("State says %v, want one line that starts %q", why, said)
	}
}

// stateWantUntouched is stateWant, and fails too when State changed the store's files or made one.
func stateWantUntouched(t *testing.T, r Record, want State, said string) {
	t.Helper()
	before := fileBytes(t, r)
	stateWant(t, r, want, said)
	if after := fileBytes(t, r); !maps.Equal(after, before) {
		t.Errorf("the store had %d files and has %d, or the bytes of one changed", len(before), len(after))
	}
}

// stateOverwrite overwrites a page in the middle of checkTestStore's table. The store's number still reads.
func stateOverwrite(t *testing.T, r Record) {
	t.Helper()
	page := checkTestPage(t, r, "SELECT pageno FROM dbstat WHERE name = 'rows' AND pagetype = 'leaf' ORDER BY pageno LIMIT 1 OFFSET 4")
	checkTestOverwrite(t, r, (page-1)*checkTestPageSize, []byte(strings.Repeat("overwritten ", checkTestPageSize/12)))
}

// If a project with no store, or the empty file a first write can leave, were given a store, or a healthy
// one were not fine at its size, or State made or changed a file, this goes red.
func TestStateWithNothingWrong(t *testing.T) {
	stateWantUntouched(t, testRecord(t, "none"), StateNone, "")
	empty := testRecord(t, "empty")
	if err := os.WriteFile(empty.filePath(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stateWantUntouched(t, empty, StateNone, "")
	stateWantUntouched(t, checkTestStore(t), StateFine, "")
}

// If State judged a store by the number its tables are at alone, or gave other words than SQLite's own, a
// damaged store would not be called damaged in words the user can look up, and this goes red.
func TestStateOfADamagedStore(t *testing.T) {
	for _, c := range []struct {
		name, said string
		damage     func(*testing.T, Record)
	}{
		{"garbage bytes", "File opened that is not a database file (SQLITE_NOTADB)", func(t *testing.T, r Record) {
			if err := os.WriteFile(r.filePath(), []byte(strings.Repeat("no SQLite file ", 1000)), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"a zeroed header", "File opened that is not a database file (SQLITE_NOTADB)", func(t *testing.T, r Record) { checkTestOverwrite(t, r, 0, make([]byte, 100)) }},
		{"a file cut in half", "The database disk image is malformed (SQLITE_CORRUPT)", func(t *testing.T, r Record) {
			if err := os.Truncate(r.filePath(), int64(len(writeTestBytes(t, r))/2)); err != nil {
				t.Fatal(err)
			}
		}},
		{"an overwritten page", "Tree ", stateOverwrite},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := checkTestStore(t)
			c.damage(t, r)
			stateWantUntouched(t, r, StateDamaged, c.said)
		})
	}
}

// If a later build's store were judged by its pages before its number, or State gave no releases, this goes red.
func TestStateOfANewerStore(t *testing.T) {
	for _, c := range []struct {
		name, by string
		damage   func(*testing.T, Record)
		want     ReleaseError
	}{
		{"healthy", "0.60.0", func(*testing.T, Record) {}, ReleaseError{Wrote: "0.60.0", This: testRelease}},
		{"with an overwritten page", "0.60.0", stateOverwrite, ReleaseError{Wrote: "0.60.0", This: testRelease}},
		{"by a build with this release", testRelease, func(*testing.T, Record) {}, ReleaseError{This: testRelease}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := checkTestStore(t)
			later := r
			later.Release, later.steps = c.by, writeTestSteps(0, "CREATE TABLE later (v TEXT);")
			checkTestExec(t, later, "SELECT 1")
			c.damage(t, r)
			stateWantUntouched(t, r, StateNewer, File+" was written by ")
			_, _, why := r.State()
			if newer, ok := why.(*ReleaseError); !ok || *newer != c.want {
				t.Errorf("State says %#v, want %#v", why, c.want)
			}
		})
	}
}

// If a store that could not be read or checked were called damaged, fine or missing, this goes red.
func TestStateOfAStoreThatCannotBeRead(t *testing.T) {
	t.Run("a folder in its place", func(t *testing.T) {
		r := testRecord(t, "p")
		if err := os.Mkdir(r.filePath(), 0o700); err != nil {
			t.Fatal(err)
		}
		stateWant(t, r, StateUnread, File+" is not a regular file")
	})
	t.Run("a number below 0", func(t *testing.T) {
		r := checkTestStore(t)
		checkTestExec(t, r, "PRAGMA user_version = -1")
		stateWantUntouched(t, r, StateUnread, "its tables are at number -1, and this version knows 0 to 0")
	})
	t.Run("a lock that stays", func(t *testing.T) {
		r := checkTestStore(t)
		r.Wait = 20 * time.Millisecond
		checkTestExec(t, r, "SELECT 1")
		if err := r.connect(func(conn *sql.Conn) error {
			if _, err := conn.ExecContext(t.Context(), "BEGIN EXCLUSIVE"); err != nil {
				return err
			}
			stateWant(t, r, StateUnread, "database is locked (5)")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("mode 0", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a file whatever its mode")
		}
		r := checkTestStore(t)
		before := fileBytes(t, r)
		fileChmod(t, r.filePath(), 0)
		stateWant(t, r, StateUnread, "unable to open database file")
		if err := os.Chmod(r.filePath(), fileMode); err != nil {
			t.Fatal(err)
		}
		if after := fileBytes(t, r); !maps.Equal(after, before) {
			t.Error("State changed the store's files")
		}
	})
}

// If a write that was cut short read as any other failure, whose fix is the user's, or State rolled it
// back, this goes red.
func TestStateOfAWriteCutShort(t *testing.T) {
	copies := fileHalfFinished(t)
	for i, mode := range []fs.FileMode{0o700, 0o500} {
		fileChmod(t, fileDir(copies[i]), mode)
		stateWantUntouched(t, copies[i], StateCutShort, "attempt to write a readonly database (776)")
	}
}
