// Package git is the one implementation of iface.Repo. It runs the git program found on PATH, so the
// tests' stub git keeps working. It also runs the signer programs git names, such as gpg and
// ssh-keygen, and finds a program on PATH.
package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// errBound is Run's and RunSigner's error for a bound that is not positive.
var errBound = errors.New("git: the bound must be positive")

// errProbe is Probe's error for a probe it does not know.
var errProbe = errors.New("git: no such probe")

// Repo reads and changes the repository through git. With Group, Run starts git in a process group of
// its own, and the end of its bound sends SIGKILL to that whole group: git and what it started (the ssh
// a fetch over ssh runs), as within's kill -KILL of the negative pid did (bin/lib/merge.sh). Without
// Group only git is killed, and a program it started runs on. With Session, Run starts git in a session
// of its own (setsid), which has no terminal for git, or an ssh it runs, to prompt on, and which its
// bound kills as it kills a Group. With Stop set, Run's bound counts within
// it, so its end (the caller's stop on a signal) kills git, its group with Group, at once, as the
// bound's end does: a git in a group of its own gets no signal the caller's own group gets.
type Repo struct {
	Group   bool
	Session bool
	Stop    context.Context
}

var _ iface.Repo = Repo{}

// Run runs git -C call.Dir with call.Args from PATH, with call.Stdin on its stdin (none when it is
// empty) and call.Env added to the process's own environment, and kills git once call.Bound passes.
// With call.MaxLines, it stops reading stdout at that many lines and kills git (its group with Group or
// Session), as head -n stops git, and sets Cut; Code is then most often minus SIGKILL.
// It gives the exit code (minus the signal for a git a signal killed) and the bytes git wrote. As
// report.py's subprocess.run does, it reads git's output to its end, even after git exits while a
// program git started (an ssh, say) still holds it, and stops reading at the bound. TimedOut is set
// when the bound passed before git
// and its output were done, or Stop ended first. With Group or Session, the bound's end kills git's
// whole group, and so does a TimedOut run whose git had exited while a program it started held the output. The
// error is only for a git that could not start (a Stop already ended included), or a bound that is
// not positive.
func (r Repo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Bound <= 0 {
		return iface.GitResult{}, errBound
	}
	parent := context.Background()
	if r.Stop != nil {
		parent = r.Stop
	}
	ctx, cancel := context.WithTimeout(parent, call.Bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", call.Dir}, call.Args...)...)
	cmd.Env = append(os.Environ(), call.Env...)
	ownGroup := r.Group || r.Session
	if ownGroup {
		// A new session is a new group too, and a session leader cannot be given another.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: r.Session, Setpgid: !r.Session}
		cmd.Cancel = func() error { return killGroup(cmd.Process.Pid) }
	}
	// Pipes of Run's own, not exec's: Wait then returns once git exits, and Run decides how long to
	// read on, where exec's pipes would hold Wait until the output ends.
	outR, outW, err := os.Pipe()
	if err != nil {
		return iface.GitResult{}, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		closeAll(outR, outW)
		return iface.GitResult{}, err
	}
	cmd.Stdout, cmd.Stderr = outW, errW
	inR, inW, err := stdinPipe(call.Stdin)
	if err != nil {
		closeAll(outR, outW, errR, errW)
		return iface.GitResult{}, err
	}
	if inR != nil {
		cmd.Stdin = inR
	}
	err = cmd.Start()
	closeAll(outW, errW, inR) // git has its own copies; Run's would keep the pipes from ending
	if err != nil {
		closeAll(outR, errR, inW)
		return iface.GitResult{}, err
	}
	inDone := writeAll(inW, call.Stdin)
	var stdout, stderr bytes.Buffer
	cut := false
	var outDone <-chan struct{}
	if call.MaxLines > 0 {
		outDone = readLines(&stdout, outR, call.MaxLines, &cut, func() { stopGit(cmd.Process, ownGroup) })
	} else {
		outDone = readAll(&stdout, outR)
	}
	errDone := readAll(&stderr, errR)
	waitErr := cmd.Wait()
	timedOut := ctx.Err() != nil || !ended(ctx, outDone, errDone)
	if timedOut && ownGroup {
		// git may have exited before the bound, with a program it started still holding its output.
		_ = killGroup(cmd.Process.Pid)
	}
	// Ends a read a program git left holding the output past the bound, and a write to a stdin that
	// such a program holds unread.
	closeAll(outR, errR, inW)
	<-outDone
	<-errDone
	<-inDone
	if cmd.ProcessState == nil {
		return iface.GitResult{}, waitErr
	}
	return iface.GitResult{
		Code:     exitCode(cmd.ProcessState),
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		TimedOut: timedOut,
		Cut:      cut,
	}, nil
}

// stopGit kills git once its output is cut, and its whole group when it has one of its own: a git that
// writes on dies of the closed pipe as under head, but one that writes no more would hold Run to its bound.
func stopGit(p *os.Process, ownGroup bool) {
	if ownGroup {
		_ = killGroup(p.Pid)
		return
	}
	_ = p.Kill()
}

// killGroup sends SIGKILL to every process in the group pgid leads. A group with no process left gives
// ESRCH, which it gives as os.ErrProcessDone, as exec's Cancel takes the kill of a program already gone.
func killGroup(pgid int) error {
	err := syscall.Kill(-pgid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// stdinPipe gives the pipe that carries data to git's stdin, or two nils for empty data, which leaves
// git no stdin: exec then gives it /dev/null. A pipe of Run's own, not exec's, as for the output, so
// Run can end a write that git leaves unread by closing its end.
func stdinPipe(data string) (r, w *os.File, err error) {
	if data == "" {
		return nil, nil, nil
	}
	return os.Pipe()
}

// writeAll writes data to w, then closes w so git reads an end, and closes the channel it gives. A
// nil w writes nothing. A git that exits unread, or a close at the bound, ends the write with an
// error Run does not need: Go gives EPIPE as an error, not a signal, for a pipe that is not stdout.
func writeAll(w *os.File, data string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if w == nil {
			return
		}
		_, _ = w.WriteString(data)
		_ = w.Close()
	}()
	return done
}

// readAll reads r into buf until r ends or is closed, then closes the channel it gives.
func readAll(buf *bytes.Buffer, r *os.File) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = buf.ReadFrom(r) // a close at the bound ends the read with an error Run does not need
	}()
	return done
}

// readLines reads r into buf as readAll does, but stops at max lines, as head -n does: buf then holds
// those lines alone, r is closed, *cut is set and stop runs. *cut is set before the channel closes.
func readLines(buf *bytes.Buffer, r *os.File, max int, cut *bool, stop func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		chunk := make([]byte, 32*1024)
		lines := 0
		for {
			n, err := r.Read(chunk)
			for data := chunk[:n]; len(data) > 0; {
				i := bytes.IndexByte(data, '\n')
				if i < 0 {
					buf.Write(data)
					break
				}
				buf.Write(data[:i+1])
				data = data[i+1:]
				if lines++; lines == max {
					*cut = true
					_ = r.Close()
					stop()
					return
				}
			}
			if err != nil {
				return // the end of the output, or a close at the bound
			}
		}
	}()
	return done
}

// ended reports whether every read in dones ended before ctx did.
func ended(ctx context.Context, dones ...<-chan struct{}) bool {
	for _, done := range dones {
		select {
		case <-done:
		case <-ctx.Done():
			return false
		}
	}
	return true
}

// closeAll closes each file, ignoring the errors: each is a pipe end Run no longer needs, or nil for
// no stdin, whose Close gives an error and does nothing.
func closeAll(files ...*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

// exitCode is the process's exit status, or minus the signal that killed it, as Python's returncode
// gives it. Go's own ExitCode gives -1 for every signal.
func exitCode(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return -int(status.Signal())
	}
	return state.ExitCode()
}

// Probe runs the command probe names (git --version, or docker info) from PATH, with stdin, stdout
// and stderr on the null device, and kills it once bound passes. With no pipes of its own, it returns
// once the command exits, even while a program the command started lives on. It reports whether the
// command exited 0 before bound passed. The error is only for a program that could not start, a probe
// it does not know, or a bound that is not positive.
func (Repo) Probe(probe iface.Probe, bound time.Duration) (bool, error) {
	if bound <= 0 {
		return false, errBound
	}
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	var cmd *exec.Cmd
	switch probe {
	case iface.ProbeGitVersion:
		cmd = exec.CommandContext(ctx, "git", "--version")
	case iface.ProbeDockerInfo:
		cmd = exec.CommandContext(ctx, "docker", "info")
	default:
		return false, errProbe
	}
	err := cmd.Run()
	if cmd.ProcessState == nil {
		return false, err
	}
	return err == nil && ctx.Err() == nil, nil
}
