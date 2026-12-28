package merge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ciError is the Python ci_gate's CI_ERROR: the exit of a run that ends in error, whatever its mode.
const ciError = 3

// fixedWalk is the Python ci_gate's FIXED_WALK: the board-only commits fixed steps back over to the commit it
// judges.
const fixedWalk = 20

// mainMode is the mode that runs a name with no mode of its own, as the Python ci_gate's last arm runs
// main_ci for every name the arms before it do not take.
const mainMode = "main"

// Deps is what a mode works through. The Python ci_gate reads time.time() and sleeps with time.sleep, which
// neither a test's pinned clock nor the sleep scale reaches, so the wiring passes the real clock and
// an unscaled sleep. A mode writes only the paths its caller names, as the Python ci_gate does; the refusal of
// the project the tests forbid is the frame's (bin/swarm.sh), which every bash caller passes first.
type Deps struct {
	Host   iface.CodeHost
	Store  iface.Store
	Getenv func(key string) string // the environment, as os.Getenv reads it
	Now    func() time.Time
	Sleep  func(time.Duration)
	// Pid is the process's own pid, which a poll cache lock it takes holds. A rules package may not
	// read it, so the wiring passes it.
	Pid    int
	Stdout io.Writer // what the Python ci_gate prints, its answer and its error line among them
	Stderr io.Writer // what it prints to sys.stderr: main's warnings
	// StopContext and IgnoreStops are functions because this package imports no os/signal: the
	// wiring's signals.go is the one file that may. StopContext returns a context that the first
	// TERM, HUP or INT cancels, with the signal's name (SIGTERM, SIGHUP or SIGINT) as its cause's
	// text, as the Python ci_gate's Stopped carries it, and a release. From that signal on the three are
	// ignored, so the stop it starts runs to the end. queued waits under it.
	StopContext func(parent context.Context) (context.Context, context.CancelFunc)
	// IgnoreStops runs f with TERM, HUP and INT ignored, and they stay ignored until the process
	// exits, as stop_pr never undoes its SIG_IGN. stop runs inside it. In merge, before any signal has
	// come, they are caught instead, and the first is acted on once f returns (ignoreStops in signals.go).
	IgnoreStops func(f func())
	// Context bounds the call: every gh call a mode makes derives its context from it, a wait on another
	// reader's poll cache lock ends with it, and so does each Sleep between reads (cigateSleep), so a
	// caller's deadline or stop ends the whole call. nil is context.Background, which never ends
	// (cigateContext).
	Context context.Context
}

// Mode is one ci_gate subcommand. It runs on repo, the <owner/repo> argument, with the arguments
// after it, and prints to d.Stdout and d.Stderr. It returns its exit code, or an error, which ends the
// run as the Python ci_gate's except arm ends it.
type Mode func(d Deps, repo string, args []string) (int, error)

// modes is the registry, by mode name. Each mode's file adds its mode from an init with
// registerMode, so a port adds a file and edits no shared line.
var modes = map[string]Mode{}

// registerMode adds m to the registry as name. It panics when the registry already holds name: two
// files that claim one name would leave the mode to whichever init ran last.
func registerMode(name string, m Mode) {
	if _, held := modes[name]; held {
		panic("merge: two modes register the name " + name)
	}
	modes[name] = m
}

// CIGate runs the Python ci_gate's command line, <mode> <owner/repo> [<arg>...], through the registry, and
// returns its exit code. When d.Getenv names a workflow-file cache (wfCacheWrap), workflow reads at a
// commit go through it. When d.Getenv sets the poll cache up (newPollOn), every mode's
// pages reads go through it, as the Python ci_gate's pages reads do: the host becomes a pollHost. The
// pollHost goes outside, so pages still finds it. With d.Context set, each sleep ends with it.
func CIGate(d Deps, args []string) int {
	if d.Context != nil && d.Sleep != nil {
		d.Sleep = cigateSleep(d.Context, d.Sleep)
	}
	d.Host = wfCacheWrap(d)
	if on := newPollOn(d); on.c != nil {
		d.Host = pollHost{CodeHost: d.Host, on: on}
	}
	return runMode(modes, d, args)
}

// cigateContext is d.Context, or context.Background when d has none.
func cigateContext(d Deps) context.Context {
	if d.Context == nil {
		return context.Background()
	}
	return d.Context
}

// cigateSleep is sleep cut short by ctx, as queued's nap cuts its own: sleep runs in the background,
// and the returned sleep returns at whichever ends first, sleep or ctx. The read after a sleep that
// ctx ended is then cut short too, so the mode ends.
func cigateSleep(ctx context.Context, sleep func(time.Duration)) func(time.Duration) {
	return func(d time.Duration) {
		slept := make(chan struct{})
		go func() {
			sleep(d)
			close(slept)
		}()
		select {
		case <-slept:
		case <-ctx.Done():
		}
	}
}

// runMode runs args[0]'s mode of reg, or reg's main mode when args[0] has none. With fewer than two
// arguments, with neither mode, or when the mode returns an error, it prints `error <text>` on
// d.Stdout and returns ciError. The Python ci_gate prints its IndexError's text for the missing arguments;
// no bash caller leaves them out, so the text here is the Go's own.
func runMode(reg map[string]Mode, d Deps, args []string) int {
	if len(args) < 2 {
		return fail(d.Stdout, errors.New("ci_gate takes <mode> <owner/repo> [<arg>...]"))
	}
	m, ok := reg[args[0]]
	if !ok {
		m, ok = reg[mainMode]
	}
	if !ok {
		return fail(d.Stdout, fmt.Errorf("ci_gate has no mode '%s', and no %s mode to run in its place", args[0], mainMode))
	}
	code, err := m(d, args[1], args[2:])
	if err != nil {
		return fail(d.Stdout, err)
	}
	return code
}

// fail prints err to out, the run's stdout, as the Python ci_gate's except arm does: `error <text>` on one
// line. It returns ciError. An error with no text prints its type, as the arm prints the exception's
// class name.
func fail(out io.Writer, err error) int {
	msg := err.Error()
	if msg == "" {
		msg = fmt.Sprintf("%T", err)
	}
	// The exit code already says the run failed; a stream that cannot take the line cannot change it.
	_, _ = fmt.Fprintln(out, "error "+msg)
	return ciError
}
