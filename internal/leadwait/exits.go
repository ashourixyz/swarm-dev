package leadwait

import (
	"fmt"
	"io"
)

// Signal is one of the four signals wait --lead catches, as lw-signals-starts' channel names it.
// Zero is no signal.
type Signal int

const (
	SigUSR1 Signal = iota + 1 // a newer run's lock: this one is replaced
	SigTERM                   // a tool's timeout, a kill by hand
	SigINT                    // Ctrl-C
	SigHUP                    // a closed terminal
)

// exitsCodes are each signal's exit code, 128 plus its number, as lead_signal exits: 143 for USR1 and
// TERM alike.
var exitsCodes = map[Signal]int{SigUSR1: 143, SigTERM: 143, SigINT: 130, SigHUP: 129}

// The run's own lines, the one copy of each (lead_exit, lead_signal, wait_lead).
const (
	exitsReplaced = "replaced: a newer wait --lead watches now"
	exitsFailed   = "wait-failed: exit %d, exit: swarm.sh wait --lead"
	exitsTimeout  = "timeout: nothing new in %d min, exit: swarm.sh wait --lead"
)

// exitsSay is lead_say: line on the run's own stdout, never a step's. A failed write is no error, so
// the run's code stays what it was.
func exitsSay(w io.Writer, line string) {
	_, _ = io.WriteString(w, line+"\n")
}

// catch is the trap's check between steps: it takes a signal that came while the step ran. A run that
// has said why it ends (ended) drops it, as lead_signal returns at once then.
func (r *loopRun) catch() {
	select {
	case s := <-r.d.Signals:
		r.take(s)
	default:
	}
}

// take keeps s as the signal that ends the run, unless one is kept already or the run has said why it
// ends.
func (r *loopRun) take(s Signal) {
	r.stopped = true
	if r.sig == 0 && !r.ended {
		r.sig = s
	}
}

// signalled is lead_signal for the signal kept: USR1 says the replaced: line and ends the run said;
// TERM, INT and HUP say nothing here, so the exit path's wait-failed: line says it. It gives the
// signal's code.
func (r *loopRun) signalled() int {
	if r.sig == SigUSR1 {
		r.ended = true
		exitsSay(r.d.Stdout, exitsReplaced)
	}
	return exitsCodes[r.sig]
}

// exit is lead_exit: release the lock while it names this run, and for a non-zero code with nothing
// said, say the wait-failed: line. Signals change nothing from here on: nothing reads the channel. It
// gives code, whatever the write did.
func (r *loopRun) exit(code int) int {
	r.d.Release()
	if code != 0 && !r.ended {
		exitsSay(r.d.Stdout, fmt.Sprintf(exitsFailed, code))
	}
	return code
}

// Ended is the exit lines for a run that ends outside Run (the form's --past refusal and a setup that
// fails): the wait-failed: line for a non-zero code. It gives code.
func Ended(w io.Writer, code int) int {
	if code != 0 {
		exitsSay(w, fmt.Sprintf(exitsFailed, code))
	}
	return code
}
