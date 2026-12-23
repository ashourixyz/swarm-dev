package store

import (
	"io"
	"os"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.OutputStore = Files{}

// outputMode is the mode a shell's redirect makes a file with, before the umask.
const outputMode = 0o666

// OpenOutput opens path as bash's > (replace) or >> opens it: write-only, made at outputMode less the
// umask where none is, then emptied or appended to. It gives the *os.File, so exec hands a program
// that file itself, not a pipe this process must copy from.
func (Files) OpenOutput(path string, replace bool) (io.WriteCloser, error) {
	flag := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if replace {
		flag = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flag, outputMode)
	if err != nil {
		return nil, err
	}
	return f, nil
}
