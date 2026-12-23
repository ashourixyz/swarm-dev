package herdr

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Procs = Runner{}

// signalPsBound is how long Alive's ps read may take before ps is killed. It lists one pid, so it
// ends in milliseconds; the bound only holds a ps that hangs.
const signalPsBound = 5 * time.Second

// signalZombie is the first letter of a zombie's state in ps's stat column, on Linux and macOS.
const signalZombie = "Z"

// signalOf maps each ProcSignal to the signal kill(2) sends for it.
var signalOf = map[iface.ProcSignal]syscall.Signal{
	iface.ProcTerm: syscall.SIGTERM,
	iface.ProcStop: syscall.SIGSTOP,
	iface.ProcKill: syscall.SIGKILL,
}

// Alive reports whether pid is a process that has not exited. kill -0 failing with ESRCH is no
// process; otherwise ps -o stat= -p <pid>, from PATH and stopped once signalPsBound passes, reads its
// state, and a zombie's is not alive. A ps that ran and listed nothing is a process that went between
// the two reads. A ps that could not run, or was cut short, leaves kill -0's word: alive.
func (r Runner) Alive(pid int) bool {
	if pid <= 0 || errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return false
	}
	ctx, cancel := context.WithTimeout(r.parent(), signalPsBound)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "ps", "-o", "stat=", "-p", strconv.Itoa(pid)))
	state := strings.TrimSpace(string(out))
	if state != "" {
		return !strings.HasPrefix(state, signalZombie)
	}
	var exit *exec.ExitError
	return !errors.As(err, &exit)
}

// Signal sends sig to pid alone, through kill(2) with pid as given, never its negative, so neither
// its group nor its children get it. signalArgs' refusals come first.
func (r Runner) Signal(pid int, sig iface.ProcSignal) error {
	s, err := signalArgs(pid, sig)
	if err != nil {
		return err
	}
	return syscall.Kill(pid, s)
}

// signalArgs is the signal kill(2) sends for sig. A pid that is not positive is refused, as kill(2)
// would read 0 as this process's group and -1 as every process this user may signal, and so is a sig
// that is not TERM, STOP or KILL.
func signalArgs(pid int, sig iface.ProcSignal) (syscall.Signal, error) {
	if pid <= 0 {
		return 0, fmt.Errorf("signal: pid %d names no one process", pid)
	}
	s, ok := signalOf[sig]
	if !ok {
		return 0, fmt.Errorf("signal: %d is not TERM, STOP or KILL", sig)
	}
	return s, nil
}
