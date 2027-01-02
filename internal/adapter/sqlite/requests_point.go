package sqlite

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/requests"
)

// RequestPoint points q, an open request as Requests gave it, at the story, epic or PR to at the time at. It
// stores those three and nothing of how the item stands. A request that is pointed already is pointed anew.
// When q has changed since it was read, or is gone, it stores nothing and gives requestsChanged.
func (r Record) RequestPoint(q requests.Request, kind requests.Kind, to string, at time.Time) error {
	return r.requestsChange(q, true, "UPDATE requests SET points = ?, points_to = ?, pointed = ?", string(kind), to, at.UnixMilli())
}

// RequestForget deletes q, a request as Requests gave it, whether it is open or has ended. Its line is then in
// no file of the store, as open has SQLite overwrite what is deleted. When q has changed since it was read, or
// is gone, it deletes nothing and gives requestsChanged.
func (r Record) RequestForget(q requests.Request) error {
	return r.requestsChange(q, q.End == "", "DELETE FROM requests") // one that has ended changes no more
}
