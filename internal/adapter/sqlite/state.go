package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	driver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// State is what the project's store is.
type State string

// A store that holds a write cut short cannot be read either, but the next write puts it right by itself.
const (
	StateNone     State = "not made yet"
	StateFine     State = "fine"
	StateDamaged  State = "damaged"
	StateNewer    State = "written by a later build"
	StateUnread   State = "cannot be read"
	StateCutShort State = "holds a write that was cut short"
)

// State says what the project's store is, and changes nothing. A fine store has its size in bytes, and a
// damaged one or one that cannot be read has why, in the words stateWords gives. For StateNewer why
// is a *ReleaseError. The number the tables are at is read first, so a later build's store is never called
// damaged by the rules of this one. A store that could not be checked is one that cannot be read.
func (r Record) State() (state State, size int64, why error) {
	files := r.steps
	if files == nil {
		files = stepsBuiltIn
	}
	steps, err := stepsRead(files)
	if err != nil {
		return StateUnread, 0, err
	}
	there, err := r.read(func(conn *sql.Conn) error {
		state, why = stateOf(conn, len(steps), r.Release)
		return nil // read drops SQLite's code for a write that was cut short, which stateFailed needs
	})
	switch {
	case err != nil:
		state, why = stateFailed(err)
		return state, 0, why
	case !there:
		return StateNone, 0, nil
	case state != StateFine:
		return state, 0, why
	}
	info, err := r.fileInfo(File)
	if err != nil {
		return StateUnread, 0, err
	}
	return StateFine, info.Size(), nil
}

// stateOf is the state of the store conn reads, for a binary that knows the numbers 0 to known.
func stateOf(conn *sql.Conn, known int, release string) (State, error) {
	var number int
	if err := conn.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&number); err != nil {
		return stateFailed(err)
	}
	if number > known {
		err := releaseNewer(conn, release)
		if newer := (*ReleaseError)(nil); errors.As(err, &newer) {
			return StateNewer, newer
		}
		return stateFailed(err)
	}
	if number < 0 {
		return StateUnread, fmt.Errorf("its tables are at number %d, and this version knows 0 to %d", number, known)
	}
	switch answer, err := checkStore(conn, checkQuick); answer {
	case checkFine:
		return StateFine, nil
	case checkDamaged:
		return StateDamaged, stateWords(err)
	default:
		return stateFailed(err)
	}
}

// stateFailed is the state of a store that gave err when it was opened or read.
func stateFailed(err error) (State, error) {
	var from *driver.Error
	switch {
	case checkMeansDamage(err):
		return StateDamaged, stateWords(err)
	case errors.As(err, &from) && from.Code() == sqlite3.SQLITE_READONLY_ROLLBACK:
		return StateCutShort, stateWords(err)
	}
	return StateUnread, stateWords(err)
}

// stateWords is err in SQLite's words alone where it gave some, and else without the words of
// iface.ErrRecordUnread, which the state says already. SQLite's error for a damaged store is a fileDamage.
func stateWords(err error) error {
	var from *driver.Error
	switch {
	case checkMeansDamage(err):
		return fileDamage{err}
	case errors.As(err, &from):
		return from
	}
	return errors.New(strings.TrimPrefix(err.Error(), iface.ErrRecordUnread.Error()+": "))
}
