// Command ghshim is the gh shim on its own: bin/gh-shim/gh execs `ghshim <the shim's path> <gh
// args...>` on every gh call, from beside the swarm binary it finds. It links only the shim's
// packages, so a gh call pays none of the swarm binary's package inits, which cost several
// milliseconds on every start. The shim itself is cmd/ghshim/shim's, which the swarm binary's
// _gh-shim entry runs too where no ghshim is beside it.
package main

import (
	"fmt"
	"os"

	"github.com/redscaresu/swarm-dev/cmd/ghshim/shim"
)

// ghshimUsageExit is the exit of a run with no shim path, which bin/gh-shim/gh never makes.
const ghshimUsageExit = 2

func main() {
	if len(os.Args) < 2 {
		_, _ = fmt.Fprintln(os.Stderr, "ghshim: "+shim.Usage)
		os.Exit(ghshimUsageExit)
	}
	os.Exit(shim.Run(os.Args[1], os.Args[2:]))
}
