package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// errNoProgram is RunSigner's error for a call whose Argv names no program.
var errNoProgram = errors.New("git: a signer call must name a program")

// RunSigner runs call.Argv, as panes.py's sign_call ran it. It is only for git and the signer programs
// git names (gpg, gpg-connect-agent, ssh-add, ssh-keygen), never any other program. The program runs
// in call.Dir, or in the caller's own folder when Dir is "", as sign_call's did (cmd/swarm's
// signBlockedProbe passes it ""). It has no stdin and its stderr is dropped. It starts in a session of its own
// (Setsid, as start_new_session), so its pid is its process group's id. RunSigner reads its stdout
// to its end, even after the program exits while a program it left running still holds it, as
// communicate does. Once call.Bound passes, it kills the whole group with SIGKILL, the program and
// what it left running, and sets TimedOut. Stdout is the raw bytes: the caller does text mode's
// reading (newlines and replacement), as sign-go does. The error is only for a program that could
// not start, an Argv that names none, or a bound that is not positive.
func (Repo) RunSigner(call iface.SignerCall) (iface.SignerResult, error) {
	if call.Bound <= 0 {
		return iface.SignerResult{}, errBound
	}
	if len(call.Argv) == 0 {
		return iface.SignerResult{}, errNoProgram
	}
	// The bound counts from here, as Run's does. Only the clock package may read the time, so a
	// context's deadline times it.
	ctx, cancel := context.WithTimeout(context.Background(), call.Bound)
	defer cancel()
	cmd := exec.Command(call.Argv[0], call.Argv[1:]...) // no-timeout: git config names the program; the kill of its group at call.Bound below bounds it
	cmd.Dir = call.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// Stdin and Stderr stay nil, which exec opens on the null device. Stdout is a pipe of RunSigner's
	// own, so Wait returns once the program exits, and RunSigner decides how long to read on.
	outR, outW, err := os.Pipe()
	if err != nil {
		return iface.SignerResult{}, err
	}
	cmd.Stdout = outW
	err = cmd.Start()
	closeAll(outW) // the program has its own copy; RunSigner's would keep the pipe from ending
	if err != nil {
		closeAll(outR)
		return iface.SignerResult{}, err
	}
	var stdout bytes.Buffer
	outDone := readAll(&stdout, outR)
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	timedOut, waitErr := waitBound(ctx, cmd.Process.Pid, outDone, waited)
	closeAll(outR) // ends a read that a program outside the group still holds
	<-outDone
	if cmd.ProcessState == nil {
		return iface.SignerResult{}, waitErr
	}
	return iface.SignerResult{Code: exitCode(cmd.ProcessState), Stdout: stdout.String(), TimedOut: timedOut}, nil
}

// waitBound waits for the read to end and the program to be waited for, or for ctx to end. When ctx
// ends first, it kills the process group pgid leads, then waits for the program. It gives whether
// ctx cut the run, and Wait's error.
func waitBound(ctx context.Context, pgid int, outDone <-chan struct{}, waited <-chan error) (bool, error) {
	var waitErr error
	for outDone != nil || waited != nil {
		select {
		case <-outDone:
			outDone = nil
		case waitErr = <-waited:
			waited = nil
		case <-ctx.Done():
			// The minus sends the kill to every process in the group, not only its leader. A group with
			// no process left gives ESRCH, which changes nothing.
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			if waited != nil {
				waitErr = <-waited
			}
			return true, waitErr
		}
	}
	return false, waitErr
}

// LookPath gives the path name finds on PATH, as exec.LookPath finds it, and as shutil.which does
// for a bare name. Where exec.LookPath finds name through a relative entry of PATH and gives
// exec.ErrDot, LookPath gives "" and that error: a program found that way runs from whatever folder
// the caller is in, and the caller's probe then says unknown. shutil.which gives the relative path
// instead. With PATH unset or empty, exec.LookPath finds nothing, where shutil.which searches the
// system's default path when PATH is unset.
func (Repo) LookPath(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	return path, nil
}
