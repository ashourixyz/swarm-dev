package main

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// unblockScanFailed is _unblock-scan's exit code when the board cannot be read: bash's unblock then
// runs its own loop.
const unblockScanFailed = 1

// epicPlannedForm is the bash form that answers epic_planned for one epic, yes or no on its one line.
const epicPlannedForm = "epic-planned"

// The two answers epicPlannedForm prints.
const (
	plannedYes = "yes\n"
	plannedNo  = "no\n"
)

func init() {
	// bash's unblock (bin/lib/board.sh) runs it.
	register("_unblock-scan", entry{needsFrame: true, run: unblockScan})
}

// unblockScan is the _unblock-scan entry, which bash's unblock runs as `binary_run _unblock-scan`. It
// prints a `<slug><tab><open>` line for each story unblock must still visit (unblockscan.Scan), where
// <open> is the story's open deps and empty when it has none, and exits 0. epic_planned's history read
// goes to bash's _epic-planned form, once per epic that needs it. A board it cannot read exits
// unblockScanFailed with one line. With any argument it exits exitUsage with one line.
func unblockScan(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_unblock-scan takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	b := unblockscan.Board{
		Reader:  frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Planned: c.epicPlanned,
	}
	rows, err := unblockscan.Scan(b)
	if err != nil {
		return c.die(unblockScanFailed, "cannot read the board for unblock: "+err.Error())
	}
	for _, r := range rows {
		if _, err := fmt.Fprintf(c.stdout, "%s\t%s\n", r.Slug, r.Open); err != nil {
			return c.die(unblockScanFailed, "cannot write the stories to unblock: "+err.Error())
		}
	}
	return 0
}

// epicPlanned is epic_planned <epic>, through the bash form _epic-planned: true for its yes, false for
// its no, and an error for any other exit or line.
func (c *call) epicPlanned(epic string) (bool, error) {
	var out bytes.Buffer
	code := c.swarm(&out, "_"+epicPlannedForm, epic)
	switch {
	case code == 0 && out.String() == plannedYes:
		return true, nil
	case code == 0 && out.String() == plannedNo:
		return false, nil
	}
	return false, errors.New("swarm.sh _" + epicPlannedForm + " " + epic + " exited " + strconv.Itoa(code) + " with " + strconv.Quote(out.String()))
}
