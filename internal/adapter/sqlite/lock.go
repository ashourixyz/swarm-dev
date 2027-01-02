package sqlite

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// lockFile is the store's lock, as a path from the project's root. Every write holds it shared, and a call
// that moves the store's file holds it alone. It is empty, and nothing deletes it: a process that made it
// again would hold another lock than one that has the old file open.
const lockFile = ".swarm/store.lock"

// lockPoll is how long lockTake sleeps between two tries.
const lockPoll = 10 * time.Millisecond

// lockLimited is r with the time its waits end, Wait from now. It leaves a limit that is set as it is, so
// every wait of one write shares the first.
func (r Record) lockLimited() Record {
	if r.until.IsZero() {
		r.until = clock.Real().Add(cmp.Or(r.Wait, lockWait))
	}
	return r
}

// lockLeft is what is left of r's limit, 0 once it has passed.
func (r Record) lockLeft() time.Duration { return max(0, r.until.Sub(clock.Real())) }

// lockBusy is the error of a wait that r's limit ended.
func (r Record) lockBusy() error {
	return fmt.Errorf("%w: waited %s for the lock", iface.ErrRecordBusy, cmp.Or(r.Wait, lockWait))
}

// lockTake takes the store's lock, shared for how syscall.LOCK_SH and alone for syscall.LOCK_EX, and gives
// the function that frees it. It makes .swarm/ and the lock file when they are missing, and nothing in the
// project that fileForbidVar names. It tries at least once, and a lock that is not free within r's limit
// gives iface.ErrRecordBusy. The lock is the kernel's: it has no age, and ends with the process that holds it.
func (r Record) lockTake(how int) (free func(), err error) {
	r = r.lockLimited()
	if err := r.fileAllowed(); err != nil {
		return nil, err
	}
	path := filepath.Join(r.Project, lockFile)
	if err := r.Files.MkdirAll(filepath.Dir(path)); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, err
	}
	for {
		switch err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB); {
		case err == nil:
			return func() {
				// The close alone would leave the lock to a child that this process is just forking.
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		case !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR):
			return nil, errors.Join(fmt.Errorf("lock %s: %w", lockFile, err), f.Close())
		case r.lockLeft() == 0:
			return nil, errors.Join(r.lockBusy(), f.Close())
		}
		clock.Sleep(min(lockPoll, r.lockLeft()))
	}
}
