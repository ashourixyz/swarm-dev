package main

// status_cmd.go is swarm.sh status's entry, which bin/swarm.sh's dispatch runs in the binary through
// its marker bin/ported/status, as
//
//	status <all> <asks> <starts per review>
//
// <all> is status's own argument: --all lists the blocked rows, and anything else, "" included, counts
// them, as status_report read its "${1:-}". <asks> and <starts per review> are the two bash constants
// no_agent_from handed _no-agent-lines, NO_AGENT_ASKS and STARTS_PER_REVIEW, which dispatch passes, as
// lead_queue passes them to _lead-queue. The entry runs internal/status.Report over statusDeps
// (status.go), the Stacked section through stackedDeps (stacked.go), under the report's window, and
// reads SWARM_REPORT_TIMES itself (nextReportTimes).
//
// At its start it hands signals.go's report catch the report's cleanup (statusWire.remove: the agents
// file, the skip file and the sessions file), and every read runs under the context the catch gives
// (call.ctx). A TERM, HUP or INT cancels it, so each read in flight is killed and each later one fails at
// once; once the entry returns, the catch removes the files and exits 128+N, as report_cleanup's EXIT
// trap ended bash's status. When next's step cannot be worked out, the report stops there and the
// entry exits 1, as bash's status_report died under set -e (statusWire.next). SIGPIPE is ignored, so a reader that stops early leaves the report to run
// to its end and its cleanup. From the signal on, the report prints nothing more (statusMuted): the lines
// its cancelled reads would still give say what no read found. bin/lib/binary.sh's binary_run relays
// the signal from swarm.sh to the binary (BINARY_RELAY_ENTRIES), which would otherwise never get it.
//
// It exits 0 once the report is printed, 1 when the report's deadline cannot start or next's step cannot
// be worked out, and exitUsage when it is not given its three arguments.

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/status"
)

// statusEntry is the entry's name.
const statusEntry = "status"

// statusArgs is how many arguments the entry takes: <all> <asks> <starts per review>.
const statusArgs = 3

// statusUsage names the entry's arguments in its usage line.
const statusUsage = "takes <all> <asks> <starts per review>"

// statusCatch is signalsReportCatch's form: a test swaps in an exit that returns.
type statusCatch func(parent context.Context, cleanup func(), exit func(int)) (context.Context, func())

func init() {
	register(statusEntry, entry{needsFrame: true, timed: true, run: func(c *call) int {
		// A reader that stops early makes a write fail, where Go would end the run with SIGPIPE before
		// the report removed its files: the report goes on to its end and its cleanup.
		signalsIgnorePipe()
		return statusRun(c, signalsReportCatch, os.Exit)
	}})
}

// statusRun is the status entry over c, its signals caught by catch, which calls exit with 128+N.
func statusRun(c *call, catch statusCatch, exit func(int)) int {
	in, err := statusArgsIn(c.args)
	if err != nil {
		return c.die(exitUsage, statusEntry+": "+err.Error())
	}
	s := &statusWire{c: c, in: in}
	ctx, stop := catch(context.Background(), s.remove, exit)
	defer stop()
	c.ctx = ctx // before the report starts: next's wire takes its copy of the call then
	shown, halt := context.WithCancel(ctx)
	defer halt()
	s.halt = halt
	d := s.deps()
	d.Out, d.Err = statusMuted{ctx: shown, w: c.stdout}, statusMuted{ctx: shown, w: c.stderr}
	if err := status.Report(d); err != nil {
		return c.die(1, err.Error())
	}
	if s.stepErr != nil {
		return 1 // the step's warning said why
	}
	return 0
}

// statusArgsIn is the entry's arguments as what status reads, or an error naming what it was given.
func statusArgsIn(args []string) (statusIn, error) {
	if len(args) != statusArgs {
		return statusIn{}, errors.New(statusUsage + ", and was given " + strconv.Quote(strings.Join(args, " ")))
	}
	n, err := strconv.Atoi(args[2])
	if err != nil || n < 0 {
		return statusIn{}, errors.New("<starts per review> is a whole number, not " + strconv.Quote(args[2]))
	}
	return statusIn{all: args[0], asks: strings.Fields(args[1]), perReview: n}, nil
}

// statusMuted writes to w until ctx ends, then takes each write and drops it: once a signal has
// cancelled the report's reads, what they give is not what status read, so none of it is printed; and
// once next's step could not be worked out, the report has stopped, as bash's did.
type statusMuted struct {
	ctx context.Context
	w   io.Writer
}

// Write is w's write while ctx runs, and once it has ended a write of nothing that reports p taken, so
// the report goes on to its end and its cleanup.
func (m statusMuted) Write(p []byte) (int, error) {
	if m.ctx.Err() != nil {
		return len(p), nil
	}
	return m.w.Write(p)
}
