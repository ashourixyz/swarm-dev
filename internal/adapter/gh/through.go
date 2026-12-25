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

// throughShell starts gh, as Go cannot start a child with a signal ignored that it catches itself.
const throughShell = "/bin/sh"

// throughScript ignores INT and QUIT, as bash's & starts a job, so a terminal's Ctrl-C reaches gh
// only as the shim's TERM. With $1 throughWatch it starts the watcher, a background subshell holding
// fd 3, the read end of a pipe whose write end only the shim holds: when the pipe ends without
// Through's ok line (the shim killed outright, which nothing can catch), it sends gh a TERM. $$ is
// still this sh's pid in the subshell, and gh's once the sh execs it. The sh closes fd 3, so gh never
// holds the pipe, then execs gh ($2) with its args.
const throughScript = `trap '' INT QUIT
if [ "$1" = ` + throughWatch + ` ]; then
  (read -r ok <&3 || ok=; [ -n "$ok" ] || kill -TERM $$) </dev/null >/dev/null 2>&1 &
  exec 3<&-
fi
shift
exec "$@"`

// throughWatch and throughNoWatch are throughScript's $1: start the watcher, or run gh with none,
// when the pipe could not be made.
const (
	throughWatch   = "watch"
	throughNoWatch = "-"
)

// throughOK is the line Through writes the watcher once gh has ended, so it leaves gh alone.
const throughOK = "ok\n"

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

// Through runs the gh at path as iface.GhThrough says. A signal that lands before gh starts is
// caught and sent once the sh has started, so it never leaves gh running past a shim it ended. One
// that reaches the sh before its exec of gh ends the sh, and the run ends as a gh killed by it would,
// as bash's kill of a job not yet past its exec does. ponytail: Go reads a signal ignored at its start only for INT and
// HUP (signal.Ignored), so a TERM ignored there is caught and forwarded still; read it from the
// parent's disposition if a caller ever starts the shim with TERM ignored.
func (Shim) Through(path string, args []string, files iface.GhFiles) (iface.GhExit, error) {
	caught := make(chan os.Signal, len(throughCaught))
	signal.Notify(caught, throughSignals()...)
	defer signal.Stop(caught)
	watch, toWatcher := throughWatcher()
	cmd := exec.Command(throughShell, append([]string{"-c", throughScript, "sh", watch, path}, args...)...) // no-timeout: the shim is gh to its caller, which bounds the call
	cmd.Stdin, cmd.Stdout, cmd.Stderr = files.Stdin, files.Stdout, files.Stderr
	if toWatcher != nil {
		cmd.ExtraFiles = []*os.File{toWatcher.read}
	}
	err := cmd.Start()
	toWatcher.closeRead()
	if err != nil {
		toWatcher.closeWrite()
		return iface.GhExit{}, err
	}
	sig := throughForward(cmd, caught)
	toWatcher.ok()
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

// throughPipe is the watcher's pipe: the read end goes to the sh, and the write end, close-on-exec as
// every file Go opens is, stays here alone.
type throughPipe struct {
	read, write *os.File
}

// throughWatcher makes the watcher's pipe and gives throughScript's $1 for it. A pipe that cannot be
// made gives throughNoWatch and a nil pipe, so gh runs on without a watcher, quietly.
func throughWatcher() (string, *throughPipe) {
	r, w, err := os.Pipe()
	if err != nil {
		return throughNoWatch, nil
	}
	return throughWatch, &throughPipe{read: r, write: w}
}

// closeRead closes the read end, which the sh holds its own copy of once it has started.
func (p *throughPipe) closeRead() {
	if p != nil {
		_ = p.read.Close() // a pipe end closes once; nothing is lost here
	}
}

// closeWrite closes the write end, which ends the pipe.
func (p *throughPipe) closeWrite() {
	if p != nil {
		_ = p.write.Close() // a pipe end closes once; nothing is lost here
	}
}

// ok tells the watcher gh has ended, so it sends no TERM, and ends the pipe.
func (p *throughPipe) ok() {
	if p == nil {
		return
	}
	_, _ = p.write.WriteString(throughOK) // fails only with EPIPE, for a watcher already gone
	p.closeWrite()
}
