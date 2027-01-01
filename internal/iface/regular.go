package iface

// RegularStore is the OwnerStore with two more methods, which the list of projects needs
// (internal/projects): a read and an append that touch a regular file alone. The list is in the user's
// home folder or where a setting says, so a link put at its path must lead neither to another file. It
// sits in its own file, so the Store in iface.go is unchanged. internal/adapter/store's Files implements it.
type RegularStore interface {
	OwnerStore
	// ReadRegular returns all of path's bytes. It follows no last symlink and waits on no named pipe:
	// anything but a regular file is an error, judged on the file it opened, and a missing path's error
	// wraps fs.ErrNotExist.
	ReadRegular(path string) ([]byte, error)
	// AppendRegular adds text to the end of path in one write, making the file at 0600 less the umask
	// where none is, and no folder. Anything but a regular file is an error as in ReadRegular, and then
	// nothing is written.
	AppendRegular(path, text string) error
}
