package main

import "github.com/redscaresu/swarm-dev/internal/adapter/sqlite"

// This is the one file that links the store's adapter, and its driver, into a binary.

// recordStore is the store of c's project. What a call on it changes beyond what it was asked to is said on
// c's stderr.
func recordStore(c *call) sqlite.Record {
	return sqlite.Record{Project: c.frame.project, Files: c.store, Notices: c.stderr}
}
