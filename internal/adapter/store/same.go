package store

import (
	"os"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.SameStore = Files{}

// SameFile reports whether a and b, their symlinks followed, are one file, as bash's [[ a -ef b ]]:
// both stat, and os.SameFile finds their device and inode the same. A path that cannot be stated
// gives false, as -ef does.
func (Files) SameFile(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	return err == nil && os.SameFile(ia, ib)
}
