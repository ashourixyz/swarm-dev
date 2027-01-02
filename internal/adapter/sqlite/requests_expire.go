package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/redscaresu/swarm-dev/internal/requests"
)

// requestsKept is how long a request stays in the store once it is done or dropped.
const requestsKept = 30 * 24 * time.Hour

// RequestsExpire deletes each request that ended requestsKept or longer before now, and gives how many. An
// open request stays, however old it is. It reads first, and with nothing to delete it writes nothing and
// makes no store. A damaged store is an error, also where the damage is in no request: write would move the
// whole store aside, which is no work for a removal that nobody asked for.
func (r Record) RequestsExpire(now time.Time) (removed int64, err error) {
	last := now.Add(-requestsKept)
	all, err := r.Requests()
	if err != nil {
		return 0, err
	}
	if !slices.ContainsFunc(all, func(q requests.Request) bool { return q.End != "" && !q.Ended.After(last) }) {
		return 0, nil
	}
	if state, _, why := r.State(); state == StateDamaged {
		return 0, fmt.Errorf("%s is damaged: %w", File, why)
	}
	err = r.write(func(conn *sql.Conn) error {
		// An open request's ended is NULL, which no comparison matches.
		done, err := conn.ExecContext(context.Background(), "DELETE FROM requests WHERE ended <= ?", last.UnixMilli())
		if err != nil {
			return err
		}
		removed, err = done.RowsAffected()
		return err
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}
