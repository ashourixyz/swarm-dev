// Package boardlock is the lock bash's state_lock and state_unlock (bin/lib/board.sh) take and let go
// of, through the binary's _board-lock: a board item's state, agents.tsv, a reconcile and a fix-main
// run each take one. The lock is a folder made with mkdir(2), so one writer holds it, with a holder
// file in it naming the swarm.sh process that holds it, its command and when it took it. A waiter breaks a lock
// that its holder left behind, under a .clear folder so two waiters never break one lock twice, and
// says so. A lock whose holder runs is never broken, however old, and only its holder lets go of it.
// No waiter removes another's .clear, as lifecycle.sh's pid_lock never breaks its .reclaim: any
// removal of one by a waiter could take it from a waiter that made it afresh a moment before.
package boardlock

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// HolderName is the holder file in the lock folder: one line, "<pid> <time taken, RFC 3339 UTC>
	// <command>", the command being the holder's swarm.sh subcommand and arguments, or none.
	HolderName = "holder"
	// ClearSuffix ends the folder beside a lock that the one waiter breaking it makes first, as
	// merge_lock_clear's <lock>.clear (bin/lib/merge.sh).
	ClearSuffix = ".clear"
	// OwnerName is the file in a .clear folder naming the process breaking the lock, as a holder file
	// does, with no command.
	OwnerName = "owner"
	// Pause is how long a waiter sleeps between tries, as state_lock's sleep 0.1 did.
	Pause = 100 * time.Millisecond
	// ClearLeft is the age at which a .clear folder with no owner file counts as left by a waiter that
	// died between its mkdir and its owner write, a moment apart (MERGE_LOCK_PIDLESS, merge's age for
	// its own .clear). LeftClear names such a folder, and one whose owner no longer runs.
	ClearLeft = 10 * time.Second
	// MinAge is the youngest a lock with no holder file can be and still count as left behind,
	// whatever the wait: a taker writes its holder file a moment after its mkdir.
	MinAge = time.Second
	// MaxCommand is the most bytes of the holder's command a holder file keeps: enough to name a
	// subcommand and its arguments, and no more for a long one.
	MaxCommand = 200
)

// ErrHeld is Take's error when the lock is still held once the wait is over.
var ErrHeld = errors.New("still held")

// ErrNotHolder is Release's error when the lock's holder file does not name the pid letting go.
var ErrNotHolder = errors.New("not this holder's lock")

// Deps is what Take needs from its caller.
type Deps struct {
	Store iface.Store
	Now   func() time.Time
	Sleep func(time.Duration)
	// Pid is the process the lock is taken for: the swarm.sh that runs _board-lock (bash's $$, which
	// its subshells share), so the lock counts as held while that process runs.
	Pid int
	// Command is that swarm.sh's subcommand and arguments, which the holder file keeps (Holding cuts
	// it), so a lock its holder left names who left it.
	Command string
	// Self is the process that runs Take, which a .clear's owner file names while it breaks a lock.
	Self int
	// Broke is told of each stale lock Take breaks, after the break: its folder, and the pid and
	// command its holder file named, 0 and "" when it had none.
	Broke func(dir string, pid int, command string)
}

// Take takes the lock dir for d.Pid, trying every Pause until wait has passed, and at least once. It
// makes dir with one mkdir(2), then writes the holder file in it, made only where none is; when
// that write fails it removes dir again and returns the error. While another holds dir, each try
// breaks it when its holder left it (stale) and tries again at once. It returns ErrHeld when dir is
// still held once wait has passed, and the error of a mkdir that failed for any reason but dir
// being there, such as a parent that is missing.
func Take(d Deps, dir string, wait time.Duration) error {
	end := d.Now().Add(wait)
	for {
		err := d.Store.MakeDir(dir)
		if err == nil {
			return hold(d, dir)
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		if breakStale(d, dir, wait) {
			continue
		}
		if !d.Now().Before(end) {
			return ErrHeld
		}
		d.Sleep(Pause)
	}
}

// Release lets go of the lock dir that pid holds: it removes the holder file, then the folder. Only
// while the holder file names pid, so a second release, or one that runs after the lock was broken
// and taken afresh, removes nothing of another's; it then returns an error wrapping ErrNotHolder, as
// it does when there is no holder file. It fails too, leaving the folder, when the folder holds
// anything else.
func Release(st iface.Store, dir string, pid int) error {
	h, ok := readLine(st, holderPath(dir))
	if !ok {
		return fmt.Errorf("%s cannot be read", holderPath(dir))
	}
	if !h.found || h.pid != pid {
		return fmt.Errorf("%w: %s %s", ErrNotHolder, dir, h.says())
	}
	if err := st.Remove(holderPath(dir)); err != nil {
		return err
	}
	return st.RemoveDir(dir)
}

// hold writes the holder file in dir, which this take just made, and removes dir again when it
// cannot.
func hold(d Deps, dir string) error {
	if err := d.Store.CreateExclusive(holderPath(dir), d.line(d.Pid, Holding(d.Command))); err != nil {
		_ = d.Store.RemoveDir(dir)
		return err
	}
	return nil
}

// line is a holder or owner file's content for pid and command (none for an owner file), taken now.
func (d Deps) line(pid int, command string) []byte {
	l := strconv.Itoa(pid) + " " + d.Now().UTC().Format(time.RFC3339)
	if command != "" {
		l += " " + command
	}
	return []byte(l + "\n")
}

// Holding is command as a holder file keeps it: its runs of whitespace, newlines and tabs among them,
// one space each, and at most MaxCommand bytes, a cut rune dropped.
func Holding(command string) string {
	c := strings.Join(strings.Fields(command), " ")
	if len(c) > MaxCommand {
		c = strings.ToValidUTF8(c[:MaxCommand], "")
	}
	return c
}

// holder is what a look at a holder or owner file found.
type holder struct {
	raw     []byte // the file's bytes, nil when there is none
	found   bool   // the file is there
	pid     int    // the pid on its line, 0 when it names none (being written, or not a holder line)
	command string // the command after its pid and time, "" for none
}

// says is what the file named, for an error.
func (h holder) says() string {
	switch {
	case !h.found:
		return "has no holder file"
	case h.pid == 0:
		return "has a holder file that names no pid"
	}
	return "is held by pid " + strconv.Itoa(h.pid)
}

// readLine reads a holder or owner file. ok is false when the read failed for any reason but the file
// being gone, so the caller breaks nothing on a read it could not make.
func readLine(st iface.Store, path string) (h holder, ok bool) {
	data, err := st.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return holder{}, true
	}
	if err != nil {
		return holder{}, false
	}
	h = holder{raw: data, found: true}
	f := strings.Fields(string(data))
	if len(f) > 0 {
		if pid, err := strconv.Atoi(f[0]); err == nil && pid > 0 {
			h.pid = pid
		}
	}
	if len(f) > 2 {
		h.command = strings.Join(f[2:], " ")
	}
	return h, true
}

// left reads the folder dir, a lock or a .clear, through its file name, and reports whether the
// process it names left it: the file names a pid that no longer runs, or there is no pid to read (no
// file, or one being written) and dir is older than age. A dir that is gone, or a file that cannot be
// read, is not left.
func left(d Deps, dir, name string, age time.Duration) (holder, bool) {
	h, ok := readLine(d.Store, dir+"/"+name)
	if !ok {
		return h, false
	}
	if h.pid > 0 {
		return h, !d.Store.Alive(h.pid)
	}
	return h, olderThan(d, dir, age)
}

// olderThan reports whether path was last changed age ago or more: false when its stat fails.
func olderThan(d Deps, path string, age time.Duration) bool {
	info, err := d.Store.Stat(path)
	return err == nil && d.Now().Sub(info.ModTime()) >= age
}

// breakStale removes dir when its holder left it (older than wait, and MinAge at least, when it names
// no pid), and reports whether it did. Two waiters can find one stale lock at once, and the first may
// have taken it afresh before the second removes it. So the removal runs under dir's .clear folder,
// with an owner file naming d.Self, and only once a second read finds the same holder file and still
// stale: otherwise it breaks nothing, and the waiter waits as for a live lock. While another's .clear
// is there, it breaks nothing either.
func breakStale(d Deps, dir string, wait time.Duration) bool {
	age := max(wait, MinAge)
	seen, ok := left(d, dir, HolderName, age)
	if !ok {
		return false
	}
	clear := dir + ClearSuffix
	if d.Store.MakeDir(clear) != nil {
		return false
	}
	if err := d.Store.CreateExclusive(clear+"/"+OwnerName, d.line(d.Self, "")); err != nil {
		// Another waiter may have removed this .clear and made its own: RemoveDir takes only an
		// empty folder, so it never takes one with that waiter's owner file in it.
		_ = d.Store.RemoveDir(clear)
		return false
	}
	defer func() {
		_ = d.Store.Remove(clear + "/" + OwnerName)
		_ = d.Store.RemoveDir(clear)
	}()
	now, ok := left(d, dir, HolderName, age)
	if !ok || now.found != seen.found || !bytes.Equal(now.raw, seen.raw) {
		return false
	}
	if now.found {
		if err := d.Store.Remove(holderPath(dir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	if d.Store.RemoveDir(dir) != nil {
		return false
	}
	d.Broke(dir, now.pid, now.command)
	return true
}

// LeftClear reports whether the lock dir has a .clear folder its owner left, and that owner's pid, 0
// for none: its owner file names a pid that no longer runs, or it has none and is ClearLeft old. A
// waiter killed while it broke the lock leaves one, and no stale lock of dir can be broken until a
// person removes it, so a take that ends held names it.
func LeftClear(d Deps, dir string) (int, bool) {
	clear := dir + ClearSuffix
	if _, err := d.Store.Stat(clear); err != nil {
		return 0, false
	}
	h, gone := left(d, clear, OwnerName, ClearLeft)
	return h.pid, gone
}

// holderPath is the holder file of the lock dir.
func holderPath(dir string) string { return dir + "/" + HolderName }
