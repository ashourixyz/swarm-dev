package store

import (
	"errors"
	"os"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.OwnerStore = Files{}

// errOwnerNoStat is Owned's error for a stat with no syscall.Stat_t to read an owner from.
var errOwnerNoStat = errors.New("the stat holds no syscall.Stat_t to read an owner from")

// Owned reports whether path, a last symlink not followed, is owned by this process's effective uid,
// from the *syscall.Stat_t os.Lstat gives. Its error is the os error, which wraps fs.ErrNotExist for
// a missing path, or errOwnerNoStat.
func (Files) Owned(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	st, ok := diskStat(info)
	if !ok {
		return false, errOwnerNoStat
	}
	return int(st.Uid) == os.Geteuid(), nil
}
