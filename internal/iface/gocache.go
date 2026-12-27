package iface

import "time"

// GoCacheStore is the Store with three more methods, which the Go build cache's trim and doctor's line
// on it need (internal/gocache). It sits in its own file, so the Store in iface.go is unchanged.
// internal/adapter/store's Files implements it.
type GoCacheStore interface {
	Store
	// GoCacheDir returns the folder go keeps its build cache in, as go env GOCACHE prints it, worked out
	// with no go started: go writes telemetry files under the home on each run. Its error is for a cache
	// that is off, a path that is not absolute, or a user with no cache folder.
	GoCacheDir() (string, error)
	// GoCacheEntries returns each entry of the cache at dir that go's own trim may remove: what is named
	// *-a or *-d in a folder named by two hex digits. A missing dir has none. An entry that goes while it
	// is read is left out. Its error is the first other one the os gave, with the entries it could read.
	GoCacheEntries(dir string) ([]GoCacheEntry, error)
	// DiskFree returns the bytes this user can still write on the disk that holds path, or the os error.
	DiskFree(path string) (int64, error)
}

// GoCacheEntry is one entry of go's build cache: a file, or the folder go keeps an executable in.
type GoCacheEntry struct {
	Path  string
	Bytes int64     // the size on disk
	Used  time.Time // its mtime, which go moves to now when it uses an entry that is an hour old or more
}
