package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/usage"
)

// The options _usage-estimate takes after <projects>, each with one value.
const (
	usageWarnOpt    = "--warn"
	usageStateOpt   = "--state"
	usageEveryOpt   = "--every"
	usageReadingOpt = "--reading"
)

// usageForm is _usage-estimate's argument form, for its usage line.
const usageForm = "<projects> --warn <percent> --state <dir> [--every <seconds>] [--reading <file>]"

// usageFailed is _usage-estimate's exit code for a reading that is not UTF-8 and for a state file
// it could not write, where usage_estimate.py stopped on a traceback with exit 1.
const usageFailed = 1

// nanosPerSecond turns the clock's nanoseconds into the epoch seconds the estimate takes.
const nanosPerSecond = 1e9

func init() {
	// bash's usage_line (bin/lib/lifecycle.sh) runs it under within, which execs a file and hands no
	// frame, in place of bin/lib/usage_estimate.py's --warn form.
	register("_usage-estimate", entry{needsFrame: false, run: usageEstimate})
}

// usageEstimate is the _usage-estimate entry, which usage_line runs as
// `within <seconds> <binary> _usage-estimate <projects> --warn <percent> --state <dir> --every <seconds>
// --reading <file>`. It is one usage.Warn poll at the real clock's now, over the session logs under
// <projects> and the reading in <file>: the reading's warning on stderr, the usage: line on stdout, and
// the state files under <dir>. --every is 0 when not given, and with no --reading there is no reading.
// It reads only its arguments. A reading that is not UTF-8, or a state file it cannot write, exits
// usageFailed with one line on stderr, after whatever the poll printed first. The JSON form (no --warn)
// had no swarm.sh caller and is not ported: it, and any other form, exit exitUsage with one line.
func usageEstimate(c *call) int {
	opts, ok := usageOpts(c.args)
	if !ok {
		return c.die(exitUsage, "_usage-estimate takes "+usageForm)
	}
	pct, err1 := strconv.ParseFloat(opts[usageWarnOpt], 64)
	every, err2 := strconv.ParseFloat(opts[usageEveryOpt], 64)
	if err1 != nil || err2 != nil {
		return c.die(exitUsage, fmt.Sprintf("_usage-estimate: --warn %q and --every %q must be numbers", opts[usageWarnOpt], opts[usageEveryOpt]))
	}
	a := usage.WarnArgs{Projects: c.args[0], State: opts[usageStateOpt], Percent: pct, Every: every}
	if path, ok := opts[usageReadingOpt]; ok {
		r, problem, err := usage.ReadReading(c.store, path)
		if err != nil {
			return c.die(usageFailed, "_usage-estimate: "+err.Error())
		}
		a.Reading, a.Problem = r, problem
	}
	now := float64(clock.Real().UnixNano()) / nanosPerSecond
	w, err := usage.Warn(c.store, a, now)
	// A stream that fails to take a line cannot change what bash reads, the exit code and the state files.
	if w.Warning != "" {
		_, _ = fmt.Fprintln(c.stderr, w.Warning)
	}
	if w.Line != "" {
		_, _ = fmt.Fprintln(c.stdout, w.Line)
	}
	if err != nil {
		return c.die(usageFailed, "_usage-estimate: "+err.Error())
	}
	return 0
}

// usageOpts reads args as <projects> and then option and value pairs, each option one of the four
// once, --warn and --state required. --every is "0" when not given. It gives false for any other form.
func usageOpts(args []string) (map[string]string, bool) {
	if len(args) == 0 || len(args)%2 == 0 {
		return nil, false
	}
	opts := map[string]string{usageEveryOpt: "0"}
	seen := map[string]bool{}
	for i := 1; i < len(args); i += 2 {
		k := args[i]
		switch k {
		case usageWarnOpt, usageStateOpt, usageEveryOpt, usageReadingOpt:
		default:
			return nil, false
		}
		if seen[k] {
			return nil, false
		}
		seen[k] = true
		opts[k] = args[i+1]
	}
	return opts, seen[usageWarnOpt] && seen[usageStateOpt]
}
