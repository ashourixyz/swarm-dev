package main

import (
	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// This is the one file that links the store's adapter, and its driver, into a binary. No command calls it
// yet, so the linker drops the code that only a call reaches.
var _ iface.Record = sqlite.Record{}
