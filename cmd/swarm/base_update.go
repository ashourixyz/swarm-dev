package main

// base_update.go holds the gh merge's request to merge a PR's base in reads through, which
// internal/merge's BaseUpdate, with Union as its resolver, runs in-process.

import (
	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// baseUpdateHost is the gh BaseUpdate runs, the request's and every read's: in a process group of its
// own, which the end of each wait kills whole, as within killed gh and all it ran.
var baseUpdateHost iface.CodeHost = gh.Host{Group: true}
