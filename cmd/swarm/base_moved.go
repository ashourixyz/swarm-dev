package main

// base_moved.go holds the gh merge's base-moved checks read through, internal/merge's BaseMoved and
// PullFirst, which merge runs in-process.

import (
	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// baseMovedHost is the gh the checks read through, the compare's and the board repo's: in a process
// group of its own, which the end of the wait kills whole, as within killed gh and all it ran.
var baseMovedHost iface.CodeHost = gh.Host{Group: true}
