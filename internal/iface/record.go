package iface

import "errors"

// Record is the swarm's work record, the SQLite store of one project. internal/adapter/sqlite's Record is
// its one implementation. Each method a later command needs goes in a file of its own.
type Record interface {
	// Tables gives the number the store's tables are at, which each change to them raises (SQLite's
	// PRAGMA user_version), and whether there is a store. With no store it gives 0, false and no error.
	// The error is for a store that could not be looked for or read, so one may be there.
	Tables() (number int, there bool, err error)
}

// ErrRecordUnread is the error of a store that could not be looked for or read, so one may be there.
var ErrRecordUnread = errors.New("the store cannot be read")

// ErrRecordBusy is the error of a write that the store's lock was not free for in time. It stored nothing.
var ErrRecordBusy = errors.New("the store is locked, and nothing was stored")
