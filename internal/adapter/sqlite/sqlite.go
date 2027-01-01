// Package sqlite is the one implementation of iface.Record: the project's store, a SQLite file that the
// driver modernc.org/sqlite reads and writes in this process. cmd/swarm alone may link it
// (TestLinkedModules in internal/layers).
package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"modernc.org/sqlite" // registers driverName
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// File is the store, as a path from the project's root.
const File = ".swarm/store.db"

// driverName is the name modernc.org/sqlite registers itself under.
const driverName = "sqlite"

// lockWait is how long a connection waits for a lock that another holds.
const lockWait = 5 * time.Second

// primaryCode masks the primary code out of one of SQLite's extended error codes.
const primaryCode = 0xff

// Record is the store of one project. A Record holds no connection: each call opens its own and closes it.
type Record struct {
	Project string        // the project's root, an absolute path
	Files   iface.Store   // reads files, such as whether the store is there
	Wait    time.Duration // how long a connection waits for a lock; 0 is lockWait
	Notices io.Writer     // gets a line for the user when a call changes more than it was asked to
	steps   fs.FS         // holds stepsDir; nil is stepsBuiltIn, and a test gives its own
}

var _ iface.Record = Record{}

// Tables reads the number the store's tables are at. It makes no store.
func (r Record) Tables() (number int, there bool, err error) {
	there, err = r.read(func(conn *sql.Conn) error {
		return conn.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&number)
	})
	if err != nil {
		return 0, false, fmt.Errorf("read the number the tables of %s are at: %w", File, err)
	}
	return number, there, nil
}

// open gives the project's store, as yet with no connection to it. Every connection it makes has the one
// connection string made here. The path is a URI's, which net/url escapes, so a ?, # or % in a folder's
// name is part of the path.
func (r Record) open() (*sql.DB, error) {
	wait := r.Wait
	if wait == 0 {
		wait = lockWait
	}
	uri := url.URL{
		Scheme:   "file",
		Path:     filepath.Join(r.Project, File),
		RawQuery: url.Values{"_busy_timeout": {strconv.FormatInt(wait.Milliseconds(), 10)}}.Encode(),
	}
	return sql.Open(driverName, uri.String())
}

// read runs do on a connection to the store, and reports whether there is one. With no store it runs
// nothing.
func (r Record) read(do func(*sql.Conn) error) (there bool, err error) {
	switch _, err := r.Files.Stat(filepath.Join(r.Project, File)); {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	}
	return true, r.connect(do)
}

// write runs do in one transaction on a connection to the store, which SQLite makes when it is missing.
// The transaction first brings the store's tables up to this binary's steps, so the tables and do's rows
// land together or not at all, and a store it moved on from an older number gets a line in Notices.
// An error from do stores nothing, and is returned as it is: SQLite rolls back a transaction that is
// still open when its connection closes. A lock that is not free in time gives iface.ErrRecordBusy.
func (r Record) write(do func(*sql.Conn) error) error {
	files := r.steps
	if files == nil {
		files = stepsBuiltIn
	}
	steps, err := stepsRead(files)
	if err != nil {
		return err
	}
	return r.connect(func(conn *sql.Conn) error {
		// IMMEDIATE takes the write lock before the number is read, so no other write can run the same steps.
		if err := r.writeLocked(conn, "BEGIN IMMEDIATE"); err != nil {
			return err
		}
		from, err := stepsRun(conn, steps)
		if err != nil {
			return err
		}
		if err := do(conn); err != nil {
			return err
		}
		if err := r.writeLocked(conn, "COMMIT"); err != nil {
			return err
		}
		if from > 0 && from < len(steps) && r.Notices != nil {
			// The rows are stored by now, so a line that cannot be written is no failure of the write.
			_, _ = fmt.Fprintf(r.Notices, "store: updated the tables of %s from %d to %d\n", File, from, len(steps))
		}
		return nil
	})
}

// writeLocked runs statement, which waits for a lock: BEGIN IMMEDIATE for another write to end, and COMMIT
// for each read under way.
func (r Record) writeLocked(conn *sql.Conn, statement string) error {
	_, err := conn.ExecContext(context.Background(), statement)
	var failed *sqlite.Error
	if errors.As(err, &failed) && failed.Code()&primaryCode == sqlite3.SQLITE_BUSY {
		return fmt.Errorf("%w: waited %s for the lock", iface.ErrRecordBusy, cmp.Or(r.Wait, lockWait))
	}
	return err
}

// connect runs do on one connection to the store, then closes it.
func (r Record) connect(do func(*sql.Conn) error) (err error) {
	db, err := r.open()
	if err != nil {
		return fmt.Errorf("open %s: %w", File, err)
	}
	defer func() {
		if closeErr := db.Close(); err == nil {
			err = closeErr
		}
	}()
	conn, err := db.Conn(context.Background())
	if err != nil {
		return fmt.Errorf("open %s: %w", File, err)
	}
	defer func() {
		if closeErr := conn.Close(); err == nil {
			err = closeErr
		}
	}()
	return do(conn)
}
