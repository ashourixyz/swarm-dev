package main

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadqueue"
	"github.com/redscaresu/swarm-dev/internal/screen"
)

// stuckKindsReachBound is how long stuckKinds, and tell's outageStopped, give the API's host to answer.
const stuckKindsReachBound = 3 * time.Second

// stuckKindsReacher dials the agents' API: herdr.Runner's Reach.
type stuckKindsReacher interface {
	Reach(addr string, bound time.Duration) error
}

// stuckKinds is the kinds of the prompt: lines' pane reads, which promptLinesCmd (prompt_lines.go) runs in
// process with the arguments `<read file>...`. For each pane read file, in order, it prints one line:
// screen.LeadKind of the file's text, or leadqueue.KindOutage for an api-error stop on a network error
// once the agents' API answers (leadqueue.OutageKind). It dials the API's host (leadqueue.OutageHost,
// over getenv) at most once a run, and only for such a stop, giving it stuckKindsReachBound. It reads
// the files through the store and writes nothing. A file it cannot read ends the run there with exit 1
// and one line on stderr, the lines before it printed, as the Python program's traceback did:
// promptLinesCmd takes each file with no line as unread. With no file it prints nothing and exits 0.
func stuckKinds(c *call, reacher stuckKindsReacher, getenv func(string) string) int {
	asked, up := false, false
	answers := func() bool {
		if !asked {
			asked = true
			up = reacher.Reach(leadqueue.OutageHost(getenv), stuckKindsReachBound) == nil
		}
		return up
	}
	for _, f := range c.args {
		text, err := c.store.ReadFile(f)
		if err != nil {
			return c.die(1, "_stuck-kinds: reading "+f+": "+err.Error())
		}
		kind := leadqueue.OutageKind(screen.LeadKind(string(text)), string(text), answers)
		// A stdout that fails to take a line leaves promptLinesCmd that pane unread, as a failed
		// python3 did.
		_, _ = c.stdout.Write([]byte(kind + "\n"))
	}
	return 0
}
