package iface

import "time"

// StampStore is the Store with two more methods, which make a temp file and set a file's times.
// lead-stop keeps the step it read in a file dated to when that read started, and needs both. It
// sits in its own file, so the Store in iface.go is unchanged. internal/adapter/store's Files
// implements it.
type StampStore interface {
	Store
	// CreateTemp makes a new file beside path, named path, a dot and a random part, as
	// mktemp path.XXXXXX does: made only where no file is, mode 0600, so no other call writes to
	// it. It writes data to it and gives its name. When the write fails it removes the file again
	// and returns the os error.
	CreateTemp(path string, data []byte) (string, error)
	// SetModTime sets path's access and modification times both to t, as perl's
	// utime t, t, path does, following a symlink, returning the os error.
	SetModTime(path string, t time.Time) error
}
