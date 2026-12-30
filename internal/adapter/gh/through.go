package gh

import (
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"syscall"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Shim runs the real gh for the gh shim, with the shim's own files and signals (iface.GhThrough).
// Host's Run is for every other gh call: it closes stdin and captures the output.
type Shim struct{}

var _ iface.GhThrough = Shim{}

// throughCaught names each signal Through catches as bash's trap does, and gives the signal gh is
// sent for it: INT goes as TERM, since gh runs with INT ignored.
var throughCaught = map[os.Signal]struct {
	name string
	send os.Signal
}{
	syscall.SIGTERM: {"TERM", syscall.SIGTERM},
	syscall.SIGINT:  {"INT", syscall.SIGTERM},
	syscall.SIGHUP:  {"HUP", syscall.SIGHUP},
}

// throughInterrupted is the code an interrupted gh in the foreground exits with (128+SIGINT), which
// Through gives in place of 143 when an INT came and gh died on the TERM it was sent.
const throughInterrupted = 130

// Through runs the gh at path as iface.GhThrough says, started by throughStart: on Linux gh itself,
// elsewhere through one sh (through_linux.go, through_sh.go). A signal that lands before gh starts is
// caught and sent once gh has started, so it never leaves gh running past a shim it ended. ponytail:
// Go reads a signal ignored at its start only for INT and HUP (signal.Ignored), so a TERM ignored there
// is caught and forwarded still; read it from the parent's disposition if a caller ever starts the shim
// with TERM ignored.
func (Shim) Through(path string, args []string, files iface.GhFiles) (iface.GhExit, error) {
	sigs := throughSignals()
	caught := make(chan os.Signal, len(throughCaught))
	if len(sigs) > 0 { // Notify with no signals would catch every one
		signal.Notify(caught, sigs...)
	}
	defer signal.Stop(caught)
	cmd, done, err := throughStart(path, args, files, caught, sigs)
	if err != nil {
		return iface.GhExit{}, err
	}
	sig := throughForward(cmd, caught)
	done()
	return iface.GhExit{Code: throughCode(cmd.ProcessState, sig), Signal: sig}, nil
}

// throughSignals is throughCaught's signals less those this process started with ignored, which
// stay ignored, so gh inherits the ignore, as bash cannot trap a signal ignored at its start.
func throughSignals() []os.Signal {
	sigs := []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP}
	return slices.DeleteFunc(sigs, signal.Ignored)
}

// throughForward sends gh each signal caught until gh ends, and gives the name of the last one, one
// caught after gh ended included, as bash's trap stays set until its wait returns.
func throughForward(cmd *exec.Cmd, caught <-chan os.Signal) string {
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait() // its ProcessState says how gh ended; the files are gh's own, so nothing is copied
		close(done)
	}()
	sig := ""
	for {
		select {
		case s := <-caught:
			sig = throughCaught[s].name
			_ = cmd.Process.Signal(throughCaught[s].send) // a gh already ended needs none
		case <-done:
			for {
				select {
				case s := <-caught:
					sig = throughCaught[s].name
				default:
					return sig
				}
			}
		}
	}
}

// throughCode is gh's exit code as bash's wait gives it: 128+N for a gh signal N killed, and
// throughInterrupted for one the TERM an INT became killed.
func throughCode(state *os.ProcessState, sig string) int {
	status, ok := state.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() {
		return state.ExitCode()
	}
	if sig == throughCaught[syscall.SIGINT].name && status.Signal() == syscall.SIGTERM {
		return throughInterrupted
	}
	return 128 + int(status.Signal())
}
