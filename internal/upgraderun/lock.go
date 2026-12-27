package upgraderun

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

// Busy's codes, as upgrade_busy returns them.
const (
	// BusyCovers is an upgrade running here whose scope covers the epic asked for.
	BusyCovers = 0
	// BusyNone is no upgrade running here.
	BusyNone = 1
	// BusyOther is an upgrade running here for another epic, so the one asked for was not moved.
	BusyOther = 2
)

// Lock's codes, as upgrade_lock returns them.
const (
	// LockTaken is the lock taken: the pid file names this run.
	LockTaken = 0
	// LockCovered is the lock held by an upgrade that covers the epic, or by one that ended since.
	LockCovered = 1
	// LockOther is the lock held by an upgrade for another epic.
	LockOther = 2
)

// lockAll is the scope of an upgrade of every agent, as ${1:--} gives it.
const lockAll = "-"

// Busy says which upgrade runs in this project, as upgrade_busy does: pidlock's UpgradeHolder over
// d.PidFile. It writes its line to d.Out and gives BusyCovers when that upgrade moves epic's agents
// too (its scope is - or epic, - for an empty epic), BusyOther with the other line when it does not,
// and BusyNone, writing nothing, when none runs. The error is UpgradeHolder's, for the run to die with:
// ps could not say whether the upgrade the file names still runs, so the code says nothing.
func Busy(d Deps, epic string) (int, error) {
	h, err := pidlock.UpgradeHolder(d.Lock, d.PidFile)
	if err != nil {
		return BusyNone, err
	}
	if h == "" {
		return BusyNone, nil
	}
	scope, rest, _ := strings.Cut(h, " ")
	if scope == lockAll || scope == lockScope(epic) {
		_, _ = fmt.Fprintf(d.Out, "swarm.sh upgrade already runs here (%s); this one started nothing\n", rest)
		return BusyCovers, nil
	}
	whole := epic
	if whole == "" {
		whole = "the whole project"
	}
	_, _ = fmt.Fprintf(d.Out, "swarm.sh upgrade already runs here for %s (%s): %s was not moved; run it again once the running one ends\n",
		scope, rest, whole)
	return BusyOther, nil
}

// Lock takes this project's upgrade, as upgrade_lock does: pidlock's Take links the line `<pid>
// <scope> <log>` into d.PidFile, the pid d.Lock.Pid's and the scope epic, - for every agent. It gives
// LockTaken once taken. While another upgrade holds it, Busy names that one: LockOther when it does not
// cover epic, else LockCovered. Take's error, or Busy's, is never a held lock: it comes back as it is,
// for the run to die with, as pid_lock exits with the entry's die.
func Lock(d Deps, log, epic string) (int, error) {
	line := strconv.Itoa(d.Lock.Pid) + " " + lockScope(epic) + " " + log
	held, err := pidlock.Take(d.Lock, d.PidFile, line, pidlock.UpgradeHolder)
	if err != nil {
		return LockCovered, err
	}
	if !held {
		return LockTaken, nil
	}
	code, err := Busy(d, epic)
	if code == BusyOther {
		return LockOther, nil
	}
	return LockCovered, err
}

// Unlock lets this project's upgrade go while this run still holds it, as upgrade_unlock does: it
// removes d.PidFile only while the first word of its first line is d.Lock.Pid. A file naming another
// pid stays, and so does one whose first line has no newline, as read -r fails on it. A removal that
// fails is let be, as rm -f's.
func Unlock(d Deps) {
	data, err := d.Lock.Store.ReadFile(d.PidFile)
	if err != nil {
		return
	}
	first, _, ok := strings.Cut(string(data), "\n")
	if !ok {
		return
	}
	words := strings.FieldsFunc(first, func(r rune) bool { return r == ' ' || r == '\t' })
	if len(words) == 0 || words[0] != strconv.Itoa(d.Lock.Pid) {
		return
	}
	_ = d.Lock.Store.Remove(d.PidFile)
}

// lockScope is epic's scope in the pid file and in Busy's test: - for every agent.
func lockScope(epic string) string {
	if epic == "" {
		return lockAll
	}
	return epic
}
