// Package sqlite is the one implementation of iface.Record: the project's store, a SQLite file that the
// driver modernc.org/sqlite reads and writes in this process. cmd/swarm alone may link it
// (TestLinkedModules in internal/layers).
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"strconv"
	"syscall"
	"time"

	"modernc.org/sqlite" // registers driverName
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// File is the store, as a path from the project's root.
const File = ".swarm/store.db"

// driverName is the name modernc.org/sqlite registers itself under.
const driverName = "sqlite"

// lockWait is how long a read, or all of one write, waits for locks that others hold.
const lockWait = 5 * time.Second

// primaryCode masks the primary code out of one of SQLite's extended error codes.
const primaryCode = 0xff

// Record is the store of one project. A Record holds no connection: each call opens its own and closes it.
type Record struct {
	Project string        // the project's root, an absolute path
	Files   iface.Store   // reads files, such as whether the store is there
	Wait    time.Duration // how long a read, or all of one write, waits for locks; 0 is lockWait
	Notices io.Writer     // gets a line for the user when a call changes more than it was asked to
	Release string        // this binary's release, x.y.z; a write that changes the tables fails without it
	steps   fs.FS         // holds stepsDir; nil is stepsBuiltIn, and a test gives its own
	until   time.Time     // when the waits of the write under way end; lockLimited sets it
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

// openMode is what a connection may do, as the mode parameter of SQLite's URI. Neither makes a file.
type openMode string

const (
	openRead  openMode = "ro"
	openWrite openMode = "rw"
)

// open gives the project's store, as yet with no connection to it. It refuses the project that
// fileForbidVar names, and for a write it first makes the store's file private. Every connection it makes
// has the one connection string made here. The path is a URI's, which net/url escapes, so a ?, # or % in
// a folder's name is part of the path. It must be a URI: with a plain file name SQLite ignores mode, and
// makes the file.
func (r Record) open(mode openMode) (*sql.DB, error) {
	if err := r.fileAllowed(); err != nil {
		return nil, err
	}
	if mode == openWrite {
		if err := r.filePrivate(); err != nil {
			return nil, fmt.Errorf("make %s private: %w", File, err)
		}
	}
	wait := r.Wait
	if wait == 0 {
		wait = lockWait
	}
	uri := url.URL{
		Scheme: "file",
		Path:   r.filePath(),
		RawQuery: url.Values{
			"mode":          {string(mode)},
			"_busy_timeout": {strconv.FormatInt(wait.Milliseconds(), 10)},
			"_pragma":       {"secure_delete(1)"}, // overwrites what is deleted, which SQLite leaves in the file
		}.Encode(),
	}
	db, err := sql.Open(driverName, uri.String())
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", File, err)
	}
	return db, nil
}

// read runs do on a connection that can change nothing, and reports whether there is a store. With none
// it runs nothing. A file of 0 bytes is none: a first write that was cut short leaves one. The error of a
// read that fails, do's own too, wraps iface.ErrRecordUnread.
func (r Record) read(do func(*sql.Conn) error) (there bool, err error) {
	db, err := r.open(openRead)
	if err != nil {
		return false, err
	}
	switch info, err := r.fileInfo(File); {
	case errors.Is(err, fs.ErrNotExist), err == nil && info.Size() == 0:
		return false, db.Close()
	case err != nil:
		return false, errors.Join(fileUnread(err), db.Close())
	}
	if err := sqliteRun(db, do); err != nil {
		return true, fileUnread(err)
	}
	return true, nil
}

// write runs do in one transaction on a connection to the store, which it makes when there is none.
// The transaction first brings the store's tables up to this binary's steps, so the tables and do's rows
// land together or not at all, and a store it moved on from an older number gets a line in Notices.
// An error from do stores nothing, and is returned as it is, but for a full disk's, which sqliteFull puts
// in plain words: SQLite rolls back a transaction that is still open when its connection closes. A lock
// that is not free in time gives iface.ErrRecordBusy.
// The waits for the store's lock, for BEGIN and for COMMIT share the one limit, Wait.
func (r Record) write(do func(*sql.Conn) error) error {
	r = r.lockLimited()
	files := r.steps
	if files == nil {
		files = stepsBuiltIn
	}
	steps, err := stepsRead(files)
	if err != nil {
		return err
	}
	return sqliteFull(r.connect(func(conn *sql.Conn) error {
		// IMMEDIATE takes the write lock before the number is read, so no other write can run the same steps.
		if err := r.writeLocked(conn, "BEGIN IMMEDIATE"); err != nil {
			return err
		}
		from, err := stepsRun(conn, steps, r.Release)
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
	}))
}

// sqliteFull is err, the error of a whole write, and says in plain words when SQLite found the disk full.
func sqliteFull(err error) error {
	var failed *sqlite.Error
	if errors.As(err, &failed) && failed.Code()&primaryCode == sqlite3.SQLITE_FULL {
		return fmt.Errorf("the disk is full, and nothing was stored: %w", err)
	}
	return err
}

// writeLocked runs statement, which waits for a lock: BEGIN IMMEDIATE for another write to end, and COMMIT
// for each read under way. It waits for what is left of r's limit.
func (r Record) writeLocked(conn *sql.Conn, statement string) error {
	if _, err := conn.ExecContext(context.Background(), fmt.Sprintf("PRAGMA busy_timeout = %d", r.lockLeft().Milliseconds())); err != nil {
		return err
	}
	_, err := conn.ExecContext(context.Background(), statement)
	var failed *sqlite.Error
	if errors.As(err, &failed) && failed.Code()&primaryCode == sqlite3.SQLITE_BUSY {
		return r.lockBusy()
	}
	return err
}

// connect runs do on one connection to the store, then closes it. It holds the store's lock shared from
// before the open until after the close, so no process moves the file under an open connection.
// The connection can write, so it makes the store's file when there is none.
func (r Record) connect(do func(*sql.Conn) error) error {
	free, err := r.lockTake(syscall.LOCK_SH)
	if err != nil {
		return err
	}
	defer free()
	db, err := r.open(openWrite)
	if err != nil {
		return err
	}
	return sqliteRun(db, do)
}

// sqliteRun runs do on one connection to db, then closes both.
func sqliteRun(db *sql.DB, do func(*sql.Conn) error) (err error) {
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
