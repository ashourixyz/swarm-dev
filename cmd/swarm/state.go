package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardlock"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	// stateSetName and stateWriteName are the two entries' names. stateSetName is also the command
	// the item lock's holder file names while _state-set holds it when stateCallLineVar names none.
	stateSetName   = "_state-set"
	stateWriteName = "_state-write"
	// stateFMFlag, first, gives _state-set set_fm's key check (frontmatter.Writer's CheckKeys).
	stateFMFlag = "--fm"
	// stateFailed is the exit of a write that failed or was refused, as bash's die exits.
	stateFailed = 1
	// stateWriteArgs is how many arguments _state-write takes: <file> <state-file> <pairs>.
	stateWriteArgs = 3
	// stateLockWaitVar gives the item lock's wait in whole seconds, as bash's state_lock reads it.
	stateLockWaitVar = "SWARM_LOCK_WAIT"
	// stateCallLineVar is the swarm.sh command and arguments the write runs for (bash's CALL_LINE), which
	// set_fm and state_set hand over, so the item lock's holder file names it as state_lock's does.
	stateCallLineVar = "SWARM_CALL_LINE"
	// stateLockWaitDefault is the wait with stateLockWaitVar unset or empty: bin/lib/board.sh's
	// STATE_LOCK_WAIT, which state_lock's other callers still read. Keep the two in step.
	stateLockWaitDefault = 10 * time.Second
	// stateSetUsage and stateWriteUsage start the line a call with the wrong arguments prints.
	stateSetUsage   = stateSetName + " takes [" + stateFMFlag + "] <file> [<key> <value>]..."
	stateWriteUsage = stateWriteName + " takes <file> <state-file> <pairs>"
)

func init() {
	// set_fm and state_set (bin/lib/board.sh) run _state-set, and state_write runs _state-write, so
	// writing an item's board state has one copy, internal/frontmatter's Writer.
	register(stateSetName, entry{needsFrame: true, run: stateSet})
	register(stateWriteName, entry{needsFrame: true, run: stateWrite})
}

// stateSet is the _state-set entry, which state_set runs as `binary_run _state-set <file> <key> <value>...`
// and set_fm as `binary_run _state-set --fm <file> <key> <value>`. It is frontmatter.Writer's Set over
// the frame's board and project: each pair's line in the item's state file, under the item's lock
// (stateLock), with --fm refusing a key not in SET_FM_KEYS first. A last key with no value gets an
// empty one, as state_set's loop gives it. The take, the write and the release run with TERM, HUP and
// INT ignored (ignoreStops), so a signal to the caller's group, such as unblock's deadline, never
// leaves the write half done or the lock held. A refused or failed write exits stateFailed with
// bash's die text, after a line with the step's own error when a step of the write failed. With no
// <file> it exits exitUsage with one line.
func stateSet(c *call) int {
	args := c.args
	checkKeys := len(args) > 0 && args[0] == stateFMFlag
	if checkKeys {
		args = args[1:]
	}
	if len(args) == 0 {
		return c.die(exitUsage, stateSetUsage+", and was given no <file>")
	}
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:      c.stateLock(waitErr),
		Wait:      wait,
		CheckKeys: checkKeys,
	}
	var err error
	ignoreStops(func() { err = w.Set(args[0], statePairs(args[1:])) })
	if err != nil {
		c.stateCause(stateSetName, err)
		return c.die(stateFailed, err.Error())
	}
	return 0
}

// stateWrite is the _state-write entry, which state_write runs as `binary_run _state-write <file>
// <state-file> <pairs>`, <pairs> being lines of <key><tab><value>. It is frontmatter.Writer's Write:
// the pairs over <state-file>, with no lock, as its caller (protected_record) holds the item's. It runs
// with TERM, HUP and INT ignored, as _state-set's write does. A failed write exits stateFailed with one
// line, the step's own error, as bash's state_write failed with awk's, mktemp's or mv's; its caller
// then dies naming the state file. With any other number of arguments it exits exitUsage with one
// line.
func stateWrite(c *call) int {
	if len(c.args) != stateWriteArgs {
		return c.die(exitUsage, stateWriteUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	w := frontmatter.Writer{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}}
	var err error
	ignoreStops(func() { err = w.Write(c.args[0], c.args[1], stateWritePairs(c.args[2])) })
	if err != nil {
		msg := err.Error()
		if cause := errors.Unwrap(err); cause != nil {
			msg = cause.Error()
		}
		return c.die(stateFailed, stateWriteName+": "+msg)
	}
	return 0
}

// stateLock is Set's Lock: the item's lock taken through boardlock.Take, the protocol bash's
// state_lock takes it by through _board-lock, so a bash writer and this one never hold it at once. It
// is taken for this process (os.Getpid()), which holds it from Set's read to its write and exits once
// it lets go, so a lock a killed _state-set left names a pid that no longer runs, and the next taker
// breaks it. Its holder file names the command stateHolderCommand gives. A stale lock it breaks is said as _board-lock says it (boardLockBroke), and so is a .clear
// left behind when the take ends held. waitErr, a bad stateLockWaitVar, fails the take after a line
// saying why. A take or release that fails says why on stderr, as _board-lock does, and Set then
// gives bash's die text.
func (c *call) stateLock(waitErr error) frontmatter.Lock {
	return c.stateLockAs(waitErr, "")
}

// stateLockAs is stateLock with the holder file naming command, or stateHolderCommand's when it is "":
// the unblock entry's writes name `unblock ...`, as state_set handed CALL_LINE over for them.
func (c *call) stateLockAs(waitErr error, command string) frontmatter.Lock {
	return func(path string, wait time.Duration) (func() error, error) {
		if waitErr != nil {
			_, _ = fmt.Fprintln(c.stderr, "swarm: "+stateSetName+": "+waitErr.Error())
			return nil, waitErr
		}
		pid := os.Getpid()
		if command == "" {
			command = stateHolderCommand()
		}
		d := boardlock.Deps{Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Pid: pid, Command: command, Self: pid, Broke: c.boardLockBroke}
		err := boardlock.Take(d, path, wait)
		if errors.Is(err, boardlock.ErrHeld) {
			c.boardLockHeldNote(d, path)
			return nil, fmt.Errorf("%w: %s", frontmatter.ErrLockHeld, path)
		}
		if err != nil {
			c.boardLockFail("cannot take " + path + ": " + err.Error())
			return nil, err
		}
		return func() error {
			err := boardlock.Release(c.store, path, pid)
			if err != nil {
				c.boardLockFail("cannot let go of " + path + ": " + err.Error())
			}
			return err
		}, nil
	}
}

// stateHolderCommand is the command the item lock's holder file names: stateCallLineVar's, the
// swarm.sh command the write runs for, else stateSetName.
func stateHolderCommand() string {
	if v := os.Getenv(stateCallLineVar); v != "" {
		return v
	}
	return stateSetName
}

// stateLockWait is the item lock's wait: stateLockWaitVar's whole seconds, up to maxWaitSeconds, or
// stateLockWaitDefault when it is unset or empty, as state_lock reads ${SWARM_LOCK_WAIT:-${STATE_LOCK_WAIT}}.
// Any other value is an error naming it, as _board-lock refuses such a <seconds>.
func stateLockWait() (time.Duration, error) {
	v := os.Getenv(stateLockWaitVar)
	if v == "" {
		return stateLockWaitDefault, nil
	}
	s, ok := wholeNumber(v, maxWaitSeconds)
	if !ok {
		return 0, fmt.Errorf("%s is a whole number of seconds up to %d, not '%s'", stateLockWaitVar, maxWaitSeconds, v)
	}
	return time.Duration(s) * time.Second, nil
}

// statePairs is state_set's loop over its arguments after <file>: each key and the value after it, a
// last key with none getting an empty value.
func statePairs(args []string) []frontmatter.Pair {
	var pairs []frontmatter.Pair
	for i := 0; i < len(args); i += 2 {
		p := frontmatter.Pair{Key: args[i]}
		if i+1 < len(args) {
			p.Value = args[i+1]
		}
		pairs = append(pairs, p)
	}
	return pairs
}

// stateWritePairs is state_write's <pairs> as Write takes them: each line split at its first tab, and
// a line with none dropped, as state_write's awk reads them.
func stateWritePairs(text string) []frontmatter.Pair {
	var pairs []frontmatter.Pair
	for _, l := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(l, "\t"); ok {
			pairs = append(pairs, frontmatter.Pair{Key: k, Value: v})
		}
	}
	return pairs
}

// stateCause says on stderr, after "swarm: <name>: ", the step's own error beneath a failed write's
// bash text (frontmatter's write errors carry it), as bash's awk, mktemp or mv said theirs before
// state_set's die. An error that carries none, such as a refusal, says nothing here.
func (c *call) stateCause(name string, err error) {
	if cause := errors.Unwrap(err); cause != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+name+": "+cause.Error())
	}
}
