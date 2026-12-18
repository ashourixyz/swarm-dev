package store

import (
	"os"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Mover = Files{}

// MoveNew hard-links oldpath at newpath, which link(2) refuses with EEXIST when anything is there, so
// the error wraps fs.ErrExist and both stay as they were; then it removes oldpath. The file keeps its
// inode, so its mode and times. A failed removal leaves the file under both names and returns that
// error.
func (Files) MoveNew(oldpath, newpath string) error {
	if err := os.Link(oldpath, newpath); err != nil {
		return err
	}
	return os.Remove(oldpath)
}
