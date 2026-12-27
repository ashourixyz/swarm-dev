package main

// The _gh-shim entry: the gh shim inside the swarm binary, which bin/gh-shim/gh execs when no lean
// ghshim binary (cmd/ghshim) is beside the swarm binary. Both run cmd/ghshim/shim's Run, so the two
// shims are one.

import "github.com/redscaresu/swarm-dev/cmd/ghshim/shim"

func init() {
	// bin/gh-shim/gh execs it with no frame: _gh-shim <the shim's path> <gh args...>.
	register("_gh-shim", entry{run: ghShimEntry})
}

// ghShimEntry is the _gh-shim entry: the shim's own path, then gh's arguments. It runs gh with this
// process's own streams, as the shim must hand gh the caller's descriptors themselves.
func ghShimEntry(c *call) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, "_gh-shim: "+shim.Usage)
	}
	return shim.Run(c.args[0], c.args[1:])
}
