package store

import (
	"io/fs"
	"path/filepath"
	"syscall"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.DiskUsage = Files{}

// diskInode names a file once across hard links: its device and inode, as du keys them.
type diskInode struct{ dev, ino uint64 }

// DiskKB walks path without following a symlink, sums st_blocks (512-byte units) once per inode,
// and rounds the sum up to KB, as du -sk does. An error at path itself gives 0 and that error; one
// below it is kept, the first only, and the walk goes on.
func (Files) DiskKB(path string) (int64, error) {
	var blocks int64
	var first error
	seen := map[diskInode]bool{}
	walk := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			var info fs.FileInfo
			info, err = d.Info()
			if st, ok := diskStat(info); ok && !seen[diskInode{uint64(st.Dev), st.Ino}] {
				seen[diskInode{uint64(st.Dev), st.Ino}] = true
				blocks += st.Blocks
			}
		}
		if err != nil && p == path && d == nil {
			return err
		}
		if err != nil && first == nil {
			first = err
		}
		return nil
	})
	if walk != nil {
		return 0, walk
	}
	return (blocks + 1) / 2, first
}

// diskStat gives info's *syscall.Stat_t, or false for a nil info or one with none.
func diskStat(info fs.FileInfo) (*syscall.Stat_t, bool) {
	if info == nil {
		return nil, false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return st, ok && st != nil
}
