package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/logfinding"
)

// logFindingEntry is `swarm.sh log-finding [flags] <kind> <pr> <text>`, which bin/swarm.sh's dispatch
// runs in the binary through its marker bin/ported/log-finding. logFindingFlagsEntry is
// `_finding-flags <args>`, which main's log-finding arm runs for the events line's command and target:
// it prints the outcome and how many words the flags took.
const (
	logFindingEntry      = "log-finding"
	logFindingFlagsEntry = "_finding-flags"
)

func init() {
	register(logFindingEntry, entry{needsFrame: true, run: logFindingRun})
	register(logFindingFlagsEntry, entry{run: logFindingFlags})
}

// logFindingFlags prints logfinding.ParseFlags' outcome and skip, and never fails.
func logFindingFlags(c *call) int {
	f := logfinding.ParseFlags(c.args)
	_, _ = io.WriteString(c.stdout, f.Outcome+" "+strconv.Itoa(f.Skip)+"\n")
	return 0
}

// logFindingRun checks the finding through logfinding.Record with the frame's reviewers and kind rule,
// appends its row to the frame's findings log and prints the recorded: line, or dies with exit 1 and
// its line.
func logFindingRun(c *call) int {
	re, err := c.frame.findingKindRE()
	if err != nil {
		return c.die(1, err.Error())
	}
	maxs, err := c.frame.findingKindMax()
	if err != nil {
		return c.die(1, err.Error())
	}
	most, err := strconv.Atoi(maxs)
	if err != nil {
		return c.die(1, "log-finding: the frame's "+frameEnvFindingKindMax+" is no number: '"+maxs+"'")
	}
	today, err := clock.Today()
	if err != nil {
		return c.die(1, err.Error())
	}
	f := logfinding.ParseFlags(c.args)
	rule := logfinding.Rule{Reviewers: c.frame.findingReviewers, KindRE: re, KindMax: most}
	row, recorded, err := logfinding.Record(today, f, c.args[f.Skip:], rule)
	if err != nil {
		return c.die(1, err.Error())
	}
	if err := c.store.AppendLine(c.frame.findingsLog, row); err != nil {
		return c.die(1, "log-finding: could not write "+c.frame.findingsLog+"; nothing was logged")
	}
	_, _ = io.WriteString(c.stdout, recorded+"\n")
	return 0
}
