package store

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.StampStore = Files{}

// CreateTemp makes a new file beside path through os.CreateTemp, named path's base, a dot and a
// random part, mode 0600, as hooks/lead-stop.sh's mktemp "${STOP_STEP}.XXXXXX" does. It writes data
// to it and gives its name. When the write or the close fails it removes the file and returns the
// os error.
func (Files) CreateTemp(path string, data []byte) (name string, err error) {
	f, err := os.CreateTemp(rawParent(path), filepath.Base(path)+".*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			if rerr := os.Remove(f.Name()); rerr != nil {
				err = errors.Join(err, rerr)
			}
			name = ""
		}
	}()
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	return f.Name(), nil
}

// SetModTime sets path's access and modification times both to t, as hooks/lead-stop.sh's keep_step
// does with perl's utime. It follows a symlink and returns the os error.
func (Files) SetModTime(path string, t time.Time) error {
	return os.Chtimes(path, t, t)
}
