package main

// fix_notes.go is the _main-notes and _run-fail-lines entries: bash's main_notes and run_fail_lines
// (bin/lib/merge.sh) each run one in one binary_run line, so internal/fixmain's MainNotes and
// RunFailLines are the one copy of what merge says of a green base's warnings and flaky runs, and of
// how it reads a failed run's FAIL lines.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fixNotesMainArgs is how many arguments _main-notes takes, and fixNotesRunArgs how many _run-fail-lines
// takes before its optional [attempt].
const (
	fixNotesMainArgs = 3
	fixNotesRunArgs  = 3
)

// The settings the two entries read: the seconds between reads of a run's status, and how long
// _main-notes' log reads may take in all.
const (
	fixNotesPollEnv = "SWARM_MERGE_POLL"
	fixNotesWaitEnv = "SWARM_FIX_MAIN_LOG_SECONDS"
)

// fixNotesBadWait is _main-notes' exit on a log wait it cannot read, as bash's failed $(( )) gave.
// fixNotesUnread and fixNotesDeadline are run_fail_lines' exits 1 and 2, which fix_main tells apart.
const (
	fixNotesBadWait  = 1
	fixNotesUnread   = 1
	fixNotesDeadline = 2
)

// fixNotesHost is the gh both entries read through: in a process group of its own, which the end of a
// read's time kills whole, as within killed gh and all it ran.
var fixNotesHost iface.CodeHost = gh.Host{Group: true}

func init() {
	register("_main-notes", entry{needsFrame: true, run: func(c *call) int {
		return refsStopped(func(stop context.Context) int { return fixNotesMain(c, stop, fixNotesHost) })
	}})
	register("_run-fail-lines", entry{run: func(c *call) int {
		return refsStopped(func(stop context.Context) int { return fixNotesRun(c, stop, fixNotesHost) })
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

// fixNotesRun is the _run-fail-lines entry, `<owner/repo> <run id> <end> [attempt]`: RunFailLines, one
// line of stdout for each FAIL line. <end> is the seconds left before the reads must end, as bash's
// SECONDS means nothing here; at 0 or less no gh starts. It exits 0, fixNotesUnread when gh fails, and
// fixNotesDeadline at <end>, the last with one line on stderr when the cause is a poll setting that is no
// number of seconds. An <end> that is no number, or another number of arguments, exits exitUsage with one
// line on stderr.
func fixNotesRun(c *call, stop context.Context, host iface.CodeHost) int {
	n := len(c.args)
	if n != fixNotesRunArgs && n != fixNotesRunArgs+1 {
		return c.die(exitUsage, "_run-fail-lines takes <owner/repo> <run id> <end> [attempt], and was given "+
			strconv.Itoa(n)+" argument(s)")
	}
	left, err := time.ParseDuration(c.args[2] + "s")
	if err != nil {
		return c.die(exitUsage, "_run-fail-lines: <end> is no number of seconds: "+strconv.Quote(c.args[2]))
	}
	attempt := ""
	if n > fixNotesRunArgs {
		attempt = c.args[fixNotesRunArgs]
	}
	lines, err := fixNotesLogs(stop, host).RunFailLines(c.args[0], c.args[1], clock.Real().Add(left), attempt)
	switch {
	case errors.Is(err, fixmain.ErrLogUnread):
		return fixNotesUnread
	case errors.Is(err, fixmain.ErrLogDeadline):
		return fixNotesDeadline
	case err != nil:
		return c.die(fixNotesDeadline, "_run-fail-lines: "+err.Error())
	}
	for _, line := range lines {
		_, _ = fmt.Fprintln(c.stdout, line)
	}
	return 0
}

// fixNotesLogs is the Logs both entries read with: gh through host, each read and sleep also cut once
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
