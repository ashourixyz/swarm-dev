package herdr

import (
	"context"
	"os/exec"
)

// Sleep runs sleep from PATH with arg as given, such as 20 or 0.600, stdin and output on the null
// device, as bash's pauses run it, so a test's stub sleep logs and steers each pause. sleep is killed
// when ctx or r.Ctx ends. The error is for a sleep that could not start, that failed, or that a
// context's end cut short.
func (r Runner) Sleep(ctx context.Context, arg string) error {
	ctx, cancel := sleepJoin(r, ctx)
	defer cancel()
	return exec.CommandContext(ctx, "sleep", arg).Run()
}

// sleepJoin is ctx, ended too when r.Ctx ends, so a method that takes the caller's context still
// keeps Runner's word that r.Ctx is the parent of each run's context. Call the cancel it gives.
func sleepJoin(r Runner, ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(r.parent(), cancel)
	return ctx, func() { stop(); cancel() }
}
