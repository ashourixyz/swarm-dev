package iface

// SameStore is the Store with one more method, which the top-rung hold's keep of its findings needs:
// whether two paths are one file, as test's -ef says, which no fs.FileInfo method gives without the
// os. It sits in its own file, so the Store in iface.go is unchanged. internal/adapter/store's Files
// implements it.
type SameStore interface {
	Store
	// SameFile reports whether a and b, their symlinks followed, are one file: the same device and
	// inode, as os.SameFile reads them. A path that cannot be stated is no file, so it is false.
	SameFile(a, b string) bool
}
