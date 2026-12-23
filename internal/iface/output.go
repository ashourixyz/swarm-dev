package iface

import "io"

// OutputStore is the Store with one more method, which a detached start needs (cmd/swarm's
// bridgeStart): a file opened for a program's stdout and stderr, which the program then holds itself,
// so its output still lands once the process that started it has exited. It sits in its own file, so
// the Store in iface.go is unchanged. internal/adapter/store's Files implements it.
type OutputStore interface {
	Store
	// OpenOutput opens path for writing as a shell's redirect does: emptied first with replace, as >
	// does, else appended to, as >> does, and made at 0666 less the umask where no file is. It gives
	// the open file, which the caller closes once the program has started, or the os error.
	OpenOutput(path string, replace bool) (io.WriteCloser, error)
}
