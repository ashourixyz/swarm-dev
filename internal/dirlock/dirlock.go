// Package dirlock is the perl-mkdir lock (docs/port/locks.tsv): a folder made with one mkdir(2), so of
// two takers at once exactly one makes it, and removed to let go. Nothing is written inside it. bash
// takes it with `perl -e 'mkdir shift or exit 1'` every 0.1 s until its wait runs out, and may clear one
// a killed holder left: note_lock (bin/lib/agents.sh), and lead_agents_lock before internal/nextpane took
// it over, remove a lock older than a minute with `find <lock> -maxdepth 0 -mmin +1 -exec rmdir {} \;` before the next try. This is the
// one Go copy of that protocol. Its waits and its clock come from the caller, as internal/clock's.
// Unlike bash's find, the Go removes a stale lock under a folder of its own (StaleSuffix), so two Go
// takers never both hold the lock; a bash taker of the same lock still clears it without one.
package dirlock

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Pause is how long a taker sleeps between tries, as the bash loops' sleep 0.1.
const Pause = 100 * time.Millisecond

// StaleSuffix ends the folder beside a lock that a taker holds while it removes the lock as stale.
// It is not boardlock's .clear, so a lock folder both packages name never shares one.
const StaleSuffix = ".stale"

// ErrHeld is what Take's error wraps when the lock is still there once the wait is over.
var ErrHeld = errors.New("still held")

// Deps is what Take needs from its caller: the store, and the clock it reads and sleeps on, such as
// clock.Real and clock.Sleep.
type Deps struct {
	Store iface.Store
	Now   func() time.Time
	Sleep func(time.Duration)
}

// Lock is one lock folder and how a take waits for it.
type Lock struct {
	// Path is the lock folder. Its parent must be there: Take makes none.
	Path string
	// Wait is how long Take tries for before it gives up.
	Wait time.Duration
	// StaleAfter is the age past which a lock counts as left by a killed holder and is removed
	// before the next try, as find -mmin +1 does for a minute. Zero clears none: the lock is only
	// ever let go of by its holder.
	StaleAfter time.Duration
}

// Take makes l.Path, trying at once and then every Pause until l.Wait has passed. After a try that
// finds the lock there, with l.StaleAfter set, it removes the lock when it is an empty folder whose
// mtime is more than l.StaleAfter ago, and tries again at once; a removal that fails is ignored, as
// find's is, and the take waits on as for a lock that is not stale. It returns nil once it has made the
// folder. It returns an error wrapping ErrHeld and naming l.Path when the wait runs out, and the os
// error at once when the mkdir fails for any reason but the path being there, such as a missing parent.
// Trailing slashes on l.Path are cut first, so the StaleSuffix folder sits beside the lock, never in it.
func Take(d Deps, l Lock) error {
	if trimmed := strings.TrimRight(l.Path, "/"); trimmed != "" {
		l.Path = trimmed
	}
	end := d.Now().Add(l.Wait)
	for {
		err := d.Store.MakeDir(l.Path)
		if err == nil {
			return nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		if l.StaleAfter > 0 && clearStale(d, l) {
			continue
		}
		if !d.Now().Before(end) {
			return heldError(d, l)
		}
		d.Sleep(Pause)
	}
}

// heldError is Take's give-up error, naming l.Path, and its StaleSuffix folder too when the stale
// clear is on and a stale one is there, left by a killed taker, which only a removal by hand clears.
func heldError(d Deps, l Lock) error {
	guard := l.Path + StaleSuffix
	if l.StaleAfter > 0 && stale(d, guard, l.StaleAfter) {
		return fmt.Errorf("%w: %s is still there after %s, and %s, left by a killed taker, stops its stale clear: remove both if no swarm.sh holds them", ErrHeld, l.Path, l.Wait, guard)
	}
	return fmt.Errorf("%w: %s is still there after %s", ErrHeld, l.Path, l.Wait)
}

// Release lets go of the lock path: it removes the folder, as rmdir does, and returns the os error.
// A folder that holds anything is kept.
func Release(st iface.Store, path string) error {
	return st.RemoveDir(path)
}

// clearStale removes l.Path when its mtime, not following a symlink, is more than l.StaleAfter
// before now, and says whether it did. RemoveDir takes only an empty folder, as rmdir does.
// The removal runs under l.Path+StaleSuffix, made with one mkdir, and the age is read again under
// it. So of two takers that both saw the old lock, the second never removes the fresh lock the
// first made after its own removal: it finds the lock young and waits. A taker that cannot make
// the folder removes nothing, and no taker removes another's: any removal of one could take it
// from a taker that made it afresh a moment before, as boardlock's .clear rule says. One left by a
// taker killed while it held it stops the stale clear until it is removed by hand; Take's give-up
// error names it then. An age is all an empty folder says, so a lock its holder lets go of, and
// another taker makes, in the moment between the second look and the removal is removed too, as
// bash's find would remove it: only a holder file, boardlock's protocol, tells the two apart.
func clearStale(d Deps, l Lock) bool {
	if !stale(d, l.Path, l.StaleAfter) {
		return false
	}
	guard := l.Path + StaleSuffix
	if d.Store.MakeDir(guard) != nil {
		return false
	}
	defer func() { _ = d.Store.RemoveDir(guard) }()
	return stale(d, l.Path, l.StaleAfter) && d.Store.RemoveDir(l.Path) == nil
}

// stale says whether path is there with an mtime, not following a symlink, more than after before now.
func stale(d Deps, path string, after time.Duration) bool {
	info, err := d.Store.Lstat(path)
	return err == nil && d.Now().Sub(info.ModTime()) > after
}
