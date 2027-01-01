package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportcache"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

func init() {
	// next's queued: lines (next_queued.go) run it under the report's deadline, and _report-reads
	// runs its detached form for each read of next's prefetch. Its cache folder comes as an argument,
	// so it reads nothing of the frame.
	register("_report-read", entry{run: reportRead})
}

// reportRead is the _report-read entry: `_report-read <dir> <max-age> -- gh <args...>`, with
// `--then gh <args...>` after it for each later read of a chain (reportcache.Parse). It runs the reads
// in a detached copy of the binary (reportReadStart), prints what the last read printed and exits
// as it did. When the report's deadline kills this process, the copy goes on: each read ends, or is
// cut at the max age or the report's deadline, whichever is longer (reportcache's Bound), and an answer that exits 0 is kept in <dir>, as a read that
// finished in time is. Arguments that do not parse exit exitUsage with one line, and run nothing.
// The detached form is `_report-read --fill <dir> <max-age> -- <reads>` (reportReadFill).
func reportRead(c *call) int {
	if len(c.args) > 0 && c.args[0] == reportcache.FillFlag {
		// A write to a reader that has gone then fails, and the fill drops it.
		signalsIgnorePipe()
		return reportReadFill(c, c.args[1:])
	}
	if _, err := reportcache.Parse(c.args); err != nil {
		return c.die(exitUsage, err.Error())
	}
	return reportReadStart(context.Background(), c, c.args, c.stdout, c.stderr)
}

// reportReadStart runs the detached form on args (<dir> <max-age> -- <reads>) through bridge.go's
// bridgeDetached, its output to stdout and stderr (nil for none), and returns its exit code, or
// bridgeCutExit once ctx ends first, the copy left running.
func reportReadStart(ctx context.Context, c *call, args []string, stdout, stderr io.Writer) int {
	return c.bridgeDetached(ctx, append([]string{"_report-read", reportcache.FillFlag}, args...), stdout, stderr)
}

// reportReadFill is the detached form: it runs the fill's reads through the poll cache in <dir>, each
// gh run bounded by the max age or the report's deadline (next.go's nextEnvSeconds), whichever is longer,
// and holds what they print until the last has ended, so the answer is
// kept before a write to a reader that has gone could stop it. Such a write then fails and is
// dropped, as reportRead ignores SIGPIPE first. It exits as the last read did.
func reportReadFill(c *call, args []string) int {
	f, err := reportcache.Parse(args)
	if err != nil {
		return c.die(exitUsage, err.Error())
	}
	var errs bytes.Buffer
	// gh in a group of its own, so the bound's kill ends every program a gh wrapper started too. Under a
	// project its REST reads are conditional, so a list asked for again costs nothing while it is unchanged.
	host := iface.CodeHost(gh.Host{Group: true})
	if project, ok := strings.CutSuffix(f.Dir, nextCacheDir); ok {
		host = ghEnvConditional(host, project)
	}
	d := merge.PollCmd{
		Host:  reportReadBound{host: host, bound: f.Bound(reportwindow.Seconds(os.Getenv(nextEnvSeconds)))},
		Store: c.store, Pid: os.Getpid(),
		Pause: clock.Sleep, Stderr: &errs,
	}
	out, code := f.Run(func(read []string) (string, int) {
		var got bytes.Buffer
		d.Stdout = &got
		code := merge.PollCache(d, f.Args(read))
		return got.String(), code
	})
	_, _ = c.stderr.Write(errs.Bytes())
	_, _ = c.stdout.Write([]byte(out))
	return code
}

// reportReadBound is a code host whose every gh run ends at bound, unless bound is 0.
type reportReadBound struct {
	host  iface.CodeHost
	bound time.Duration
}

func (b reportReadBound) Run(ctx context.Context, args ...string) iface.GhResult {
	if b.bound <= 0 {
		return b.host.Run(ctx, args...)
	}
	ctx, cancel := context.WithTimeout(ctx, b.bound)
	defer cancel()
	return b.host.Run(ctx, args...)
}
