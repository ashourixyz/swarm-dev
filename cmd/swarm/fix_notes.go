package main

// fix_notes.go is the _main-notes entry, which merge runs once CI on the base is green, so internal/fixmain's
// MainNotes is the one copy of what merge says of a green base's warnings and flaky runs. Its RunFailLines,
// how a failed run's FAIL lines are read, runs in the binary alone: MainNotes and the fix-main story read
// through it.

import (
	"context"
	"io"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fixNotesMainArgs is how many arguments _main-notes takes.
const fixNotesMainArgs = 3

// The settings _main-notes reads: the seconds between reads of a run's status, and how long its log reads
// may take in all.
const (
	fixNotesPollEnv = "SWARM_MERGE_POLL"
	fixNotesWaitEnv = "SWARM_FIX_MAIN_LOG_SECONDS"
)

// fixNotesBadWait is _main-notes' exit on a log wait it cannot read, as bash's failed $(( )) gave.
const fixNotesBadWait = 1

// fixNotesHost is the gh _main-notes reads through: in a process group of its own, which the end of a
// read's time kills whole, as within killed gh and all it ran.
var fixNotesHost iface.CodeHost = gh.Host{Group: true}

func init() {
	register("_main-notes", entry{needsFrame: true, run: func(c *call) int {
		return refsStopped(func(stop context.Context) int { return fixNotesMain(c, stop, fixNotesHost) })
	}})
}

// fixNotesMain is the _main-notes entry, `<owner/repo> <target> <ok>`: MainNotes over <ok>, ci_gate
// main's ok, its flake events appended to events.tsv under <target> (MERGE_TARGET: the story, or the PR
// under --board or --release) as record_event does. It exits 0, or fixNotesBadWait with one line on stderr
// and nothing printed when the log wait setting is no whole number of seconds, which stops the merge as
// bash's arithmetic error did. Another number of arguments exits exitUsage with one line on stderr. Once
// stop ends it prints and logs nothing more, any gh is killed, and refsStopped gives the signal's code.
func fixNotesMain(c *call, stop context.Context, host iface.CodeHost) int {
	if len(c.args) != fixNotesMainArgs {
		return c.die(exitUsage, "_main-notes takes <owner/repo> <target> <ok>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	l := fixNotesLogs(stop, host)
	l.Stdout = fixNotesOut{to: c.stdout, stop: stop}
	l.Record = func(command, target, outcome string) {
		if stop.Err() == nil {
			_ = log.Append(clock.Real(), command, target, outcome) // a lost line never fails the merge, as record_event
		}
	}
	if err := l.MainNotes(c.args[0], c.args[1], c.args[2]); err != nil {
		return c.die(fixNotesBadWait, "_main-notes: "+err.Error())
	}
	return 0
}

// fixNotesLogs is the Logs _main-notes reads with: gh through host, each read and sleep also cut once
// stop ends, and the two settings as the environment has them.
func fixNotesLogs(stop context.Context, host iface.CodeHost) fixmain.Logs {
	return fixmain.Logs{
		Host: watchHost{host: host, ctx: stop},
		Now:  clock.Real, Sleep: releaseUpgradeSleep(stop, clock.Sleep),
		Poll: os.Getenv(fixNotesPollEnv), Wait: os.Getenv(fixNotesWaitEnv),
	}
}

// fixNotesOut is stdout until stop ends, then nowhere: a read a signal cut is no sign that the failed
// attempt had no FAIL line, so no flaky: line says so.
type fixNotesOut struct {
	to   io.Writer
	stop context.Context
}

func (o fixNotesOut) Write(p []byte) (int, error) {
	if o.stop.Err() != nil {
		return len(p), nil
	}
	return o.to.Write(p)
}
