package store

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"syscall"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.RegularStore = Files{}

// regularMode is the mode AppendRegular makes a file with, before the umask.
const regularMode = 0o600

// errRegularNot is the error for a path that holds something else than a regular file.
var errRegularNot = errors.New("not a regular file")

// ReadRegular reads path through the one file regularOpen opened.
func (Files) ReadRegular(path string) ([]byte, error) {
	f, err := regularOpen(path, os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	return data, errors.Join(err, f.Close())
}

// AppendRegular adds text to path through the one file regularOpen opened.
func (Files) AppendRegular(path, text string) error {
	f, err := regularOpen(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

// regularOpen opens path with flag when it is a regular file. O_NOFOLLOW refuses a symlink, O_NONBLOCK
// keeps the open of a named pipe from waiting for its other end, and the type is read from the open
// file, so nothing put at path meanwhile changes the answer.
func regularOpen(path string, flag int) (*os.File, error) {
	f, err := os.OpenFile(path, flag|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, regularMode)
	if errors.Is(err, syscall.ELOOP) {
		return nil, &fs.PathError{Op: "open", Path: path, Err: errRegularNot}
	}
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = &fs.PathError{Op: "open", Path: path, Err: errRegularNot}
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}
