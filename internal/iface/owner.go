package iface

// OwnerStore is the Store with one more method, which the machine-wide poll cache's folder check needs:
// whose a path is, which no fs.FileInfo method gives. A folder another user owns could hold entries
// that user planted. It sits in its own file, so the Store in iface.go is unchanged.
// internal/adapter/store's Files implements it.
type OwnerStore interface {
	Store
	// Owned reports whether path, a last symlink not followed, belongs to the user this process runs
	// as: its owner is the process's effective uid, which owns each file the process makes. Its error
	// is the os error, which wraps fs.ErrNotExist for a missing path.
	Owned(path string) (bool, error)
}
