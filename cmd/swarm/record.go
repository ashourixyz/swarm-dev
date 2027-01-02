package main

import (
	"path/filepath"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// recordStore is the store of c's project, and the one place that makes its Record. What a call on it
// changes beyond what it was asked to is said on c's stderr.
func recordStore(c *call) sqlite.Record {
	return sqlite.Record{Project: c.frame.project, Files: c.store, Notices: c.stderr, Release: recordRelease(c)}
}

// recordRelease is this copy's release, from plugin.json under the frame's home, or "" when that gives none:
// the store then refuses a write that changes its tables.
func recordRelease(c *call) string {
	text, err := c.store.ReadFile(filepath.Join(c.frame.home, readerPluginJSON))
	if err != nil {
		return ""
	}
	release, _ := plugin.Version(text)
	return release
}
