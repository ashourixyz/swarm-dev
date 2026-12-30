//go:build linux

package gh

import (
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// throughStart starts gh at path itself, with files as gh's own, so no sh starts between the shim and
// gh, and gives the func Through runs once gh has ended. Two things the sh does elsewhere
// (through_sh.go) are done here without it:
//   - gh starts with INT and QUIT ignored, as bash's & starts a job: this process ignores both while it
//     forks, so gh inherits the ignore, then catches INT again (unless it started ignored) and gives
//     QUIT back to the runtime.
//   - the kernel sends gh a TERM when this process dies outright (Pdeathsig), as the sh's watcher does.
//     Pdeathsig fires when the thread that forked gh ends, so that thread stays locked to this goroutine
//     until gh has ended, which is what the func Through runs undoes.
//
// The error is gh's, which could not start. ponytail: an INT that lands while gh forks is lost, as it is
// ignored then; a start that sets gh's signals in the child (posix_spawn's) would close that if it
// matters.
func throughStart(path string, args []string, files iface.GhFiles, caught chan<- os.Signal, sigs []os.Signal) (*exec.Cmd, func(), error) {
	cmd := exec.Command(path, args...) // no-timeout: the shim is gh to its caller, which bounds the call
	cmd.Stdin, cmd.Stdout, cmd.Stderr = files.Stdin, files.Stdout, files.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	runtime.LockOSThread()
	signal.Ignore(syscall.SIGINT, syscall.SIGQUIT)
	err := cmd.Start()
	if len(sigs) > 0 { // Notify with no signals would catch every one
		signal.Notify(caught, sigs...)
	}
	throughQuitDefault()
	if err != nil {
		runtime.UnlockOSThread()
		return nil, nil, err
	}
	return cmd, runtime.UnlockOSThread, nil
}

// throughQuitDefault gives QUIT back to the runtime's handler, which ends the process, as it was before
// the ignore: signal.Reset leaves an ignored QUIT ignored, where a Notify and its Stop put the handler
// back.
func throughQuitDefault() {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGQUIT)
	signal.Stop(quit)
}
