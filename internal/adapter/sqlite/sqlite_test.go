package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// epicWait is the lock wait the epic states, in ms, as PRAGMA busy_timeout gives it.
const epicWait = 5000

// testRelease is the release a test's Record writes as.
const testRelease = "0.57.0"

// testRecord is the Record of a project in the folder name, whose .swarm/ is there and holds no store. It has
// no step, so a test's tables stay at number 0 and hold what the test makes alone.
func testRecord(t *testing.T, name string) Record {
	t.Helper()
	r := Record{Project: filepath.Join(t.TempDir(), name), Files: store.Files{}, Release: testRelease, steps: writeTestSteps(0)}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(r.Project, File)), 0o700); err != nil {
		t.Fatal(err)
	}
	return r
}

// testAdd writes one row that holds text, making the table when it is missing, and then returns fail.
func testAdd(r Record, text string, fail error) error {
	return r.write(func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(context.Background(), "CREATE TABLE IF NOT EXISTS rows (v TEXT); INSERT INTO rows VALUES (?)", text); err != nil {
			return err
		}
		return fail
	})
}

// testRows is each row of the store, read through a connection of its own.
func testRows(t *testing.T, r Record) []string {
	t.Helper()
	var all []string
	there, err := r.read(func(conn *sql.Conn) error {
		rows, err := conn.QueryContext(context.Background(), "SELECT v FROM rows")
		if err != nil {
			return err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return errors.Join(err, rows.Close())
			}
			all = append(all, v)
		}
		return rows.Err()
	})
	if err != nil || !there {
		t.Fatalf("read says there is a store: %v, %v; want true and no error", there, err)
	}
	return all
}

// testSpent is the most of a write's wait, in ms, that may be gone once it has its transaction open.
const testSpent = 2000

// testWaits checks that a connection of a read waits want ms for a lock, and a write's what is left of want.
func testWaits(t *testing.T, r Record, want int) {
	t.Helper()
	for name, run := range map[string]func(func(*sql.Conn) error) error{
		"write": r.write,
		"read":  func(do func(*sql.Conn) error) error { _, err := r.read(do); return err },
	} {
		got := -1
		err := run(func(conn *sql.Conn) error {
			return conn.QueryRowContext(context.Background(), "PRAGMA busy_timeout").Scan(&got)
		})
		least := want
		if name == "write" {
			least = max(0, want-testSpent)
		}
		if err != nil || got < least || got > want {
			t.Errorf("a %s's connection answers %d to PRAGMA busy_timeout (%v), want %d to %d", name, got, err, least, want)
		}
	}
}

// If a row written on one connection were not there on the next, a connection did not wait for a lock as
// the epic states, or Tables missed a store or its number, this goes red.
func TestRecordKeepsARow(t *testing.T) {
	r := testRecord(t, "p")
	if err := testAdd(r, "one", nil); err != nil {
		t.Fatal(err)
	}
	if got := testRows(t, r); !slices.Equal(got, []string{"one"}) {
		t.Errorf("the store holds %q, want the one row written", got)
	}
	testWaits(t, r, epicWait)
	if number, there, err := r.Tables(); number != 0 || !there || err != nil {
		t.Errorf("Tables gives %d, %v, %v; want 0, true and no error", number, there, err)
	}
	r.Wait = 20 * time.Millisecond
	testWaits(t, r, 20)
	if err := r.write(func(conn *sql.Conn) error {
		_, err := conn.ExecContext(context.Background(), "PRAGMA user_version = 3")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if number, there, err := r.Tables(); number != 3 || !there || err != nil {
		t.Errorf("Tables gives %d, %v, %v; want 3, true and no error", number, there, err)
	}
}

// If Tables said a project with no store has one, or made the store, this goes red.
func TestTablesNoStore(t *testing.T) {
	r := testRecord(t, "p")
	if number, there, err := r.Tables(); number != 0 || there || err != nil {
		t.Errorf("Tables gives %d, %v, %v; want 0, false and no error", number, there, err)
	}
	made, err := os.ReadDir(filepath.Dir(filepath.Join(r.Project, File)))
	if err != nil || len(made) != 0 {
		t.Errorf("Tables left %v (%v), want no file", made, err)
	}
}

// If Tables took a store it cannot look for, or cannot read, as no store or as one with no tables, this goes red.
func TestTablesFails(t *testing.T) {
	junk := testRecord(t, "junk")
	if err := os.WriteFile(filepath.Join(junk.Project, File), []byte("this is no SQLite file, whatever its name says"), 0o600); err != nil {
		t.Fatal(err)
	}
	hidden := Record{Project: t.TempDir(), Files: store.Files{}}
	if err := os.WriteFile(filepath.Join(hidden.Project, filepath.Dir(File)), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]Record{"a file that is no store": junk, "a .swarm that is no folder": hidden} {
		if number, there, err := r.Tables(); err == nil {
			t.Errorf("%s: Tables gives %d, %v and no error", name, number, there)
		}
	}
}

// If a write whose function fails kept a row, or gave another error than the function's, this goes red.
func TestWriteThatFailsStoresNothing(t *testing.T) {
	r := testRecord(t, "p")
	if err := testAdd(r, "one", nil); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("the caller's own error")
	if err := testAdd(r, "two", fail); err != fail {
		t.Errorf("the write gives %v, want the function's own error, unwrapped", err)
	}
	if got := testRows(t, r); !slices.Equal(got, []string{"one"}) {
		t.Errorf("the store holds %q, want the first row alone", got)
	}
}

// If the project's path went into the connection string as plain text, SQLite would take a part of it as
// the string's parameters or an escape, make the store at another path and lose the wait: this goes red.
func TestRecordInAFolderWithAnOddName(t *testing.T) {
	r := testRecord(t, "a b?_busy_timeout=1#c%41&d")
	if err := testAdd(r, "one", nil); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(r.Project, File)); err != nil || info.Size() == 0 {
		t.Errorf("no store at %s: %v", filepath.Join(r.Project, File), err)
	}
	beside, err := os.ReadDir(filepath.Dir(r.Project))
	if err != nil || len(beside) != 1 {
		t.Errorf("the project's parent holds %v (%v), want the project alone", beside, err)
	}
	if got := testRows(t, r); !slices.Equal(got, []string{"one"}) {
		t.Errorf("the store holds %q, want the one row written", got)
	}
	testWaits(t, r, epicWait)
}
