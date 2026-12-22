package dirlock

// The mkdir-pid lock (docs/port/locks.tsv): step_lock (bin/lib/lifecycle.sh), rule for rule, on the
// same files, so a bash taker and a Go taker keep each other out. The lock is a folder holding its
// holder's pid in a file named pid. It is tried once and never waited on.
//
// One rule differs from the bash, where bash's is a slip: a pid of 0 or less counts as gone, since the
// store's Alive gives false for it where bash's kill -0 0 signals its own group, so such a lock is
// taken over. No live taker writes one. And a pid file that cannot be written frees the lock again,
// where bash left a folder with no pid that every later take refuses.

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// pidlockFile is the file in the lock folder that holds its holder's pid.
const pidlockFile = "pid"

// TakePid takes the lock folder dir for pid, as step_lock does: it makes dir's parent, then dir. When
// dir is there it reads dir's pid file: one empty or missing (a holder still writing it) or naming a
// pid that runs fails the take; one naming a pid that is gone is taken over, by removing dir and making
// it again, which fails when another taker made it meanwhile. Then it writes pid to dir's pid file.
// A refusal wraps ErrHeld and names dir; any other failure is the os error.
func TakePid(st iface.Store, dir string, pid int) error {
	if err := st.MkdirAll(filepath.Dir(dir)); err != nil {
		return err
	}
	if err := st.MakeDir(dir); err != nil {
		if !pidlockGone(st, dir) {
			return fmt.Errorf("%s: %w", dir, ErrHeld)
		}
		if err := st.RemoveAll(dir); err != nil {
			return err
		}
		if err := st.MakeDir(dir); err != nil {
			return fmt.Errorf("%s: taken by another after its holder had gone: %w", dir, ErrHeld)
		}
	}
	if err := st.WriteLine(filepath.Join(dir, pidlockFile), strconv.Itoa(pid)); err != nil {
		_ = st.RemoveAll(dir)
		return err
	}
	return nil
}

// pidlockGone reports whether the lock at dir names a pid that no longer runs. A pid file that is
// empty or cannot be read is a holder still writing it, as bash's $(cat ... || true) reads it: not
// gone. Text that is no whole number is gone, as bash's kill -0 fails on it.
func pidlockGone(st iface.Store, dir string) bool {
	data, _ := st.ReadFile(filepath.Join(dir, pidlockFile))
	text := strings.TrimRight(string(data), "\n")
	if text == "" {
		return false
	}
	pid, err := strconv.Atoi(text)
	return err != nil || !st.Alive(pid)
}

// ReleasePid lets go of the lock folder dir, removing it and its pid file, as rm -rf does.
func ReleasePid(st iface.Store, dir string) error {
	return st.RemoveAll(dir)
}
