package main

import "github.com/redscaresu/swarm-dev/internal/clock"

// The local zone, before any entry runs: python3 reads a POSIX TZ rule such as JST-9 through the C
// library, and Go's time package falls back to UTC on one, so every local day an entry takes would
// differ from the Python it replaces.
func init() { clock.UseTZRule() }
