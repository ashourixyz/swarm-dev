package eventreads

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// eventreadsReset starts the command of a reset line: reset, and reset:held when the lead lifts a hold.
const eventreadsReset = "reset"

// TopRungSince is top_rung_since: when top-rung findings rounds count from, the newer of BuildStarted
// and the time of a reset line (reset:held included) for slug whose outcome, read without its tail,
// starts with ok. So a builder kept through the lead's reset gets fresh rounds. Times compare as
// strings, as awk compared them. It is "" with neither.
func TopRungSince(st iface.Store, events, slug, agent string) string {
	t := BuildStarted(st, events, slug, agent)
	for _, r := range eventreadsRows(st, events) {
		if strings.HasPrefix(eventreadsCol(r, 1), eventreadsReset) && eventreadsCol(r, 2) == slug &&
			strings.HasPrefix(eventsoutcome.Outcome(r), "ok") && r[0] > t {
			t = r[0]
		}
	}
	return t
}
