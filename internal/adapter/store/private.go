package store

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

// privateDirMode is the mode MakePrivateDir leaves a folder at, as umask 077 and mkdir make one.
const privateDirMode = 0o700

// privateFileMode is the mode WritePrivate leaves a file at, as umask 077 and a > redirect make one.
const privateFileMode = 0o600

// privateGap runs between WritePrivate's removal and its open, and does nothing. A test sets it to
// make a file or symlink at the path in that gap, which the O_EXCL open must refuse.
var privateGap = func(string) {}

// privateDirGap runs between MakePrivateDir's mkdir and its open, and does nothing. A test sets it
// to put a symlink at the path in that gap, which the O_NOFOLLOW open must refuse.
var privateDirGap = func(string) {}

// MakePrivateDir makes the folder path at 0700, then sets it to 0700, so a umask that takes the
// owner's bits (0277) leaves it 0700 too, as os.mkdir(z, 0o700) and os.chmod did in agents.sh's
// old restore wrapper. A real folder already at path is kept and set to 0700, as mkdir -p keeps one.
// It makes no parent. It fails with the os error when the parent is missing, and with an error
// wrapping fs.ErrExist when a file or symlink is at path, which it leaves as it was.
// A umask that takes the owner's read bit (0400) fails the open below with the os error; no
// swarm.sh runs under one, since it reads back every file it writes.
// The chmod goes through the folder opened with O_DIRECTORY|O_NOFOLLOW, so a symlink is never
// followed to a folder it would chmod, even one put at path after the mkdir. Trailing slashes are
// cut first, since the os follows a symlink named with one; nothing else in the path changes, so
// the os resolves each .. as it does for any call, and an empty path fails.
func (Files) MakePrivateDir(path string) error {
	if trimmed := strings.TrimRight(path, "/"); trimmed != "" {
		path = trimmed
	}
	mkErr := os.Mkdir(path, privateDirMode)
	if mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
		return mkErr
	}
	privateDirGap(path)
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR) {
			return &fs.PathError{Op: "mkdir", Path: path, Err: syscall.EEXIST}
		}
		return err
	}
	if err = f.Chmod(privateDirMode); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// WritePrivate makes path hold data at 0600 whatever the umask, as hooks/agent-state.sh's umask 077
// and a > redirect mean it to. It removes the file or symlink at path first, then makes path with
// O_CREAT|O_EXCL and sets it to 0600. So an old file's mode never carries over, a symlink at path is
// replaced and its target never written, and a file made at path between the removal and the open
// fails the open rather than being written through. It returns the os error of a step that fails,
// such as the removal of a folder at path; when the chmod, write or close fails it removes path
// again and returns that error, joined with the removal's own.
func (Files) WritePrivate(path string, data []byte) (err error) {
	if uerr := syscall.Unlink(path); uerr != nil && !errors.Is(uerr, syscall.ENOENT) {
		return &fs.PathError{Op: "remove", Path: path, Err: uerr}
	}
	privateGap(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFileMode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if rerr := os.Remove(path); rerr != nil {
				err = errors.Join(err, rerr)
			}
		}
	}()
	if err = f.Chmod(privateFileMode); err == nil {
		_, err = f.Write(data)
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
