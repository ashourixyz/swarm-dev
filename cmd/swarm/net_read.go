package main

// net_read.go is the _net-read and _net-error entries: bash's net_read and net_error (bin/lib/merge.sh)
// run them in one binary_run line each, so internal/merge's NetRead and NetError are the one copy of
// their rules for merge_gh, ci_green, head_green and red_base.

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

func init() {
	register("_net-error", entry{run: netErrorEntry})
	register("_net-read", entry{run: func(c *call) int { return netReadEntry(c, netReadHost) }})
}

// netReadHost is the gh both of _net-read's forms read through: in a process group of its own, which
// the read's deadline or a stop kills whole, as within killed gh and all it ran.
var netReadHost iface.CodeHost = gh.Host{Group: true}

// netReadUsage is _net-read's usage line.
const netReadUsage = "_net-read takes <seconds|-> <code|-> gh <args>... or <seconds|-> <code|-> ci_gate <mode> <owner/repo> [<arg>...]"

// netReadNoStart is a try's exit when gh could not start, as within's failed exec and bash's
// command not found give it.
const netReadNoStart = 127

// netErrorUsage is _net-error's exit when it is not given one argument: neither yes (0) nor no (1),
// which every caller reads as no.
const netErrorUsage = 2

// netErrorEntry is `_net-error <text>`: it exits 0 when <text> is a failure on the network
// (merge.NetError) and 1 when it is not, printing nothing.
func netErrorEntry(c *call) int {
	if len(c.args) != 1 {
		return c.die(netErrorUsage, "_net-error takes <text>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if merge.NetError(c.args[0]) {
		return 0
	}
	return 1
}

// netReadEntry is `_net-read <seconds|-> <code|-> gh <args>...|ci_gate <args>...`: bash's net_read,
// merge.NetRead making the read. gh runs through host; ci_gate runs in-process (merge.CIGate, with
// ciGateDeps but host and the read's context), so it keeps its unscaled sleep. It prints the last
// try's stdout, then its stderr on stderr, and exits as it did: 142 for one the deadline cut, and
// merge.NetFailed with NetRead's one line when every try failed on the network. A TERM, HUP or INT
// kills gh's group and exits 128 plus its number (refsStopped), as within did. Bad arguments, and a
// nap that cannot be scaled, exit 1 with the line on stderr.
func netReadEntry(c *call, host iface.CodeHost) int {
	if len(c.args) < 3 {
		return c.die(1, netReadUsage)
	}
	o, ok := netReadOpts(c.args[0], c.args[1])
	try := netReadTry(c, host, c.args[2], c.args[3:])
	if !ok || try == nil {
		return c.die(1, netReadUsage+", and was given "+strings.Join(c.args, " "))
	}
	return refsStopped(func(stop context.Context) int {
		got, err := merge.NetRead(stop, o, try)
		if err != nil {
			return c.die(1, "_net-read: "+err.Error())
		}
		// As net_read's printf and cat: a stream that cannot take the output cannot be told so.
		_, _ = io.WriteString(c.stdout, got.Stdout)
		_, _ = io.WriteString(c.stderr, got.Stderr)
		return got.Code
	})
}

// netReadOpts reads <seconds> and <code>: each a whole number, or - for none (NetReadOpts' Unbound
// and AnyCode). Its naps are clock.Nap's, scaled. It reports false for any other word.
func netReadOpts(seconds, code string) (merge.NetReadOpts, bool) {
	o := merge.NetReadOpts{Unbound: seconds == "-", AnyCode: code == "-", Nap: clock.Nap}
	var err error
	if !o.Unbound {
		if o.Seconds, err = strconv.Atoi(seconds); err != nil {
			return o, false
		}
	}
	if !o.AnyCode {
		if o.Code, err = strconv.Atoi(code); err != nil {
			return o, false
		}
	}
	return o, true
}

// netReadTry is one try of the read form names, gh or ci_gate, with args; nil for any other form.
func netReadTry(c *call, host iface.CodeHost, form string, args []string) func(context.Context) merge.NetTry {
	switch form {
	case "gh":
		return func(ctx context.Context) merge.NetTry { return netReadGh(host.Run(ctx, args...)) }
	case "ci_gate":
		return func(ctx context.Context) merge.NetTry {
			var out, errs bytes.Buffer
			d := ciGateDeps(c)
			d.Host, d.Context, d.Stdout, d.Stderr = host, ctx, &out, &errs
			code := merge.CIGate(d, args)
			if ctx.Err() != nil {
				// within KILLed a ci_gate the deadline cut before it printed its answer.
				return merge.NetTry{Code: merge.NetCut}
			}
			return merge.NetTry{Stdout: out.String(), Stderr: errs.String(), Code: code}
		}
	}
	return nil
}

// netReadGh is a gh run as a try: its output, and its exit as bash's $? gives it (128 plus a signal's
// number, netReadNoStart with its reason on stderr for a gh that could not start, merge.NetCut for one
// the deadline cut).
func netReadGh(r iface.GhResult) merge.NetTry {
	t := merge.NetTry{Stdout: string(r.Stdout), Stderr: string(r.Stderr), Code: r.Exit}
	switch {
	case r.CutShort:
		t.Code = merge.NetCut
	case r.Signal != 0:
		t.Code = refsSignalBase + r.Signal
	case r.NoStart != nil:
		t.Code, t.Stderr = netReadNoStart, "gh: "+r.NoStart.Error()+"\n"
	}
	return t
}
