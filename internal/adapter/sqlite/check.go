package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	driver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// checkStatement is one of SQLite's two checks of a whole store. Each stops at the first thing it finds.
type checkStatement string

const (
	// checkQuick does not compare an index with its table. It is for a write, which pays it each time, and for doctor.
	checkQuick checkStatement = "PRAGMA quick_check(1)"
	// checkWhole compares them too, and takes several times as long. It is for a repair.
	checkWhole checkStatement = "PRAGMA integrity_check(1)"
)

// checkAnswer is what a check says of a store.
type checkAnswer string

const (
	checkFine    checkAnswer = "fine"
	checkDamaged checkAnswer = "damaged"
	checkUnsure  checkAnswer = "could not check"
)

// checkHeader starts a row about a page, on a line of its own.
const checkHeader = "*** in database main ***\n"

// checkNoDamage matches a row that is no sure sign of damage: a page that could not be read, which gives
// no error, a row that breaks a CHECK, and an index that holds a float as another version of SQLite rounded it.
var checkNoDamage = regexp.MustCompile(`unable to get the page|failed to get page|^CHECK constraint failed in |^index .* stores an imprecise floating-point value`)

// checkStore runs which on conn and says whether the store is fine. With any other answer the error has
// SQLite's words, in one line. A store that is called damaged is moved aside, so what is not surely damage
// is checkUnsure. On a connection that may not write SQLite checks no CHECK, so a broken one goes unseen.
func checkStore(conn *sql.Conn, which checkStatement) (checkAnswer, error) {
	var row string
	err := conn.QueryRowContext(context.Background(), string(which)).Scan(&row)
	switch {
	case checkMeansDamage(err):
		return checkDamaged, err
	case err != nil:
		return checkUnsure, err
	case row == "ok":
		return checkFine, nil
	}
	// SQLite reports an overwritten page in a row alone, with no error.
	err = errors.New(strings.TrimPrefix(row, checkHeader))
	if checkNoDamage.MatchString(row) {
		return checkUnsure, err
	}
	return checkDamaged, err
}

// checkMeansDamage says whether err, from any statement or from opening the store, means that its file is
// damaged or is no SQLite file.
func checkMeansDamage(err error) bool {
	var failed *driver.Error
	if !errors.As(err, &failed) {
		return false
	}
	code := failed.Code() & primaryCode
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
}
