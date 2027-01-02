package main

// next_requests.go prints next's lines for the user's open requests, after the superseded check and before the
// front lines. It reads the project's store, makes none and writes nothing. nextCmd alone prints them, so
// _step, the lead's Stop hook and the drive never see one.

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

// nextRequests prints requests.NextLines over the store of c's project. A store that cannot be read gives its
// line on stdout too, in the requests' place, and never changes next's exit.
func nextRequests(c *call) {
	all, err := recordStore(c).Requests()
	for _, line := range requests.NextLines(all, err, clock.Real()) {
		_, _ = fmt.Fprintln(c.stdout, line) // a reader that stopped early is no error of next's
	}
}
