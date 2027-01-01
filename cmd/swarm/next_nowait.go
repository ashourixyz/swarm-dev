package main

// next_nowait.go hands next.NoWait its reads: the real store (seen's stat, the pid file, the pid's
// check and events.tsv's tail), the clock, the caller's HERDR_PANE_ID and the herdr adapter's ps -p,
// bounded. nextCmd prints its line after Report's lines and logs it once for each stop of the watch;
// _step never reads it, and logs nothing.

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// wait --lead's files under the project, and events.tsv's where the frame names none.
const (
	nextNowaitSeenFile = "/.swarm/lead/seen"
	nextNowaitPidFile  = "/.swarm/lead/pid"
	nextNowaitEvents   = ".swarm/events.tsv"
)

// nextNowaitPsBound is how long the one ps -p may take before it is killed and read as failed.
const nextNowaitPsBound = 5 * time.Second

// nowait prints next.NoWait's line and logs it (nowaitLog), or says on stderr, once, why it could not be
// worked out.
func (w *nextWire) nowait() {
	project := w.c.frame.project
	eventsFile := w.c.frame.eventsLog
	if eventsFile == "" {
		eventsFile = filepath.Join(project, nextNowaitEvents)
	}
	runner := herdr.Runner{Ctx: w.c.ctx}
	line, err := next.NoWait(next.NoWaitDeps{
		Store: w.base, SeenFile: project + nextNowaitSeenFile, PidFile: project + nextNowaitPidFile,
		EventsFile: eventsFile, Pane: os.Getenv(nextEnvPane), Now: clock.Real(),
		Command: func(pid int) (string, error) { return runner.PidCommand(pid, nextNowaitPsBound) },
	})
	if err != nil {
		w.warnNow(nextWarnHead + err.Error())
		return
	}
	if line == "" {
		return
	}
	_, _ = fmt.Fprintln(w.c.stdout, line) // a reader that stopped early is no error of next's
	w.nowaitLog(eventsFile)
}

// nowaitLog writes the line's lead-woken event, unless eventsFile has one since the watch's last poll. A
// log it cannot read or write is said on stderr; the line is printed already.
func (w *nextWire) nowaitLog(eventsFile string) {
	f := w.c.frame
	logged, err := next.NoWaitLogged(w.base, f.project+nextNowaitSeenFile, eventsFile)
	if err == nil && !logged {
		err = events.New(w.c.store, f.project, f.home, w.c.stderr).Append(clock.Real(), next.NoWaitEvent, next.NoWaitTarget, next.NoWaitOutcome)
	}
	if err != nil {
		w.warnNow(nextWarnHead + "no-wait: the line was not logged: " + err.Error())
	}
}
