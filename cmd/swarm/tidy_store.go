package main

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// tidyStoreAside is tidy --yes' removal of the stores that were moved aside as damaged (runTidy), as
// sqlite's AsideRemove says, with its lines on stdout. One that fails is a warning on stderr, and tidy's
// exit stays as it was.
func tidyStoreAside(c *call) {
	if err := recordStore(c).AsideRemove(clock.Real(), c.stdout); err != nil {
		_, _ = fmt.Fprintln(c.stderr, "warning: tidy: a store that was moved aside could not be removed: "+err.Error())
	}
}
