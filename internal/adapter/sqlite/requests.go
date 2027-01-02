package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/redscaresu/swarm-dev/internal/requests"
)

// RequestAdd records a request that the user made at opened, and gives its id. It makes the store when there
// is none. It refuses a line that requests.LineError refuses, and then stores nothing.
func (r Record) RequestAdd(line string, standing bool, opened time.Time) (id int64, err error) {
	if err := requests.LineError(line); err != nil {
		return 0, err
	}
	err = r.write(func(conn *sql.Conn) error {
		added, err := conn.ExecContext(context.Background(), "INSERT INTO requests (line, owner, standing, opened) VALUES (?, ?, ?, ?)",
			line, requests.OwnerLead, standing, opened.UnixMilli())
		if err != nil {
			return err
		}
		id, err = added.LastInsertId()
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// Requests gives every request in the store, the ended ones too, by id. It changes nothing. With no store, or
// one whose tables are at number 0, which has no requests yet, it gives none. For a store that a later build
// wrote the error is a *ReleaseError, and any other wraps iface.ErrRecordUnread.
func (r Record) Requests() (all []requests.Request, err error) {
	steps, err := stepsRead(cmp.Or[fs.FS](r.steps, stepsBuiltIn))
	if err != nil {
		return nil, err
	}
	var newer *ReleaseError // kept apart, as read puts the words of a store that cannot be read before an error
	_, err = r.read(func(conn *sql.Conn) error {
		var number int
		if err := conn.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&number); err != nil {
			return err
		}
		switch {
		case number > len(steps):
			if err := releaseNewer(conn, r.Release); !errors.As(err, &newer) {
				return err
			}
			return nil
		case number < 0:
			return fmt.Errorf("its tables are at number %d, and this version knows 0 to %d", number, len(steps))
		case number == 0:
			return nil
		}
		all, err = requestsRows(conn)
		return err
	})
	switch {
	case err != nil:
		return nil, err
	case newer != nil:
		newer.Read = true
		return nil, newer
	}
	return all, nil
}

// errRequestsRow is the error of a row whose columns hold what no request does, as in a damaged store.
var errRequestsRow = errors.New("a row of its requests cannot be read")

// requestsRows is every row of the table requests.
func requestsRows(conn *sql.Conn) (all []requests.Request, err error) {
	rows, err := conn.QueryContext(context.Background(), "SELECT id, line, owner, standing, opened, points, points_to, pointed, ended, end FROM requests ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() // rows.Err has what went wrong
	for rows.Next() {
		var q requests.Request
		var opened, pointed, ended sql.NullInt64
		var points, pointsTo, end sql.NullString
		if err := rows.Scan(&q.ID, &q.Line, &q.Owner, &q.Standing, &opened, &points, &pointsTo, &pointed, &ended, &end); err != nil {
			return nil, errRequestsRow // never err, which quotes the value, and that can be the words of a request
		}
		q.Opened, q.Pointed, q.Ended = requestsTime(opened), requestsTime(pointed), requestsTime(ended)
		q.Points, q.PointsTo, q.End = requests.Kind(points.String), pointsTo.String, requests.End(end.String)
		all = append(all, q)
	}
	return all, rows.Err()
}

// RequestEnd ends q, an open request as Requests gave it, as end at the time at. It never makes the store. It
// refuses requests.Done for a request that points to nothing and for a standing one. When q has changed since
// it was read, or is gone, it stores nothing and gives requestsChanged.
func (r Record) RequestEnd(q requests.Request, end requests.End, at time.Time) error {
	if end == requests.Done && (q.Standing || q.Points == "") {
		return fmt.Errorf("request %d is a standing one or points to nothing, so it cannot be done; nothing was stored", q.ID)
	}
	all, err := r.Requests()
	if newer := (*ReleaseError)(nil); errors.As(err, &newer) {
		newer.Read = false
		return newer
	}
	// Any other failed read goes on to the write, which repairs the store or says why it cannot be written.
	if err == nil && !slices.ContainsFunc(all, func(now requests.Request) bool { return now.ID == q.ID && now.End == "" }) {
		return requestsChanged(q)
	}
	return r.requestsChange(q, true, "UPDATE requests SET ended = ?, end = ?", at.UnixMilli(), string(end))
}

// requestsChange runs statement, an UPDATE or a DELETE with no WHERE, on the row of q, a request as it was
// read. Every change to one request goes through it. It matches what q was and not its id alone: another
// process may have changed the request since, or a repair may have given its id to another, which can even be
// of the same millisecond. With open it matches an open request only. When it did not change one row it stores nothing and gives requestsChanged.
func (r Record) requestsChange(q requests.Request, open bool, statement string, args ...any) error {
	statement += " WHERE id IS ? AND line IS ? AND standing IS ? AND opened IS ? AND points IS ? AND points_to IS ? AND pointed IS ?"
	if open {
		statement += " AND ended IS NULL"
	}
	args = slices.Concat(args, []any{q.ID, q.Line, q.Standing, q.Opened.UnixMilli(), requestsText(string(q.Points)), requestsText(q.PointsTo), requestsMillis(q.Pointed)})
	return r.write(func(conn *sql.Conn) error {
		done, err := conn.ExecContext(context.Background(), statement, args...)
		if err != nil {
			return err
		}
		if rows, err := done.RowsAffected(); err != nil || rows != 1 {
			return cmp.Or(err, requestsChanged(q))
		}
		return nil
	})
}

// requestsChanged is the error of a change to q that found no row which is still as q was read.
func requestsChanged(q requests.Request) error {
	return fmt.Errorf("request %d changed or is not there; nothing was stored", q.ID)
}

// requestsText is text as the store holds it, NULL for "".
func requestsText(text string) sql.NullString {
	return sql.NullString{String: text, Valid: text != ""}
}

// requestsMillis is at as the store holds it, NULL for no time.
func requestsMillis(at time.Time) sql.NullInt64 {
	return sql.NullInt64{Int64: at.UnixMilli(), Valid: !at.IsZero()}
}

// requestsTime is the time the store holds as millis, the zero time for NULL.
func requestsTime(millis sql.NullInt64) time.Time {
	if !millis.Valid {
		return time.Time{}
	}
	return time.UnixMilli(millis.Int64)
}
