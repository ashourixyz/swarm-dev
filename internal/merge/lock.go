package merge

// merge's lock on direct merges into one base of one repo: merge_lock, merge_lock_stale and
// merge_lock_clear (bin/lib/merge.sh, gone now), rule for rule, on the same files in the same formats,
// so this and an older swarm-dev's bash merge each wait on the other. The binary's merge
// (cmd/swarm/merge.go) takes it.
//
// It is its own copy of the mkdir-pid protocol (docs/port/locks.tsv), not internal/dirlock's, which a
// protected package may not import. No name here is Lock: internal/layers/locks_test.go matches a call
// by its bare name, so a Lock would make every mu.Lock() a take site.
//
// Two rules differ from the bash, each where bash's is a slip: a pid of 0 counts as no merge's, since
// the store's Alive gives false for it where bash's kill -0 0 signals its own group, so such a lock is
// taken over; and a removal that fails prints no takeover line, as it took nothing over. A pid file
// that cannot be written frees the lock and refuses, where bash's set -e ended the run with the lock
// left for the next merge to take over after MergeLockPidless.

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MergeLockWait and MergeLockPidless are bash's MERGE_LOCK_WAIT and MERGE_LOCK_PIDLESS, in seconds:
// how long a live lock is waited on before the take refuses, and the age at which a lock with no
// pid, or its .clear, counts as left by a merge that died (one killed between its mkdir and its pid
// write; a live one writes it at once).
const (
	MergeLockWait    = 900
	MergeLockPidless = 10
)

// mergeLockNap is the wait's nap between two tries, bash's sleep 1, never scaled.
const mergeLockNap = time.Second

// mergeLockClearDir ends the folder beside a lock that the one merge clearing it makes first.
const mergeLockClearDir = ".clear"

// mergeLockThen is the refusal's next step when the caller names none.
const mergeLockThen = "run this again once that merge is done"

// MergeLockOpts is one take of the lock: whose lock it is, and how the take waits. The package reads
// no SWARM_ name: the wiring passes each value.
type MergeLockOpts struct {
	Project string // the project's root, whose .swarm holds the lock
	Repo    string // owner/repo
	Base    string // the branch the merge goes into
	Pid     int    // this swarm.sh's pid, bash's $$, which the lock holds while this run does
	Wait    int    // seconds a live lock is waited on: bash's wait, MergeLockWait unless a test sets it
	Pidless int    // bash's MERGE_LOCK_PIDLESS, MergeLockPidless unless a test sets it
	// Poll is the seconds between looks at the PR while the take waits: bash's look, MERGE_POLL
	// unless set, unscaled. 0 looks each second, as bash does for a value that is not a whole number
	// above 0.
	Poll int
	URL  string // the PR's URL, which a look that fails names in its warning
	// Look is one look at the PR, merge_look's line from Waiter.WaiterCheck: `on <seconds left>`,
	// `merged <line>`, `closed <line>` or `limit <line>`. An error, or a line with none of those
	// verdicts, is a look that failed.
	Look func() (string, error)
}

// MergeLockTake is how a take ended: at most one of Path, Landed and Refusal is set.
type MergeLockTake struct {
	Path    string // the lock this run now holds, for FreeMergeLock; "" when it holds none
	Left    string // the seconds left that the last look gave (MERGE_LEFT): "-" not known, "" no look
	Landed  string // the PR merged meanwhile: merge_landed's line, the look's past `merged `
	Refusal string // merge refuses with this line, merge_fail's text; nothing was merged
}

// TakeMergeLock takes o.Project's lock on direct merges into o.Base of o.Repo,
// .swarm/merge-<owner>-<repo>-<base>.lock (each / in either a -): a folder holding o.Pid in its pid
// file. A stale lock, left by a merge that died holding it, is taken over (mergeLockClear). A live
// one is waited on a second at a time for o.Wait seconds, then refused, naming its pid, then <then>,
// what to do next (by default, to run this again once that merge is done). While it waits it looks
// at the PR (o.Look) at once and every o.Poll seconds, and once more as it takes a lock it waited for,
// the lock freed first unless that look reads on: a PR merged meanwhile gives Landed, and one closed,
// or a whole wait past merge's limit, refuses with the look's line.
func TakeMergeLock(d Deps, o MergeLockOpts, then string) MergeLockTake {
	swarm := o.Project + "/.swarm"
	lock := swarm + "/merge-" + strings.ReplaceAll(o.Repo, "/", "-") + "-" + strings.ReplaceAll(o.Base, "/", "-") + ".lock"
	if d.Store.MkdirAll(swarm) != nil {
		return MergeLockTake{Refusal: "cannot create " + swarm + " for the merge lock; nothing was merged"}
	}
	var t MergeLockTake
	for i := 0; ; i++ {
		// Any error is a lock held, as bash's mkdir 2>/dev/null takes it.
		if d.Store.MakeDir(lock) == nil {
			return mergeLockTaken(d, o, lock, i > 0, t)
		}
		pid := mergeLockPid(d, lock)
		if mergeLockStale(d, o, lock, pid) && mergeLockClear(d, o, lock, pid) {
			continue
		}
		if i >= o.Wait {
			return MergeLockTake{Left: t.Left, Refusal: mergeLockRefusal(o, lock, pid, then)}
		}
		// The PR this merge waits on may merge or close meanwhile, or the whole wait pass its limit.
		if o.Poll <= 0 || i%o.Poll == 0 {
			if t = mergeLockAct(t, mergeLockLook(d, o)); t.Landed != "" || t.Refusal != "" {
				return t
			}
		}
		d.Sleep(mergeLockNap)
	}
}

// FreeMergeLock frees the lock a take holds, as bash's rm -rf "${lock}" does; an empty path frees
// nothing.
func FreeMergeLock(d Deps, path string) {
	if path != "" {
		_ = d.Store.RemoveAll(path)
	}
}

// mergeLockTaken writes o.Pid into the lock just made. A take that waited looks once more, since a
// wait that ended between two looks has not looked at the PR since; a look that ends the run frees
// the lock first.
func mergeLockTaken(d Deps, o MergeLockOpts, lock string, waited bool, t MergeLockTake) MergeLockTake {
	if err := d.Store.WriteLine(lock+"/pid", strconv.Itoa(o.Pid)); err != nil {
		_ = d.Store.RemoveAll(lock)
		return MergeLockTake{Left: t.Left, Refusal: fmt.Sprintf("cannot write %s/pid for the merge lock (%v); nothing was merged", lock, err)}
	}
	t.Path = lock
	if !waited {
		return t
	}
	seen := mergeLockLook(d, o)
	if !strings.HasPrefix(seen, WaiterOn+" ") {
		_ = d.Store.RemoveAll(lock)
		t.Path = ""
	}
	return mergeLockAct(t, seen)
}

// mergeLockRefusal is the refusal for a lock still held once the wait is over.
func mergeLockRefusal(o MergeLockOpts, lock, pid, then string) string {
	if pid == "" {
		pid = "not yet written"
	}
	if then == "" {
		then = mergeLockThen
	}
	return fmt.Sprintf("another swarm.sh merge into %s of %s has held %s (pid %s) for %ds; nothing was merged: %s", o.Base, o.Repo, lock, pid, o.Wait, then)
}

// mergeLockLook is one look at the PR, as merge_look gives it: a look that fails, or whose line has
// no verdict merge knows, warns on stderr and reads `on -`, so the wait goes on.
func mergeLockLook(d Deps, o MergeLockOpts) string {
	line, err := o.Look()
	if err != nil {
		line = "error " + err.Error()
	} else {
		for _, v := range []string{WaiterOn, WaiterMerged, WaiterClosed, WaiterLimit} {
			if strings.HasPrefix(line, v+" ") {
				return line
			}
		}
	}
	_, _ = fmt.Fprintf(d.Stderr, "warning: could not look at %s from merge's wait (%s); waiting on\n", o.URL, line)
	return WaiterOn + " -"
}

// mergeLockAct acts on a look's line, as merge_act does: on sets the time left, merged the landed
// line, and closed or limit the refusal.
func mergeLockAct(t MergeLockTake, line string) MergeLockTake {
	verdict, rest, _ := strings.Cut(line, " ")
	switch verdict {
	case WaiterOn:
		t.Left = rest
	case WaiterMerged:
		t.Landed = rest
	default:
		t.Refusal = rest
	}
	return t
}

// mergeLockPid is the pid file's text, its trailing newlines cut as bash's $(cat) cuts them; "" when
// it cannot be read.
func mergeLockPid(d Deps, lock string) string {
	b, err := d.Store.ReadFile(lock + "/pid")
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(b), "\n")
}

// mergeLockStale reports whether lock is there and was left by a merge that died, as
// merge_lock_stale does: pid, read from it, is all digits and not running, and the lock is still a
// folder; or pid is not all digits, counted as none, and the lock is o.Pidless seconds old or more.
func mergeLockStale(d Deps, o MergeLockOpts, lock, pid string) bool {
	if pid == "" || strings.Trim(pid, "0123456789") != "" {
		return mergeLockAged(d, lock, o.Pidless)
	}
	// A pid past int's range is no process, as kill -0 refuses it.
	if n, err := strconv.Atoi(pid); err == nil && d.Store.Alive(n) {
		return false
	}
	info, err := d.Store.Stat(lock)
	return err == nil && info.IsDir()
}

// mergeLockAged reports whether path is there and pidless seconds old or more, in whole seconds, as
// bash's perl stat reads its age.
func mergeLockAged(d Deps, path string, pidless int) bool {
	info, err := d.Store.Stat(path)
	return err == nil && d.Now().Unix()-info.ModTime().Unix() >= int64(pidless)
}

// mergeLockClear removes the stale lock whose pid read as pid ("" for none) and says so, as
// merge_lock_clear does; true once it is gone. Two merges can find one stale lock at once, and the
// first may have taken it afresh before the second removes it. So the removal runs under
// <lock>.clear, and only after reading the pid again: the lock goes only while it still holds pid, is
// still a folder and is still stale. Otherwise it removes nothing, and the take waits its second as
// for a live lock: another merge is clearing (a .clear o.Pidless old or more was left by one that died
// inside this, and is removed for the next look), or the lock was taken afresh.
func mergeLockClear(d Deps, o MergeLockOpts, lock, pid string) bool {
	clear := lock + mergeLockClearDir
	if d.Store.MakeDir(clear) != nil {
		if mergeLockAged(d, clear, o.Pidless) {
			_ = d.Store.RemoveDir(clear)
		}
		return false
	}
	defer func() { _ = d.Store.RemoveDir(clear) }()
	if mergeLockPid(d, lock) != pid || !mergeLockStale(d, o, lock, pid) || d.Store.RemoveAll(lock) != nil {
		return false
	}
	if pid == "" {
		pid = "never written"
	}
	_, _ = fmt.Fprintf(d.Stdout, "merge: took over %s, left by a merge that died (pid %s)\n", lock, pid)
	return true
}
