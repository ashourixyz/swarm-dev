// Package tells is the tell queue's base (bin/lib/agents.sh, TELL_QUEUE): the names of its files under
// .swarm/tells, the lock the queue and the inbox share (note_lock), the order of a name's queued tells,
// whether a check still holds a name, the counts the checks keep, and the state reads that tell and its
// check share. The tell epic's other packages take its methods as funcs in their Deps, and the
// binary's tell and queued-tell check entries (cmd/swarm/tell.go, tell_check.go) fill them.
package tells

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The tell queue's settings, under bash's names in agents.sh.
const (
	// QueueTries is TELL_QUEUE_TRIES: how many deliveries of one queued tell may fail before they claim
	// it, before it goes to the lead.
	QueueTries = 3
	// ListTries is TELL_LIST_TRIES: how many looks in a row may find no agent list from herdr before a
	// check hands every tell it holds to the lead.
	ListTries = 5
	// StuckTries is how many looks in a row, one a minute, may find the agent neither idle nor busy and
	// send nothing before a check hands every tell it holds to the lead.
	StuckTries = 30
	// CheckDeadSecs is TELL_CHECK_DEAD_SECS: how long a check may go without stamping <name>.later
	// before it counts as stopped.
	CheckDeadSecs = 600
	// HerdrWait is TELL_HERDR_WAIT: how long each of tell's pane reads gets from herdr.
	HerdrWait = 10 * time.Second
)

// The kinds a tell may be queued as, in the order bash's tell_queued names them to ls.
var filesKinds = []string{"findings", "nudge", "resume"}

// note_lock's lock: 50 tries 0.1 s apart, unscaled as sleep 0.1 is, and one left over a minute ago
// removed, as find -mmin +1 removes it.
const (
	filesLockSuffix = ".lock"
	filesLockTries  = 50
	filesLockStale  = time.Minute
)

// Dir is the tell queue: Path is the project's .swarm/tells (TELL_QUEUE), read and written through
// Store, on the clock Now and Sleep give, such as clock.Real and clock.Sleep.
type Dir struct {
	Store iface.Store
	Now   func() time.Time
	Sleep func(time.Duration)
	Path  string
}

// Entry is <name>.<kind>, the file that holds one queued tell: a line `<slug> <pane> <from> <born>`,
// born an int64 of nanoseconds, then the file told.
func (d Dir) Entry(name, kind string) string {
	return filepath.Join(d.Path, name+"."+kind)
}

// Sending is <name>.<kind>.sending.<token>: the entry while the check whose token it is sends it.
func (d Dir) Sending(name, kind, token string) string {
	return d.Entry(name, kind) + ".sending." + token
}

// Claimed is <name>.<kind>.claimed.<token>: the entry once its delivery has claimed it.
func (d Dir) Claimed(name, kind, token string) string {
	return d.Entry(name, kind) + ".claimed." + token
}

// Direct is <name>.<kind>.direct.<pid>: the mark of a tell of kind sent at once, on its way.
func (d Dir) Direct(name, kind string, pid int) string {
	return d.Entry(name, kind) + ".direct." + strconv.Itoa(pid)
}

// Sent is <name>.<kind>.sent: the born of the last tell of kind that went.
func (d Dir) Sent(name, kind string) string { return d.Entry(name, kind) + ".sent" }

// Tries is <name>.<kind>.tries: the deliveries of the queued tell that failed before they claimed it.
func (d Dir) Tries(name, kind string) string { return d.Entry(name, kind) + ".tries" }

// ListFail is <name>.listfail: a check's looks in a row that got no agent list from herdr.
func (d Dir) ListFail(name string) string { return filepath.Join(d.Path, name+".listfail") }

// Later is <name>.later: the check's line `<epoch> <token> <pid>`.
func (d Dir) Later(name string) string { return filepath.Join(d.Path, name+".later") }

// Undelivered is <name>.<kind>.undelivered: the line wait --lead prints for a tell no check delivered.
func (d Dir) Undelivered(name, kind string) string { return d.Entry(name, kind) + ".undelivered" }

// UndeliveredBody is <name>.<kind>.undelivered.md: that tell's text.
func (d Dir) UndeliveredBody(name, kind string) string {
	return d.Undelivered(name, kind) + ".md"
}

// Lock is note_lock: it takes <base>.lock with one mkdir(2) (dirlock.Take, once a try), removing a lock
// older than a minute that a killed tell left, and sleeps 0.1 s after each try that finds it held. It
// counts its 50 tries, as bash's loop does, so a slow store or a late wake never cuts them short. base is
// a queue's filepath.Join(Path, name) or an inbox's. The error wraps dirlock.ErrHeld once the tries are
// spent, and is the os error at once for any other mkdir failure.
func (d Dir) Lock(base string) error {
	deps := dirlock.Deps{Store: d.Store, Now: d.Now, Sleep: d.Sleep}
	lock := dirlock.Lock{Path: base + filesLockSuffix, StaleAfter: filesLockStale}
	for range filesLockTries {
		if err := dirlock.Take(deps, lock); !errors.Is(err, dirlock.ErrHeld) {
			return err
		}
		d.Sleep(dirlock.Pause)
	}
	return fmt.Errorf("%w: %s is still there after %d tries %s apart", dirlock.ErrHeld, lock.Path, filesLockTries, dirlock.Pause)
}

// Unlock lets go of <base>.lock, as note_lock's callers' rmdir does.
func (d Dir) Unlock(base string) error {
	return dirlock.Release(d.Store, base+filesLockSuffix)
}

// filesQueued is one queued tell's path and mtime.
type filesQueued struct {
	path string
	at   time.Time
}

// Queued is tell_queued: the paths of name's queued .findings, .nudge and .resume tells that are there,
// oldest mtime first. Tells of one mtime come as `ls -1tr` gives them on Linux and macOS: by name,
// last first.
func (d Dir) Queued(name string) []string {
	var qs []filesQueued
	for _, kind := range filesKinds {
		p := d.Entry(name, kind)
		if info, err := d.Store.Stat(p); err == nil {
			qs = append(qs, filesQueued{p, info.ModTime()})
		}
	}
	sort.Slice(qs, func(i, j int) bool {
		if !qs[i].at.Equal(qs[j].at) {
			return qs[i].at.Before(qs[j].at)
		}
		return qs[i].path > qs[j].path
	})
	paths := make([]string, len(qs))
	for i, q := range qs {
		paths[i] = q.path
	}
	return paths
}

// CheckLive is tell_check_live: whether a check holds name's .later, whose first line is
// `<epoch> <token> <pid>`: the epoch and pid are digits, the pid runs (Store.Alive), and the epoch is
// CheckDeadSecs or less ago. The line splits on spaces and tabs, read's IFS. A missing file, a line
// with no newline, as read fails on it, or any other field count reads as no check.
func (d Dir) CheckLive(name string) bool {
	data, err := d.Store.ReadFile(d.Later(name))
	if err != nil {
		return false
	}
	line, _, whole := strings.Cut(string(data), "\n")
	f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	if !whole || len(f) != 3 || !filesDigits(f[0]) || !filesDigits(f[2]) {
		return false
	}
	was, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(f[2])
	return err == nil && d.Store.Alive(pid) && d.Now().Unix()-was <= CheckDeadSecs
}

// Count is tell_count: it adds one to the count in path, where a missing file or one that holds anything
// but digits counts 0, writes the new count back, ignoring a failed write, and gives it. path is an
// entry's Tries, a name's ListFail or the check's <name>.stuck.
func (d Dir) Count(path string) int {
	n := 0
	if data, err := d.Store.ReadFile(path); err == nil {
		if s := strings.TrimRight(string(data), "\n"); filesDigits(s) {
			n, _ = strconv.Atoi(s)
		}
	}
	n++
	_ = d.Store.WriteLine(path, strconv.Itoa(n))
	return n
}

// filesDigits says whether s is one or more ASCII digits, as bash's =~ ^[0-9]+$ does.
func filesDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}
