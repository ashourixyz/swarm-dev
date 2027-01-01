package next

// nowait.go is next's no-wait: line: a lead whose wait --lead is gone (a restarted session, a loop
// that lost it) and that has been quiet a while hears so from next, its one command that still runs.
// wait --lead rewrites .swarm/lead/seen on each good poll, so seen's mtime is its last poll. A lead
// turn that runs a long command (a merge waiting on main's CI) has no wait --lead running either, so
// the quiet counts from the newer of seen's mtime and the newest events.tsv line from the caller's
// pane: the long command writes its last line when it ends.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// NoWaitMinutes is how long the lead must be quiet before the line prints: no wait --lead poll and
// no event from the caller's pane for this many minutes. A running wait --lead polls every 30 s, and
// a lead turn's long commands (merge, board-pr, conduct) log from its pane, so a gap this long with
// neither is a lost loop or one long turn of hand work, where the line's exit is the next tick's own.
const NoWaitMinutes = 15

// NoWaitCommand is what a running wait --lead's ps command line holds, as lead_holder greps for it.
const NoWaitCommand = "swarm.sh wait --lead"

// The events.tsv line next logs when it prints the line, once for each time the watch stopped: wait
// --lead's own event for a line that wakes the lead, with this line's kind. flow counts it among what the
// swarm noticed first.
const (
	NoWaitEvent   = "lead-woken"
	NoWaitTarget  = "-"
	NoWaitOutcome = "ok (no-wait)"
)

// The line's words around its age in whole minutes.
const (
	noWaitHead = "no-wait: no swarm.sh wait --lead has run for "
	noWaitTail = " min, exit: swarm.sh wait --lead, in the background"
)

// events.tsv's columns the rule reads: the time, the command and the pane (append_event's 1st, 2nd and 4th).
const (
	noWaitTimeCol = 0
	noWaitCmdCol  = 1
	noWaitPaneCol = 3
	noWaitMinCols = 4
)

// The tail of events.tsv read first, and how much more each further read takes, while every line
// read is still inside the quiet window.
const (
	noWaitTailFirst  = 64 << 10
	noWaitTailGrowth = 4
)

// NoWaitStore is the store NoWait reads: seen's stat, the pid file, events.tsv's tail and the pid's
// check. iface.Store has each.
type NoWaitStore interface {
	Stat(path string) (fs.FileInfo, error)
	ReadFile(path string) ([]byte, error)
	ReadTail(path string, n int64) (tail []byte, size int64, err error)
	Alive(pid int) bool
}

// NoWaitDeps is what NoWait reads.
type NoWaitDeps struct {
	Store NoWaitStore
	// SeenFile, PidFile and EventsFile are .swarm/lead/seen, .swarm/lead/pid and .swarm/events.tsv.
	SeenFile, PidFile, EventsFile string
	// Pane is the caller's HERDR_PANE_ID; "" reads no events, so seen alone counts.
	Pane string
	// Now is the time, from internal/clock.
	Now time.Time
	// Command is the ps command line of the live process pid (ps -p <pid> -o command=), read under a
	// bound. NoWaitRunning calls it only for a pid the store finds alive.
	Command func(pid int) (string, error)
}

// NoWait is the no-wait: line, or "" for none. It prints when no wait --lead runs and both seen's
// mtime and the caller pane's newest event are NoWaitMinutes or more old; its age is seen's, in whole
// minutes. With no seen file there is none: that lead never ran wait --lead, and /swarm-dev:swarm starts it. A
// read that fails (seen's stat, events.tsv, the pid file, ps) gives none and the error, which the
// caller says once on stderr. events.tsv is read from its end back only as far as the window.
func NoWait(d NoWaitDeps) (string, error) {
	window := time.Duration(NoWaitMinutes) * time.Minute
	seen, since, err := NoWaitSince(d, d.Now.Add(-window))
	if err != nil || seen.IsZero() || d.Now.Sub(since) < window {
		return "", err
	}
	running, err := NoWaitRunning(d)
	if err != nil || running {
		return "", err
	}
	age := int(d.Now.Sub(seen) / time.Minute)
	return noWaitHead + strconv.Itoa(age) + noWaitTail, nil
}

// NoWaitSince gives since when the lead has been quiet: seen's mtime, the watch's last poll, or the
// newest event from d.Pane when that is newer. seen is that mtime. Both are the zero time with no seen
// file. Events before from are not read, so one of those may be missing from since: NoWait reads back
// only as far as its window, and a caller that keeps since from run to run gives the zero time, which
// reads back to the last poll. With no Pane, since is seen.
func NoWaitSince(d NoWaitDeps, from time.Time) (seen, since time.Time, err error) {
	info, err := d.Store.Stat(d.SeenFile)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("no-wait: reading %s: %w", d.SeenFile, err)
	}
	seen = info.ModTime()
	if d.Pane == "" {
		return seen, seen, nil
	}
	if from.Before(seen) {
		from = seen
	}
	event, err := noWaitPaneEvent(d.Store, d.EventsFile, d.Pane, from)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("no-wait: reading %s: %w", d.EventsFile, err)
	}
	if event.After(seen) {
		return seen, event, nil
	}
	return seen, seen, nil
}

// NoWaitRunning reports whether the pid file names a live wait --lead: a whole number the store finds
// alive, whose ps command line holds NoWaitCommand. A missing file or one that holds no pid is none.
func NoWaitRunning(d NoWaitDeps) (bool, error) {
	b, err := d.Store.ReadFile(d.PidFile)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("no-wait: reading %s: %w", d.PidFile, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 || !d.Store.Alive(pid) {
		return false, nil
	}
	cmd, err := d.Command(pid)
	if err != nil {
		return false, fmt.Errorf("no-wait: ps -p %d: %w", pid, err)
	}
	return strings.Contains(cmd, NoWaitCommand), nil
}

// NoWaitLogged reports whether events.tsv already has the line's event for this stop of the watch: one at
// or after seen's mtime, the watch's last poll.
func NoWaitLogged(st NoWaitStore, seenFile, eventsFile string) (bool, error) {
	info, err := st.Stat(seenFile)
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", seenFile, err)
	}
	at, err := noWaitNewest(st, eventsFile, info.ModTime(), noWaitOwn)
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", eventsFile, err)
	}
	return !at.IsZero(), nil
}

// noWaitOwn is whether cols is the line's own event.
func noWaitOwn(cols []string) bool {
	return cols[noWaitCmdCol] == NoWaitEvent && eventsoutcome.Outcome(cols) == NoWaitOutcome
}

// noWaitPaneEvent is the time of the newest events.tsv line from pane at or after cutoff, the zero
// time for none. The line's own event is no work of the lead's, so it does not count: it would hide the
// line from the next run.
func noWaitPaneEvent(st NoWaitStore, file, pane string, cutoff time.Time) (time.Time, error) {
	return noWaitNewest(st, file, cutoff, func(cols []string) bool { return cols[noWaitPaneCol] == pane && !noWaitOwn(cols) })
}

// noWaitNewest is the time of the newest events.tsv line at or after cutoff that match takes, the zero
// time for none. It reads the file's tail, newest line first, and stops at the first line older than
// cutoff; while every line it read is newer and the file holds more, it reads a longer tail. A missing
// file has none.
func noWaitNewest(st NoWaitStore, file string, cutoff time.Time, match func(cols []string) bool) (time.Time, error) {
	for n := int64(noWaitTailFirst); ; n *= noWaitTailGrowth {
		tail, size, err := st.ReadTail(file, n)
		if errors.Is(err, fs.ErrNotExist) {
			return time.Time{}, nil
		}
		if err != nil {
			return time.Time{}, err
		}
		whole := size <= int64(len(tail))
		if !whole {
			// The first line may be cut: only lines after its newline are whole.
			_, tail, _ = bytes.Cut(tail, []byte("\n"))
		}
		found, passed := noWaitScan(tail, cutoff, match)
		if !found.IsZero() || passed || whole {
			return found, nil
		}
	}
}

// noWaitScan walks lines from the last: found is the time of the first line match takes at or after
// cutoff, zero for none, and passed is a line before cutoff reached first. A line with no time it can
// read is skipped.
func noWaitScan(tail []byte, cutoff time.Time, match func(cols []string) bool) (found time.Time, passed bool) {
	lines := strings.Split(strings.TrimRight(string(tail), "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		cols := strings.Split(lines[i], "\t")
		if len(cols) < noWaitMinCols {
			continue
		}
		t, err := time.Parse(time.RFC3339, cols[noWaitTimeCol])
		if err != nil {
			continue
		}
		if t.Before(cutoff) {
			return time.Time{}, true
		}
		if match(cols) {
			return t, false
		}
	}
	return time.Time{}, false
}
