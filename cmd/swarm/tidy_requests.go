package main

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// tidyRequests is tidy --yes' removal of the user's requests that ended 30 days ago or more (runTidy), as
// sqlite's RequestsExpire says. It prints how many it removed, and nothing when none was due. A failure is a
// warning on stderr, and tidy's exit stays as it was. It closes nothing, so an agent's tidy may run it too.
func tidyRequests(c *call) {
	removed, err := recordStore(c).RequestsExpire(clock.Real())
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "warning: tidy: the old requests could not be removed: "+err.Error())
		return
	}
	if removed > 0 {
		_, _ = fmt.Fprintf(c.stdout, "requests: removed %d that ended 30 days ago or more\n", removed)
	}
}
