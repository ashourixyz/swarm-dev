//go:build !linux

package gh

import (
	"os"
	"os/exec"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// throughShell starts gh where no parent-death signal ends it (through_linux.go has one): Go cannot
// start a child with a signal ignored that it catches itself, and only a process of its own can end
// gh once the shim is killed outright.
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

// throughStart starts gh at path through throughScript, with files as gh's own, and gives the func
// Through runs once gh has ended: it tells the watcher. A signal that reaches the sh before its exec
// of gh ends the sh, and the run ends as a gh killed by it would, as bash's kill of a job not yet past
// its exec does. The error is the sh's, which could not start; a gh the sh cannot run gives its 127 or
// 126 and its line.
func throughStart(path string, args []string, files iface.GhFiles, _ chan<- os.Signal, _ []os.Signal) (*exec.Cmd, func(), error) {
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
		return nil, nil, err
	}
	return cmd, toWatcher.ok, nil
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
