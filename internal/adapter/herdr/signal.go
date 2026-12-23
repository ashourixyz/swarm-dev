package herdr

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	iface.ProcUsr1: syscall.SIGUSR1,
}

// signalPidMax is the largest pid or pgid Signal and SignalGroup send to: pid_t is a signed 32-bit
// integer on Linux and macOS, and kill(2) reads only those 32 bits of an int, so 4294967295 would
// reach it as -1, every process this user may signal, and 4294967296 as 0, this process's group.
const signalPidMax = math.MaxInt32

// signalKill is kill(2), the one send Signal and SignalGroup make. A test swaps it for a recorder, to
// check a refused pid or pgid reaches no kill without sending one to 0 or -1.
var signalKill = syscall.Kill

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
	return signalKill(pid, s)
}

// SignalGroup sends sig to every process in the group pgid names, through kill(2) with -pgid.
// signalGroupArgs' refusals come first.
func (r Runner) SignalGroup(pgid int, sig iface.ProcSignal) error {
	s, err := signalGroupArgs(pgid, sig)
	if err != nil {
		return err
	}
	return signalKill(-pgid, s)
}

// signalArgs is the signal kill(2) sends for sig. A pid that is not positive is refused, as kill(2)
// would read 0 as this process's group and -1 as every process this user may signal, and so is one
// past signalPidMax, and a sig that is not TERM, STOP, KILL or USR1.
func signalArgs(pid int, sig iface.ProcSignal) (syscall.Signal, error) {
	if pid <= 0 || pid > signalPidMax {
		return 0, fmt.Errorf("signal: pid %d names no one process", pid)
	}
	s, ok := signalOf[sig]
	if !ok {
		return 0, fmt.Errorf("signal: %d is not TERM, STOP, KILL or USR1", sig)
	}
	return s, nil
}

// signalGroupArgs is the signal kill(2) sends to a group for sig. A pgid below 2 is refused, as its
// negative would be -1, every process this user may signal, or 0, this process's own group, or a
// positive pid, one process; so is one past signalPidMax, and a sig that is not TERM or KILL.
func signalGroupArgs(pgid int, sig iface.ProcSignal) (syscall.Signal, error) {
	if pgid < 2 || pgid > signalPidMax {
		return 0, fmt.Errorf("signal: pgid %d names no one group", pgid)
	}
	if sig != iface.ProcTerm && sig != iface.ProcKill {
		return 0, fmt.Errorf("signal: %d is not TERM or KILL, for a group", sig)
	}
	return signalOf[sig], nil
}
