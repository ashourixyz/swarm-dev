// Package closepanes holds the rules swarm.sh close follows to close an agent's panes.
package closepanes

import (
	"regexp"
	"strings"
)

// Shut is what herdr's answer to `herdr pane close <pane>` says of the pane.
type Shut string

// The three answers PaneGone gives, as the _pane-gone entry prints them.
const (
	// Closed: herdr closed the pane.
	Closed Shut = "closed"
	// Gone: herdr has no such pane, so nothing is left to close.
	Gone Shut = "gone"
	// Open: herdr did not close the pane, for any other reason, so it may still be open.
	Open Shut = "open"
)

// Reply is herdr's answer to one pane close.
type Reply struct {
	// Out and Err are what herdr printed on stdout and on stderr.
	Out, Err string
	// Failed says the close did not succeed: herdr exited non-zero, could not start or was cut short.
	Failed bool
}

// paneNotFound is herdr's error code for a pane it does not have, as a word of its own on a line.
var paneNotFound = regexp.MustCompile(`(^|[^[:alnum:]_])pane_not_found($|[^[:alnum:]_])`)

// PaneGone reads herdr's reply to closing pane. A close that succeeded is Closed, whatever it printed.
// A failed one is Gone when a line of its output holds herdr's pane_not_found code, or says
// `pane <pane> not found` for this very pane, the two forms start_retryable (bin/lib/build.sh) reads
// as a pane herdr does not have. Any other failure, an empty reply among them, is Open: herdr may
// still list the pane. Lines are read one at a time, so words from two lines never make one of
// herdr's texts.
func PaneGone(pane string, r Reply) Shut {
	if !r.Failed {
		return Closed
	}
	named := regexp.MustCompile(`(^|[^[:alnum:]_])pane ` + regexp.QuoteMeta(pane) + ` not found`)
	for _, line := range strings.Split(r.Out+"\n"+r.Err, "\n") {
		if paneNotFound.MatchString(line) || named.MatchString(line) {
			return Gone
		}
	}
	return Open
}
