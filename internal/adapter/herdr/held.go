package herdr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// procDir is where Linux lists each process's open files, as <procDir>/<pid>/fd/<n> links.
const procDir = "/proc"

// lsofNone is lsof's exit when it lists no process: none holds the file, or lsof failed.
const lsofNone = 1

// errHeldUnknown is FileHeld's error for an lsof whose answer is neither held nor not held.
var errHeldUnknown = errors.New("lsof gave neither its held nor its not-held answer")

// FileHeld reports whether a process holds path, made absolute and its symlinks resolved, open. Where
// /proc/self/fd is a folder it reads every /proc/<pid>/fd link, skipping one it may not read, as
// the Python task_ended did, and stops once bound passes; otherwise it asks lsof, killed once bound
// passes. The error says
// whether it is held is not known.
func (r Runner) FileHeld(path string, bound time.Duration) (bool, error) {
	return fileHeldUnder(r.parent(), procDir, path, bound)
}

// fileHeld is FileHeld with the /proc folder given, so a test can send it to lsof on Linux.
func fileHeld(proc, path string, bound time.Duration) (bool, error) {
	return fileHeldUnder(context.Background(), proc, path, bound)
}

// fileHeldUnder is fileHeld under parent: once parent ends, the scan or lsof stops as at its bound.
func fileHeldUnder(parent context.Context, proc, path string, bound time.Duration) (bool, error) {
	abs, err := filepath.Abs(path) // a /proc link is absolute, as os.path.realpath's answer is
	if err != nil {
		return false, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", real)
	}
	ctx, cancel := context.WithTimeout(parent, bound)
	defer cancel()
	if self, err := os.Stat(filepath.Join(proc, "self", "fd")); err == nil && self.IsDir() {
		return procHolds(ctx, proc, real)
	}
	return lsofHolds(ctx, real)
}

// procHolds reports whether any /proc/<pid>/fd link under proc points at real. ctx is checked before
// each pid and each link, so once it ends the scan stops with ctx's error, not known, even short of a
// match.
func procHolds(ctx context.Context, proc, real string) (bool, error) {
	pids, err := os.ReadDir(proc)
	if err != nil {
		return false, err
	}
	for _, pid := range pids {
		if ctx.Err() != nil {
			return false, fmt.Errorf("the scan of %s did not end in time: %w", proc, ctx.Err())
		}
		if _, err := strconv.Atoi(pid.Name()); err != nil {
			continue
		}
		dir := filepath.Join(proc, pid.Name(), "fd")
		fds, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			if ctx.Err() != nil {
				return false, fmt.Errorf("the scan of %s did not end in time: %w", proc, ctx.Err())
			}
			if link, err := os.Readlink(filepath.Join(dir, fd.Name())); err == nil && link == real {
				return true, nil
			}
		}
	}
	return false, nil
}

// lsofHolds runs lsof -t -w -- real, stdin closed, killed once ctx ends. Exit 0 lists the
// holders, so it is held. lsof exits 1 both when no process holds the file and when it failed, so
// only exit 1 with nothing on stdout or stderr is not held. Anything else is not known.
func lsofHolds(ctx context.Context, real string) (bool, error) {
	stdout, stderr, err := run(ctx, exec.CommandContext(ctx, "lsof", "-t", "-w", "--", real))
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, fmt.Errorf("lsof did not answer in time: %w", err)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false, err
	}
	if exit.ExitCode() == lsofNone && len(bytes.TrimSpace(stdout)) == 0 && len(bytes.TrimSpace(stderr)) == 0 {
		return false, nil
	}
	return false, fmt.Errorf("%w: %v", errHeldUnknown, err)
}
