package main

// refs.go is the git and the bounds internal/base's FetchBranch runs with for the release forms
// (reader_release.go, reader_release_reads.go) and fix_main.go's newFixMain, and refsStopped, which ends a
// command's git when a signal comes.

import (
	"context"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// refsWaitEnv sets the bound of each read outside a report in place of base.RefReadWait, in within's
// seconds (at least 1, a word reading as 1). Only tests set it, as they set bash's REF_READ_WAIT before.
const refsWaitEnv = "SWARM_REF_READ_WAIT"

// refsSignalBase is what a read stopped by a signal exits with, plus the signal's number, as within
// exited 128 + n once it had killed the read's group.
const refsSignalBase = 128

// refsRepo is the git they run: in a process group of its own, which the end of its bound or of
// stop kills whole, as within's kill of the group did, so an ssh a hung fetch started dies with it.
func refsRepo(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} }

// refsStopped runs read with a stop that the first TERM, HUP or INT ends (stopContext), and gives read's
// exit. When a signal came, it gives refsSignalBase plus its number: git, in a group of its own, gets
// none of the signals the caller's group gets, so the stop's end kills that group, as within's handler
// did before it exited, and no read outlives the binary unbound.
func refsStopped(read func(stop context.Context) int) int {
	stop, release := stopContext(context.Background())
	defer release()
	code := read(stop)
	if stop.Err() == nil {
		return code
	}
	cause := context.Cause(stop)
	for _, s := range stops {
		if cause != nil && cause.Error() == s.name {
			return refsSignalBase + int(s.sig)
		}
	}
	return code
}

// refsReads is the time each of a fetch's reads may take. Under a report (status's: its deadline
// handed down in envReportEnd, as next's forms take it, envSet) each read gets the time left before that
// deadline, asked as it starts, so the ls-remote after a slow fetch gets only what is left; one with under
// a millisecond left never starts. A read cut there, or never started, is added to the skip file
// envReportSkip names, as status's git wrapper (report_read) added it; an empty name records none, as
// report_read's did, and so does a read a signal stopped (stop ended). Outside a report each read gets
// refsWait.
func refsReads(c *call, stop context.Context) base.Reads {
	if !envSet(envReportEnd) {
		wait := refsWait()
		return base.Reads{Bound: func() (time.Duration, bool) { return wait, true }}
	}
	w := reportwindow.Window{End: os.Getenv(envReportEnd), SkipFile: os.Getenv(envReportSkip)}
	return base.Reads{
		Bound: func() (time.Duration, bool) { return w.Left(clock.Real()) },
		Cut: func(read string) {
			// As report_read's echo >>, a skip file that cannot take the name loses it, not the answer.
			if stop.Err() == nil {
				_ = w.Cut(c.store, read)
			}
		},
	}
}

// refsWait is base.RefReadWait, or refsWaitEnv's seconds when it is set.
func refsWait() time.Duration {
	v := os.Getenv(refsWaitEnv)
	if v == "" {
		return base.RefReadWait
	}
	wait, _ := reportwindow.Bound(v, clock.Real())
	return wait
}

// refsGiven names the arguments an entry was given, for its usage line: how many, then each quoted.
func refsGiven(args []string) string {
	given := strconv.Itoa(len(args)) + " argument(s)"
	for i, a := range args {
		sep := " "
		if i == 0 {
			sep = ": "
		}
		given += sep + strconv.Quote(a)
	}
	return given
}
