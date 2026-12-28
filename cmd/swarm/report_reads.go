package main

import (
	"context"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// reportReadsArgs is how many arguments _report-reads takes: <dir> <max-age>.
const reportReadsArgs = 2

// reportReadsUsage names _report-reads' arguments in its usage line.
const reportReadsUsage = "_report-reads takes <dir> <max-age seconds>, with one gh read a line on stdin, its words split by tabs, " +
	"or <dir> <max-age seconds> -- gh <args...>"

// pollSeparator ends the poll cache's own arguments, before gh's.
const pollSeparator = "--"

// notKept is the kept form's exit when the cache holds no answer young enough: the report deadline's
// cut (within's 142), as a read the deadline stopped would give.
const notKept = 142

func init() {
	// next's prefetch (next_queued.go) runs reportReads under the report's deadline. Its cache folder
	// comes as an argument, so it reads nothing of the frame.
	register("_report-reads", entry{run: reportReads})
}

// reportReads is the _report-reads entry: `_report-reads <dir> <max-age>`, with gh reads on stdin
// (report.ParseReads' form). It runs every read at once, report.ReadsAtOnce at most, each in a
// detached copy of the binary as `_report-read <dir> <max-age> -- <read>` runs it (report_read.go), so
// a read with an answer under <max-age> seconds old asks gh nothing and one that exits 0 is kept for
// the report's own read of it. A line may be a chain, its reads joined by --then, such as a repo's
// origin and then that repo's PR list, which the copy reads one after the other. It prints nothing of
// the reads and exits 0 once all have ended: a failed read is just not kept. It has no deadline of
// its own but its call's context, which ends at the report's deadline. The copies it
// started run on until each read ends or its max age passes, and keep what exits 0, so a read the
// deadline cut is kept all the same. A read not yet started then never starts. Bad arguments or
// input exit exitUsage with one line, and run nothing.
// The kept form, `_report-reads <dir> <max-age> -- gh <args...>`, prints the answer the cache keeps for
// that one read and exits 0, or exits notKept with nothing when there is none under <max-age> seconds
// old: it never starts gh, so a report takes a kept answer even past its deadline (cached_read). Nor
// does it wait while another reader holds that read's lock: it gives up at once (reportKept).
func reportReads(c *call) int {
	if len(c.args) > reportReadsArgs && c.args[reportReadsArgs] == pollSeparator {
		return reportKept(c)
	}
	if len(c.args) != reportReadsArgs {
		return c.die(exitUsage, reportReadsUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	input, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(exitUsage, "_report-reads: reading stdin: "+err.Error())
	}
	reads, err := report.ParseReads(string(input))
	if err != nil {
		return c.die(exitUsage, "_report-reads: "+err.Error())
	}
	head := []string{c.args[0], c.args[1], pollSeparator}
	ctx := c.readCtx()
	report.RunReads(reads, report.ReadsAtOnce, func(argv []string) {
		if ctx.Err() != nil {
			return
		}
		reportReadStart(ctx, c, append(append([]string{}, head...), argv...), nil, nil)
	})
	return 0
}

// noRun is the kept form's code host: it runs no gh, and gives every read notKept, which the poll
// cache keeps nothing for and passes on as its exit.
type noRun struct{}

func (noRun) Run(context.Context, ...string) iface.GhResult { return iface.GhResult{Exit: notKept} }

// contended is the panic the kept form's pause raises: the poll cache pauses only while another live
// reader holds the read's lock, and the kept form waits for no reader.
type contended struct{}

// reportKept is the kept form. A hit prints the kept answer and exits 0. A miss exits notKept, as
// noRun gives it, and so does a miss while another reader holds the lock: the cache's first pause
// panics with contended, which reportKept recovers, so the form never waits on that reader.
func reportKept(c *call) (code int) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(contended); !ok {
				panic(r)
			}
			code = notKept
		}
	}()
	d := merge.PollCmd{
		Host: noRun{}, Store: c.store, Pid: os.Getpid(), Stdout: c.stdout, Stderr: c.stderr,
		Pause: func(time.Duration) { panic(contended{}) },
	}
	return merge.PollCache(d, c.args)
}
