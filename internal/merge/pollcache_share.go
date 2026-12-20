package merge

import (
	"context"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Share is a read through the poll cache that a caller in another package can use: the folder
// Dir, through Store, and the oldest entry it takes, Age seconds. A Dir of "" or an Age of 0 is off.
// A lock it takes holds Pid, and a wait on another reader's lock pauses with Pause, which must
// sleep unscaled, as the command form's does. With the cache on, Store, Pause and Pid are required:
// a nil Store or Pause panics, and a Pid of 0 reads to other readers as a lock still being written,
// which they wait on for Age. Now is the clock an entry's age runs on, clock.Real
// when nil. Its form, key, entry file, lock and prune are the command form's (PollCache), so an
// entry that form wrote for an argv is the one Read takes for that argv.
type Share struct {
	Store iface.Store
	Dir   string
	Age   int
	Pid   int
	Pause func(time.Duration)
	Now   func() time.Time
}

// Read returns gh's output for argv, as pollThrough gives it with no output filter: an entry of
// argv's form under Age old, or else fetch's, kept when fetch returns no error. With the cache off
// it calls fetch and writes nothing. Once ctx ends, the next look returns an error that wraps ctx's
// cause and fetches nothing, so the caller's bound also ends a wait on another reader's lock.
func (s Share) Read(ctx context.Context, argv []string, fetch func() (string, error)) (string, error) {
	on := pollOn{}
	if s.Dir != "" && s.Age > 0 {
		now := s.Now
		if now == nil {
			now = clock.Real
		}
		// No age file: a Share's caller has no wait-pr to shorten its pause, so it notes no took line.
		on = pollOn{c: &pollCache{st: s.Store, dir: s.Dir, now: now}, maxAge: s.Age, pause: s.Pause, pid: s.Pid}
	}
	read := pollRead{argv: argv, fetch: fetch}
	return pollThrough(ctx, on, read, func(out string) (string, error) { return out, nil })
}
