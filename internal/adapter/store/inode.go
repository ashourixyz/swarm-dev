package store

import (
	"errors"
	"os"
	"syscall"
)

// errNoInode says a stat gave no inode Inode can read.
var errNoInode = errors.New("the stat holds no syscall.Stat_t to read an inode from")

// Inode returns path's inode number, its symlinks followed, as perl's stat reads it: the Ino of the
// *syscall.Stat_t os.Stat gives. Its error is the os error, which wraps fs.ErrNotExist for a missing
// path, or errNoInode for a stat with no Stat_t.
func (Files) Inode(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, errNoInode
	}
	return st.Ino, nil
}
