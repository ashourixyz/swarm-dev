package idleclose

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// startPidMode is the mode a shell's > makes the pid file with, before the umask.
const startPidMode = 0o666

// Start's two lines, word for word from bash's close_when_idle.
const (
	startNoDir  = "%s stays open in pane %s: %s could not be made, so nothing waits to close it; %s\n"
	startCloses = "%s closes once this command has exited%s; if that has not happened %ss after this command exits, " +
		"it is left open, with a close-when-idle line in .swarm/events.tsv\n"
)

// StartDeps is what Start needs from its caller.
type StartDeps struct {
	Store iface.Store
	// Out gets Start's line, and Err why no waiter was started or its pid could not be written.
	Out, Err io.Writer
	// Dir is CLOSING_DIR, which holds each waiter's <name>.pid while it runs, and its output, <name>.log.
	Dir string
	// IdleSecs is CLOSE_IDLE_SECONDS as bash holds it, which the line gives as it is.
	IdleSecs string
	// Run starts `swarm.sh _close-when-idle <args>` detached, its output in log, and gives its pid
	// (cmd/swarm's bridgeOrphan). A log that cannot be opened is said, and is no error: the pid is then
	// of a run that has ended.
	Run func(log string, args ...string) (int, error)
}

// Start starts the waiter (Wait) that closes pane once the process pid, the command running now, has
// exited, where closing it now would kill that command, and once name's turn has ended. name is either
// herdr's name for review-<slug>, which reconcile or review's hand-over just retired because that
// command (a swarm.sh merge in its pane, or its reconcile; or the swarm.sh review that hands the PR to the
// user) runs there, or a conductor, conduct-<epic>, whose Finish PR a swarm.sh merge --board just landed,
// maybe from the conductor's own pane. The waiter's output goes to Dir/<name>.log, never to this command's,
// so the agent's Bash call does not wait on it, and its pid to Dir/<name>.pid.
//
// What it will do is said, and it gives 0. A Dir that cannot be made is said and gives 0 too: the pane
// stays open. A waiter that cannot start, or a pid file that cannot be written (the waiter then runs on),
// is said on Err and gives 1, and the caller says the pane was left open.
func Start(d StartDeps, name, pane string, pid int) int {
	how, when := "close it with swarm.sh tidy --yes once it is done", " and its turn has ended"
	if strings.HasPrefix(name, conductorPrefix) {
		how = "close it with swarm.sh close " + name + " once it is idle"
		when = ", its turn has ended and the lead has collected it (collect's swarm.sh close " + name + ", refused or not)"
	}
	if err := d.Store.MkdirAll(d.Dir); err != nil {
		_, _ = fmt.Fprintf(d.Out, startNoDir, name, pane, d.Dir, how)
		return 0
	}
	file := d.Dir + "/" + name
	waiter, err := d.Run(file+".log", name, pane, strconv.Itoa(pid))
	if err == nil {
		err = d.Store.WriteFilePerm(file+".pid", []byte(strconv.Itoa(waiter)+"\n"), startPidMode)
	}
	if err != nil {
		_, _ = fmt.Fprintln(d.Err, "swarm: "+err.Error())
		return 1
	}
	_, _ = fmt.Fprintf(d.Out, startCloses, name, when, d.IdleSecs)
	return 0
}
