package main

// lead_stuck.go runs wait --lead's stuck: lines for the lead queue's _lead-queue (lead_queue.go) while
// they are still bash: stuck_lines, through bin/swarm.sh's _stuck-lines arm (lifecycle.sh's
// lead_stuck_bridge). The stuck switch (lqa-stuck-switch) replaces this file with the Go wiring of the
// same name.

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/leadagents"
)

// leadStuckEntry is the arm's name, and leadStuckOKFlag its one flag: the poll read herdr's agent list.
const (
	leadStuckEntry  = "_stuck-lines"
	leadStuckOKFlag = "--agents-ok"
)

// leadStuckURLField is the field of a stuck: line that holds its PR URL: `stuck: <slug> <PR URL> ...`.
const leadStuckURLField = 2

// leadStuckRun is stuck_lines over the poll's herdr list, read only when agentsOK: the arm's lines, and
// the PR URL of each, its third field, as stuck_lines kept them in STUCK_PRS. With no PR list from the
// heads pass it gives nothing and starts no bash, as stuck_lines returned at once. An arm that fails is
// an error, with no lines.
func leadStuckRun(c *call, _ *nextWire, list []byte, agentsOK bool) (leadagents.Stuck, error) {
	if data, err := c.store.ReadFile(c.frame.project + leadLinesDir + leadLinesPRsFile); err != nil || len(data) == 0 {
		return leadagents.Stuck{}, nil
	}
	var args []string
	if !agentsOK {
		list = nil
	} else {
		args = []string{leadStuckOKFlag}
	}
	var out bytes.Buffer
	sc := *c
	sc.stdin = bytes.NewReader(list)
	if code := sc.swarm(&out, leadStuckEntry, args...); code != 0 {
		return leadagents.Stuck{}, fmt.Errorf("stuck_lines exited %d", code)
	}
	stuck := leadagents.Stuck{Lines: nextLines(out.String())}
	for _, l := range stuck.Lines {
		if f := strings.Fields(l); len(f) > leadStuckURLField {
			stuck.PRs = append(stuck.PRs, f[leadStuckURLField])
		}
	}
	return stuck, nil
}
