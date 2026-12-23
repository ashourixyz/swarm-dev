package eventreads

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// SteppedUpSince is stepped_up_since (bin/lib/lifecycle.sh): events has an escalate line for slug,
// timed at or after since (compared as strings, as awk compares two times), whose outcome without its
// key=value tail starts with ok. An events file that cannot be read has none.
func SteppedUpSince(st iface.Store, events, slug, since string) bool {
	for _, r := range eventreadsRows(st, events) {
		if eventreadsCol(r, 1) == "escalate" && eventreadsCol(r, 2) == slug && r[0] >= since &&
			strings.HasPrefix(eventsoutcome.Outcome(r), "ok") {
			return true
		}
	}
	return false
}
