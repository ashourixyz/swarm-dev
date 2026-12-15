package iface

import "time"

// StableStore is the Store with two more methods, which swarm.sh stable's reads need: it runs the
// plugin's release contract, and makes a private folder only where nothing is. stable reads the
// contract to learn which files a release must hold, as Go keeps no copy of their names, and
// downloads them into that folder. It sits in its own file, so the Store in iface.go is unchanged.
// internal/adapter/store's Files implements it.
type StableStore interface {
	Store
	// ReleaseContract runs bash from PATH on root's scripts/build.sh with --list, stdin and stderr on
	// the null device, and gives what it printed on stdout. bash is killed once bound passes. The error
	// is for a bash that could not start, that failed, or that bound cut short; a cut wraps
	// context.DeadlineExceeded.
	ReleaseContract(root string, bound time.Duration) ([]byte, error)
	// CreatePrivateDir makes the folder path at 0700 whatever the umask, and at no wider mode at any
	// moment, so no other user can put a file in it. It fails with an error wrapping fs.ErrExist when
	// anything is at path, a dangling symlink too, as mkdir(2) does, so it never takes a folder
	// another run made or left. It makes no parent.
	CreatePrivateDir(path string) error
}
