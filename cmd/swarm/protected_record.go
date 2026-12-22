package main

import (
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// protectedRecord is bash's protected_record <item> <url> [<head> <what>] (bin/lib/board.sh) over the
// frame's board and project: frontmatter.Writer's Protected, which sets url's entry in the item's
// protected: state to `<url> <head> <now> <what>`, or drops it with what "". The item's lock is taken
// as _state-set takes it (stateLock), waiting stateLockWait, and now is the clock's epoch second, as
// bash's date +%s read it: SWARM_DASH_NOW's when a fixture pins it (clock.Now), the real one otherwise. A refused or failed record returns bash's die text, the step's own error
// wrapped beneath a failed write's; a lock that fails says why on stderr first, as _board-lock does.
// It runs in the caller's process and sets no signal handling: unlike _state-set's ignoreStops, which
// lasts until the process exits, the caller's own catch decides. the binary's merge (cmd/swarm/merge.go)
// hands it to protected_note's Go (internal/merge's ProtectedHold and ProtectedNote), which warns.
func (c *call) protectedRecord(item, url, head, what string) error {
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:   c.stateLock(waitErr),
		Wait:   wait,
	}
	now, err := clock.Now()
	if err != nil {
		now = clock.Real()
	}
	return w.Protected(item, url, head, what, now.Unix())
}
