package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// copySound is the one row SQLite's check gives for a store with nothing wrong in it.
const copySound = "ok"

// CopyTo writes a whole copy of the store to path, an absolute path where nothing is yet, and reports
// whether there is a store. With none it makes nothing. SQLite makes the copy from one state of the store,
// its tables' number too, and a write waits while it runs. The copy is at fileMode, as SQLite fills the
// empty file made for it. A copy that fails leaves no file of its own. Its error wraps
// iface.ErrRecordUnread when the store could not be read or is damaged, and not when the copy itself
// failed, such as on a full disk.
func (r Record) CopyTo(path string) (there bool, err error) {
	var made bool
	var own error // the copy's own error, which read would call the store's
	there, err = r.read(func(conn *sql.Conn) error {
		if own = createStoreFile(path); own != nil {
			return own
		}
		made = true
		_, copyErr := conn.ExecContext(context.Background(), "VACUUM INTO ?", path)
		// SQLite copies some damaged pages with no error, and its error does not say which file failed.
		if err := copyCheck(conn); err != nil {
			return err
		}
		own = copyErr
		return own
	})
	if own != nil {
		err = own
	}
	if err == nil {
		return there, nil
	}
	if made {
		err = errors.Join(err, r.Files.Remove(path))
	}
	return there, fmt.Errorf("copy %s to %s: %w", File, path, err)
}

// copyCheck is the error of a store that conn cannot read, or that SQLite's own check finds damaged.
func copyCheck(conn *sql.Conn) error {
	var found string
	if err := conn.QueryRowContext(context.Background(), "PRAGMA quick_check(1)").Scan(&found); err != nil {
		return err
	}
	if found != copySound {
		return fmt.Errorf("it is damaged: %s", found)
	}
	return nil
}
