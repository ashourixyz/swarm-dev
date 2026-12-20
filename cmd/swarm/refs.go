package main

// refs.go is the _fetch-branch and _ref-in entries: bash's fetch_branch and ref_in (bin/lib/merge.sh)
// each run one in a single binary_run line, so internal/base's FetchBranch and RefIn are the one copy
// of their rules. stacked_parent and stacked_child fetch through the first, and the release forms in
// reader_release.go and reader_release_reads.go, and fix_main.go's newFixMain, run its fetch in-process;
// stacked_parent and stacked_child ask ancestry through the second.

import (
	"context"
	"os"
	"strconv"
	"strings"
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

// How many arguments each entry takes.
const (
	refsFetchArgs = 2 // <dir> <branch>
	refsInArgs    = 3 // <dir> <ref> <branch>
)

// refsOption starts a word git would read as an option.
const refsOption = "-"

// refsSignalBase is what a read stopped by a signal exits with, plus the signal's number, as within
// exited 128 + n once it had killed the read's group.
const refsSignalBase = 128

// refsRepo is the git both entries run: in a process group of its own, which the end of its bound or of
// stop kills whole, as within's kill of the group did, so an ssh a hung fetch started dies with it.
func refsRepo(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} }

func init() {
	// Neither needs the frame: each reads its arguments, the environment and git, and nothing else.
	register("_fetch-branch", entry{run: func(c *call) int { return refsFetchBranch(c, refsRepo) }})
	register("_ref-in", entry{run: func(c *call) int { return refsRefIn(c, refsRepo) }})
}

// refsFetchBranch is the _fetch-branch entry, which bash's fetch_branch runs as `binary_run _fetch-branch
// <dir> <branch>`: it fetches origin's <branch> into origin/<branch> in <dir> (base.FetchBranch) and
// exits as that returns: 0 fetched, 2 origin answered and has no such branch, 1 for anything else. Its
// reads keep to refsReads' bounds. git runs with this process's environment, so the GIT_TERMINAL_PROMPT
// and GIT_SSH_COMMAND stacked_lines sets reach it. A wrong number of arguments, or an empty <dir> (git -C
// "" would read the cwd's repo), exits 1 with one line, never 2: stacked_parent and stacked_child read 2
// as a branch origin lacks, and stacked_child would then check the child's local branch in place of
// origin's. A TERM, HUP or INT ends the read at once (refsStopped).
func refsFetchBranch(c *call, repo func(context.Context) iface.Repo) int {
	if len(c.args) != refsFetchArgs || c.args[0] == "" {
		return c.die(base.FetchFailed, "_fetch-branch takes <dir> <branch>, the dir not empty, and was given "+refsGiven(c.args))
	}
	return refsStopped(func(stop context.Context) int {
		return base.Refs{Repo: repo(stop), Dir: c.args[0]}.FetchBranch(c.args[1], refsReads(c, stop))
	})
}

// refsRefIn is the _ref-in entry, which bash's ref_in runs as `binary_run _ref-in <dir> <ref> <branch>`:
// it exits 0 when <ref>'s head is in <branch> in <dir>, 1 when it is not, and 2 when git cannot tell
// (base.RefIn). merge-base runs within refsWait, under a report too, as ref_in's within did. A wrong
// number of arguments, an empty <dir>, or a <ref> or <branch> that git would read as an option exits 2
// with one line: the cannot-tell answer, which every caller already reads as no answer. A TERM, HUP or
// INT ends the read at once (refsStopped).
func refsRefIn(c *call, repo func(context.Context) iface.Repo) int {
	if len(c.args) != refsInArgs || c.args[0] == "" {
		return c.die(base.RefInUnknown, "_ref-in takes <dir> <ref> <branch>, the dir not empty, and was given "+refsGiven(c.args))
	}
	ref, branch := c.args[1], c.args[2]
	if strings.HasPrefix(ref, refsOption) || strings.HasPrefix(branch, refsOption) {
		return c.die(base.RefInUnknown, "_ref-in: '"+ref+"' or '"+branch+"' starts with "+refsOption+", which git would read as an option")
	}
	return refsStopped(func(stop context.Context) int {
		return base.Refs{Repo: repo(stop), Dir: c.args[0]}.RefIn(ref, branch, refsWait())
	})
}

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

// refsReads is the time each of _fetch-branch's reads may take. Under a report (status's: its deadline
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
