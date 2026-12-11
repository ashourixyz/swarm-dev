package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardlock"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
)

const (
	// boardLockHeld is _board-lock take's exit code for a lock still held once the wait is over; bash's
	// state_lock then dies naming it, as it did before the binary took the lock. It is a code of its
	// own, so a binary that fails another way (1, or exitUsage for an entry it does not have) never
	// reads as a held lock.
	boardLockHeld = 3
	// boardLockFailed is _board-lock's exit code for a take or a release that failed for another
	// reason, such as a folder that cannot be made, with one line on stderr saying why.
	boardLockFailed = 4
	// boardLockEvent is the events.tsv command of a stale lock a take broke, with the lock as its target.
	boardLockEvent = "board-lock"
	// boardLockTakePid and boardLockReleasePid are where <pid> is in take's and release's arguments,
	// and boardLockTakeCommand where <command> is in take's.
	boardLockTakePid, boardLockReleasePid, boardLockTakeCommand = 3, 2, 4
	// boardLockUsage is the one line a call with the wrong arguments prints.
	boardLockUsage = "_board-lock takes take <dir> <seconds> <pid> <command> or release <dir> <pid>"
)

func init() {
	// bash's state_lock and state_unlock (bin/lib/board.sh) run it in place of perl's mkdir and rmdir.
	register("_board-lock", entry{needsFrame: true, run: boardLock})
}

// boardLock is the _board-lock entry, which bash's state_lock runs as `binary_run _board-lock take
// <dir> <seconds> <pid> <command>` and state_unlock as `binary_run _board-lock release <dir> <pid>`
// (bin/lib/board.sh), <pid> being the swarm.sh that holds the lock (bash's $$) and <command> its
// subcommand and arguments ("" for none). take takes the lock <dir> for <pid>, its holder file naming
// <command> too, waiting up to <seconds> (whole, 0 or more) while another holds it, and exits 0, or
// boardLockHeld once the wait is over (boardlock.Take). A stale lock it breaks gets a line on stderr
// and a `board-lock <dir> stale (pid <p>, swarm.sh <command>)` line in events.tsv, with no command
// part for a holder file that names none, and `stale (no holder)` for one with no holder file. A take that ends held while a .clear its breaker left is there names it on stderr
// (boardlock.LeftClear). release lets go of <dir> while its holder file names <pid> (boardlock.Release). Both
// run with TERM, HUP and INT ignored (ignoreStops), so a signal to the caller's process group, such
// as unblock's deadline, never leaves a lock half taken or half let go. A take or release that fails
// otherwise exits boardLockFailed with one line on stderr, and writes no die file, as the caller says
// what failed. Any other arguments exit exitUsage with one line.
func boardLock(c *call) int {
	if !(len(c.args) == 5 && c.args[0] == "take" || len(c.args) == 3 && c.args[0] == "release") {
		return c.die(exitUsage, boardLockUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	at := boardLockTakePid
	if c.args[0] == "release" {
		at = boardLockReleasePid
	}
	pid, ok := wholeNumber(c.args[at], math.MaxInt32)
	if !ok || pid == 0 {
		return c.die(exitUsage, boardLockUsage+": <pid> is a process id, not '"+c.args[at]+"'")
	}
	dir := c.args[1]
	if c.args[0] == "release" {
		code := 0
		ignoreStops(func() {
			if err := boardlock.Release(c.store, dir, pid); err != nil {
				code = c.boardLockFail("cannot let go of " + dir + ": " + err.Error())
			}
		})
		return code
	}
	secs, ok := wholeNumber(c.args[2], maxWaitSeconds)
	if !ok {
		return c.die(exitUsage, boardLockUsage+": <seconds> is a whole number up to "+strconv.Itoa(maxWaitSeconds)+", not '"+c.args[2]+"'")
	}
	command := c.args[boardLockTakeCommand] // outcome-scan: ok take's <command> argument; this line reads no file's columns
	d := boardlock.Deps{Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Pid: pid, Command: command, Self: os.Getpid(), Broke: c.boardLockBroke}
	var err error
	ignoreStops(func() { err = boardlock.Take(d, dir, time.Duration(secs)*time.Second) })
	if errors.Is(err, boardlock.ErrHeld) {
		c.boardLockHeldNote(d, dir)
		return boardLockHeld
	}
	if err != nil {
		return c.boardLockFail("cannot take " + dir + ": " + err.Error())
	}
	return 0
}

// boardLockHeldNote is said after a take of dir ends held: when a .clear its breaker left is there
// (boardlock.LeftClear), a line on stderr naming it, as no stale dir can be broken until it goes.
// _state-set's take (cmd/swarm/state.go) says it too.
func (c *call) boardLockHeldNote(d boardlock.Deps, dir string) {
	owner, left := boardlock.LeftClear(d, dir)
	if !left {
		return
	}
	who := "a waiter that never wrote its owner file"
	if owner > 0 {
		who = "pid " + strconv.Itoa(owner) + ", which no longer runs"
	}
	_, _ = fmt.Fprintln(c.stderr, "swarm: board-lock: "+dir+boardlock.ClearSuffix+" was left by "+who+
		", so no stale "+dir+" can be broken: if no swarm.sh is breaking it, remove "+dir+boardlock.ClearSuffix)
}

// boardLockBroke says that a take broke the stale lock dir, whose holder file named pid (0 for none)
// and command ("" for none): a line on stderr, and one in events.tsv, whose failed write fails
// nothing, as for every event.
func (c *call) boardLockBroke(dir string, pid int, command string) {
	why, outcome := "with no holder file, older than the wait", "stale (no holder)"
	if pid > 0 {
		p, by := strconv.Itoa(pid), ""
		if command != "" {
			by = ", swarm.sh " + command
		}
		why, outcome = "left by pid "+p+by+", which no longer runs", "stale (pid "+p+by+")"
	}
	_, _ = fmt.Fprintln(c.stderr, "swarm: board-lock: removed "+dir+", "+why+", and took it")
	_ = events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), boardLockEvent, dir, outcome)
}

// boardLockFail prints msg on stderr and returns boardLockFailed.
func (c *call) boardLockFail(msg string) int {
	_, _ = fmt.Fprintln(c.stderr, "swarm: board-lock: "+msg)
	return boardLockFailed
}

// wholeNumber is s as a whole number from 0 to most, ASCII digits only, as bash's arithmetic takes one.
func wholeNumber(s string, most int) (int, bool) {
	if s == "" || len(s) > len(strconv.Itoa(most)) {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n <= most
}

// maxWaitSeconds is the longest wait a take accepts, a day, so no wait overflows a time.Duration.
const maxWaitSeconds = 86400
