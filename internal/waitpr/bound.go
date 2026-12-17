package waitpr

// One deadline over a whole call, as bash's within <left> covers a command and every process it starts
// (bin/lib/merge.sh's within): the check read's and the GraphQL pass's ci_gate call, its wait for the
// poll cache's lock and every gh run it makes.

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// BoundCut is within's exit for a call its time cut: wait-pr ends on it, naming the read that did not
// return.
const BoundCut = 142

// boundFloor is within's floor: a call given under a second, a deadline's last fraction, gets a second.
const boundFloor = time.Second

// boundDrain bounds how long a cut call waits, once its context has ended, for f to return. A gh run
// returns only once its kill has gone out, so waiting for f leaves no gh it started running on after
// the call, as within's kill of the whole group does; a f that ignores the end still lets the call
// return.
const boundDrain = 2 * time.Second

// boundRun runs f under one context that ends left from now, at least boundFloor, or when parent
// does, and gives what f wrote and its exit. Once that context ends it gives BoundCut and no output,
// as soon as f has returned or boundDrain has passed: f writes to a buffer of its own, which is
// dropped then, as within's kill drops the rest of a command's output. f returning after the context
// ended is a cut too.
func boundRun(parent context.Context, left time.Duration, f func(ctx context.Context, stdout io.Writer) int) (string, int) {
	ctx, cancel := context.WithTimeout(parent, max(left, boundFloor))
	defer cancel()
	type boundDone struct {
		out  string
		code int
	}
	done := make(chan boundDone, 1)
	go func() {
		var b bytes.Buffer
		code := f(ctx, &b)
		done <- boundDone{out: b.String(), code: code}
	}()
	select {
	case r := <-done:
		if ctx.Err() != nil {
			return "", BoundCut
		}
		return r.out, r.code
	case <-ctx.Done():
		drain, stop := context.WithTimeout(context.Background(), boundDrain)
		defer stop()
		select {
		case <-done:
		case <-drain.Done():
		}
		return "", BoundCut
	}
}

// boundHost is host with every run also ended by ctx, the call's bound, whatever context the caller of
// Run passes: within kills each gh its command starts, and a ci_gate mode passes its own context.
type boundHost struct {
	host iface.CodeHost
	ctx  context.Context
}

var _ iface.CodeHost = boundHost{}

// Run runs h.host's Run under a context that ends when ctx or h.ctx does.
func (h boundHost) Run(ctx context.Context, args ...string) iface.GhResult {
	joined, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(h.ctx, func() { cancel(context.Cause(h.ctx)) })
	defer func() {
		stop()
		cancel(nil)
	}()
	return h.host.Run(joined, args...)
}
