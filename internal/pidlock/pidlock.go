// Package pidlock is the pid-file lock (docs/port/locks.tsv's link-pid rows), rule for rule from
// bin/lib/lifecycle.sh, on the same files, so a Go taker and a bash one keep each other out: pid_lock
// (Take), its two holders lead_holder and upgrade_holder (holders.go), and wait --lead's take-over,
// lead_lock and lead_gone (Lead), and its release, lead_exit's removal (Release). A take writes its
// line to <file>.<pid> and links it into <file>, so no reader sees it half written. The upgrade entry
// (cmd/swarm/upgrade.go) runs Take and UpgradeHolder over cmd/swarm/pid_lock.go's reads, and wait's
// --lead form (cmd/swarm/lead_wait.go) runs Lead and Release, which bash no longer has.
package pidlock

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// pidlockTries is how many times Take tries the reclaim folder before it gives up, as pid_lock's 50.
	pidlockTries = 50
	// pidlockGoneReads is how many holder reads Lead's wait makes before its last, pidlockPause apart:
	// lead_gone's 50, 5 s in all.
	pidlockGoneReads = 50
	// pidlockPause is the sleep between two reclaim tries, and between two of Lead's holder reads, as
	// bash's sleep 0.1.
	pidlockPause = 100 * time.Millisecond
	// pidlockReclaim ends the folder a taker holds while it removes a dead holder's file.
	pidlockReclaim = ".reclaim"
)

// Deps is what the lock needs from its caller.
type Deps struct {
	Store iface.Store
	// MoveNew is iface.Mover's: it links its first path at its second, failing with an error wrapping
	// fs.ErrExist while anything is there, then removes the first.
	MoveNew func(oldpath, newpath string) error
	// Command reads the command line of one process, "" for one that is gone. Its error is for a read
	// that failed or was cut short: LeadHolder names no holder on it, and UpgradeHolder gives it back.
	Command func(pid int) (string, error)
	// Usr1 and Kill send USR1 and KILL to one pid. Lead ignores their errors, as bash's kill ... || true.
	Usr1 func(pid int) error
	Kill func(pid int) error
	// Sleep is clock.Sleep: bash's plain sleep 0.1, which no scale reaches.
	Sleep func(time.Duration)
	// Stderr gets Lead's line naming the run it stops.
	Stderr io.Writer
	// Pid is this run's pid, bash's $$: it names the temp file, and Lead and Release write and match it.
	Pid int
}

// Holder names the live holder of file, or gives "" when none holds it: UpgradeHolder, or LeadHolder
// through holdersLeadTake. Its error says that it could not tell.
type Holder func(d Deps, file string) (string, error)

// Take links a file holding line and a newline into file, as pid_lock does. It gives held, with file
// left as it is, while holder names a live holder. A dead holder's file is removed under
// <file>.reclaim, made with Store.MakeDir, and only while it still holds what was read before its
// holder was found dead: another run may have reclaimed it and linked its own in between, and that one
// is never removed. The reclaim folder is tried pidlockTries times, pidlockPause apart. An error is
// never held: `cannot write <tmp>` when the folder or the temp file cannot be made, `cannot write
// <file>` when the link fails with nothing at file, holder's own when it cannot tell, with file left as
// it is, and `<file>.reclaim stays; remove it if nothing
// holds <file>` once the tries run out. The temp file, <file>.<Pid>, is removed on every path.
func Take(d Deps, file, line string, holder Holder) (held bool, err error) {
	tmp := file + "." + strconv.Itoa(d.Pid)
	defer func() { _ = d.Store.Remove(tmp) }()
	if d.Store.MkdirAll(filepath.Dir(file)) != nil || d.Store.WriteFile(tmp, []byte(line+"\n")) != nil {
		return false, errors.New("cannot write " + tmp)
	}
	reclaim := file + pidlockReclaim
	for tries := 0; ; {
		if pidlockLinked(d, tmp, file) {
			return false, nil
		}
		if _, err := d.Store.Stat(file); err != nil {
			return false, errors.New("cannot write " + file)
		}
		stale := pidlockRead(d, file)
		if h, err := holder(d, file); err != nil || h != "" {
			return err == nil, err
		}
		if d.Store.MakeDir(reclaim) == nil {
			if stale != "" && pidlockRead(d, file) == stale {
				_ = d.Store.Remove(file)
			}
			_ = d.Store.RemoveDir(reclaim)
			continue
		}
		if tries++; tries >= pidlockTries {
			return false, fmt.Errorf("%s stays; remove it if nothing holds %s", reclaim, file)
		}
		d.Sleep(pidlockPause)
	}
}

// pidlockLinked moves tmp into file with MoveNew and reports whether file now holds it. A move whose
// link went through but whose removal of tmp failed counts, as pid_lock's ln succeeds and its rm -f
// ignores its failure; Take's own removal tries tmp again. The link went through when tmp and file are
// one inode. An error wrapping fs.ErrExist is a link refused, so it asks no further.
func pidlockLinked(d Deps, tmp, file string) bool {
	err := d.MoveNew(tmp, file)
	if err == nil {
		return true
	}
	if errors.Is(err, fs.ErrExist) {
		return false
	}
	a, errA := d.Store.Inode(tmp)
	b, errB := d.Store.Inode(file)
	return errA == nil && errB == nil && a == b
}

// pidlockRead is file's text as $(cat <file> 2>/dev/null) gives it: its trailing newlines cut, and
// empty when the read fails.
func pidlockRead(d Deps, file string) string {
	data, err := d.Store.ReadFile(file)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(data), "\n")
}

// Lead makes this run the one wait --lead, holding file with its Pid, as lead_lock does. While Take
// finds a live holder (LeadHolder) it says so on Stderr, sends that pid USR1, and waits up to 5 s for it
// to go (pidlockGone); one still there is in a slow read that holds its trap back, and gets KILL, but
// only while the same pid still holds the file, since the pid may have gone to another run meanwhile.
// One still there 5 s after that is the error `wait --lead: the earlier run (pid N) did not stop`.
// Take's own errors come back as they are.
func Lead(d Deps, file string) error {
	for {
		held, err := Take(d, file, strconv.Itoa(d.Pid), holdersLeadTake)
		if err != nil || !held {
			return err
		}
		pid := LeadHolder(d, file)
		if pid == "" {
			continue
		}
		_, _ = fmt.Fprintf(d.Stderr, "swarm: wait --lead: stopping the earlier run (pid %s); this one watches now\n", pid)
		n, _ := strconv.Atoi(pid) // LeadHolder names only a pid Atoi reads
		_ = d.Usr1(n)
		if pidlockGone(d, file) {
			continue
		}
		if LeadHolder(d, file) == pid {
			_ = d.Kill(n)
		}
		if !pidlockGone(d, file) {
			return fmt.Errorf("wait --lead: the earlier run (pid %s) did not stop", pid)
		}
	}
}

// pidlockGone reports whether file names no live wait --lead within 5 s, as lead_gone does: a holder
// read every pidlockPause, pidlockGoneReads of them, then a last one.
func pidlockGone(d Deps, file string) bool {
	for range pidlockGoneReads {
		if LeadHolder(d, file) == "" {
			return true
		}
		d.Sleep(pidlockPause)
	}
	return LeadHolder(d, file) == ""
}

// Release removes file while it names this run's Pid, as lead_exit does; a file naming another run,
// such as a newer one that took over, stays. The error is the removal's.
func Release(d Deps, file string) error {
	if pidlockRead(d, file) != strconv.Itoa(d.Pid) {
		return nil
	}
	return d.Store.Remove(file)
}
