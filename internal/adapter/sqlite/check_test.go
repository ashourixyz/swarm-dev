package sqlite

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite/vfs"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// checkTestPageSize is the size of a page in a store SQLite makes.
const checkTestPageSize = 4096

// checkTestHolds is what TestCheckOfALockedStore's second process prints once it has the lock.
const checkTestHolds = "the store is locked"

// checkTestExec runs statements in one write.
func checkTestExec(t *testing.T, r Record, statements string) {
	t.Helper()
	if err := r.write(func(conn *sql.Conn) error {
		_, err := conn.ExecContext(context.Background(), statements)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// checkTestStore is a healthy store of about 40 pages: a table that takes testAdd's rows, its index, a row
// that spills into overflow pages, and free pages.
func checkTestStore(t *testing.T) Record {
	t.Helper()
	r := testRecord(t, "p")
	checkTestExec(t, r, `CREATE TABLE rows (v TEXT CHECK (v <> '')); CREATE INDEX by_v ON rows (v);
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 600) INSERT INTO rows SELECT printf('%0100d', i) FROM n;
		INSERT INTO rows VALUES (printf('%020000d', 1));
		DELETE FROM rows WHERE rowid BETWEEN 200 AND 400`)
	return r
}

// checkTestPage is the number of a page, which query gives.
func checkTestPage(t *testing.T, r Record, query string) (page int64) {
	t.Helper()
	if _, err := r.read(func(conn *sql.Conn) error {
		return conn.QueryRowContext(context.Background(), query).Scan(&page)
	}); err != nil {
		t.Fatal(err)
	}
	return page
}

// checkTestOverwrite writes data over the store's file from offset on.
func checkTestOverwrite(t *testing.T, r Record, offset int64, data []byte) {
	t.Helper()
	f, err := os.OpenFile(r.filePath(), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(data, offset)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
}

// checkTestStaleIndex is a store of two rows with an index on key, whose one page is from before the first
// row's 0.1 became value. The index has as many entries as the table.
func checkTestStaleIndex(t *testing.T, key, value string) Record {
	t.Helper()
	r := testRecord(t, "p")
	checkTestExec(t, r, "CREATE TABLE rows (v REAL); CREATE INDEX by_v ON rows ("+key+"); INSERT INTO rows VALUES (0.1), (0.5)")
	from := (checkTestPage(t, r, "SELECT rootpage FROM sqlite_schema WHERE name = 'by_v'") - 1) * checkTestPageSize
	before := writeTestBytes(t, r)[from : from+checkTestPageSize]
	checkTestExec(t, r, "UPDATE rows SET v = "+value+" WHERE rowid = 1")
	checkTestOverwrite(t, r, from, before)
	return r
}

// checkTestAnswer is the answer of which on db, and its error. A connection that fails is judged by its
// error, as a caller judges it.
func checkTestAnswer(db *sql.DB, which checkStatement) (answer checkAnswer, err error) {
	openErr := sqliteRun(db, func(conn *sql.Conn) error {
		answer, err = checkStore(conn, which)
		return nil
	})
	switch {
	case openErr == nil:
		return answer, err
	case checkMeansDamage(openErr):
		return checkDamaged, openErr
	}
	return checkUnsure, openErr
}

// checkTestWant fails unless both checks give their answer on a connection to r of mode, and SQLite's words
// in one line with any answer but fine.
func checkTestWant(t *testing.T, r Record, mode openMode, quick, whole checkAnswer) {
	t.Helper()
	for which, want := range map[checkStatement]checkAnswer{checkQuick: quick, checkWhole: whole} {
		db, err := r.open(mode)
		if err != nil {
			t.Fatal(err)
		}
		got, err := checkTestAnswer(db, which)
		if got != want {
			t.Errorf("mode %s: %s gives %q (%v), want %q", mode, which, got, err, want)
		}
		if (err == nil) != (got == checkFine) || err != nil && strings.Contains(err.Error(), "\n") {
			t.Errorf("mode %s: %s gives %q with the error %v, want an error of one line with any answer but fine", mode, which, got, err)
		}
	}
}

// checkTestWantBoth is checkTestWant on the connection of a read and on that of a write.
func checkTestWantBoth(t *testing.T, r Record, quick, whole checkAnswer) {
	t.Helper()
	checkTestWant(t, r, openRead, quick, whole)
	checkTestWant(t, r, openWrite, quick, whole)
}

// If a damaged store were not called damaged, by its error code or, for an overwritten page, by the row
// alone, this goes red.
func TestCheckFindsDamage(t *testing.T) {
	for name, damage := range map[string]func(*testing.T, Record){
		"garbage bytes": func(t *testing.T, r Record) {
			if err := os.WriteFile(r.filePath(), []byte(strings.Repeat("no SQLite file ", 1000)), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"a zeroed header": func(t *testing.T, r Record) { checkTestOverwrite(t, r, 0, make([]byte, 100)) },
		"a file cut in half": func(t *testing.T, r Record) {
			if err := os.Truncate(r.filePath(), int64(len(writeTestBytes(t, r))/2)); err != nil {
				t.Fatal(err)
			}
		},
		"an overwritten page": func(t *testing.T, r Record) {
			page := checkTestPage(t, r, "SELECT pageno FROM dbstat WHERE name = 'rows' AND pagetype = 'leaf' ORDER BY pageno LIMIT 1 OFFSET 4")
			checkTestOverwrite(t, r, (page-1)*checkTestPageSize, []byte(strings.Repeat("overwritten ", checkTestPageSize/12)))
			if number, there, err := r.Tables(); number != 0 || !there || err != nil {
				t.Errorf("Tables gives %d, %v, %v; want 0, true and no error, or this page shows nothing", number, there, err)
			}
			if err := r.connect(func(conn *sql.Conn) error { // a write would check the store
				_, err := conn.ExecContext(context.Background(), "INSERT INTO rows VALUES ('new')")
				return err
			}); err != nil {
				t.Errorf("an insert gives %v, want no error, or this page shows nothing", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := checkTestStore(t)
			damage(t, r)
			checkTestWantBoth(t, r, checkDamaged, checkDamaged)
		})
	}
}

// If a healthy store, or the empty file a first write can leave, were not called fine, this goes red.
func TestCheckOfAHealthyStore(t *testing.T) {
	checkTestWantBoth(t, checkTestStore(t), checkFine, checkFine)
	empty := testRecord(t, "empty")
	if err := os.WriteFile(empty.filePath(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	checkTestWantBoth(t, empty, checkFine, checkFine)
}

// If the two checks were the same one, or a row that is no sure sign of damage were called damage, this goes red.
func TestCheckOfSoundPages(t *testing.T) {
	t.Run("an index page from before a write", func(t *testing.T) {
		checkTestWantBoth(t, checkTestStaleIndex(t, "v", "0.2"), checkFine, checkDamaged)
	})
	t.Run("an index that rounds a float otherwise", func(t *testing.T) {
		checkTestWantBoth(t, checkTestStaleIndex(t, "v + 0", "0.10000000000000002"), checkFine, checkUnsure)
	})
	t.Run("a row that breaks a CHECK", func(t *testing.T) {
		r := checkTestStore(t)
		checkTestExec(t, r, "PRAGMA ignore_check_constraints = ON; INSERT INTO rows VALUES ('')")
		checkTestWant(t, r, openWrite, checkUnsure, checkUnsure)
		checkTestWant(t, r, openRead, checkFine, checkFine) // SQLite checks no CHECK in a store it may not write
	})
}

// checkTestFlaky is a file system whose files fail the next read that starts at offset, once.
type checkTestFlaky struct {
	fs.FS
	offset int64
	failed bool
}

// checkTestFlakyFile is an open file of a checkTestFlaky.
type checkTestFlakyFile struct {
	*os.File
	from *checkTestFlaky
}

func (f *checkTestFlaky) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return checkTestFlakyFile{file.(*os.File), f}, nil
}

func (f checkTestFlakyFile) Read(p []byte) (int, error) {
	if at, err := f.Seek(0, io.SeekCurrent); err != nil || at == f.from.offset && !f.from.failed {
		f.from.failed = true
		return 0, errors.Join(err, errors.New("the disk did not answer"))
	}
	return f.File.Read(p)
}

// If one failed read of any page of a healthy store were called damage, or the next try not fine, this goes red.
func TestCheckOfAPageThatCannotBeRead(t *testing.T) {
	r := checkTestStore(t)
	words := map[string]int{"unable to get the page. error code=266": 0, "failed to get page": 0}
	for offset := int64(0); offset < int64(len(writeTestBytes(t, r))); offset += checkTestPageSize {
		for _, which := range []checkStatement{checkQuick, checkWhole} {
			flaky := &checkTestFlaky{FS: os.DirFS(fileDir(r)), offset: offset}
			name, system, err := vfs.New(flaky)
			if err != nil {
				t.Fatal(err)
			}
			open := func() *sql.DB {
				db, err := sql.Open(driverName, "file:store.db?mode=ro&vfs="+name)
				if err != nil {
					t.Fatal(err)
				}
				return db
			}
			first, why := checkTestAnswer(open(), which)
			// The checks read no free page but those that list the others.
			if want := map[bool]checkAnswer{true: checkUnsure, false: checkFine}[flaky.failed]; first != want {
				t.Errorf("page %d: with a failed read (%v) %s gives %q (%v), want %q", offset/checkTestPageSize+1, flaky.failed, which, first, why, want)
			}
			for text := range words {
				if why != nil && strings.Contains(why.Error(), text) {
					words[text]++
				}
			}
			if next, err := checkTestAnswer(open(), which); next != checkFine {
				t.Errorf("page %d: on the next try %s gives %q (%v), want fine", offset/checkTestPageSize+1, which, next, err)
			}
			if err := system.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for text, rows := range words {
		if rows == 0 {
			t.Errorf("no failed read gave a row with %q, so this test does not show that one", text)
		}
	}
}

// If a store that another process holds locked were called damaged, this goes red.
func TestCheckOfALockedStore(t *testing.T) {
	if project := os.Getenv(fileChildVar); project != "" {
		if err := (Record{Project: project, Files: store.Files{}}).connect(func(conn *sql.Conn) error {
			if _, err := conn.ExecContext(context.Background(), "BEGIN EXCLUSIVE"); err != nil {
				return err
			}
			fmt.Println(checkTestHolds)
			_, err := io.Copy(io.Discard, os.Stdin)
			return err
		}); err != nil {
			t.Error(err)
		}
		return
	}
	r := checkTestStore(t)
	r.Wait = 20 * time.Millisecond
	child := fileChild(t, r)
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(stdout)
	for lines.Scan() && lines.Text() != checkTestHolds {
	}
	if lines.Text() != checkTestHolds {
		t.Fatalf("the second process never had the lock: %v", child.Wait())
	}
	checkTestWantBoth(t, r, checkUnsure, checkUnsure)
	if err := errors.Join(stdin.Close(), child.Wait()); err != nil {
		t.Errorf("the second process: %v", err)
	}
	checkTestWantBoth(t, r, checkFine, checkFine)
}

// If a store that may not be opened were called damaged, this goes red.
func TestCheckOfAStoreThatMayNotBeOpened(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	r := checkTestStore(t)
	fileChmod(t, r.filePath(), 0)
	checkTestWant(t, r, openRead, checkUnsure, checkUnsure) // a write first sets the file to 0600
}
