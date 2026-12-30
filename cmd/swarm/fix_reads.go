package main

// fix_reads.go is the readers of the red-main log and the helper that quotes CI output for them, which next
// and wait --lead run in process: internal/fixmain's RedMains, MainRed and CIData, one run each. None
// writes a file or calls gh.

import (
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The names the runs' lines on stderr start with.
const (
	fixReadsRedMainsName = "_red-mains"
	fixReadsMainRedName  = "_main-red"
	fixReadsCIDataName   = "_ci-data"

	// fixReadsFailed is the exit of a read or a print that failed, so a caller never takes an events.tsv it
	// cannot read for one with no red.
	fixReadsFailed = 1
)

// fixReadsPrint ends the run name with lines, one a line: exit 0, or fixReadsFailed with one line on
// stderr when they cannot be printed or err, the read's, is set. Lines read beside an error are printed.
func fixReadsPrint(c *call, name string, lines []string, err error) int {
	if len(lines) > 0 {
		if _, werr := io.WriteString(c.stdout, strings.Join(lines, "\n")+"\n"); werr != nil {
			return c.die(fixReadsFailed, name+": cannot print: "+werr.Error())
		}
	}
	if err != nil {
		return c.die(fixReadsFailed, name+": "+err.Error())
	}
	return 0
}

// fixReadsLog is the rules over the frame's events.tsv alone: KeyReds and RedMains read nothing else.
func fixReadsLog(c *call) fixmain.Reds {
	return fixmain.Reds{Items: frontmatter.Writer{Reader: frontmatter.Reader{Store: c.store}}, Events: c.frame.eventsLog}
}

// fixReadsRedMains is red_mains: RedMains' lines, oldest first. An
// events.tsv that cannot be read exits fixReadsFailed.
func fixReadsRedMains(c *call) int {
	if len(c.args) != 0 {
		return fixMainUsage(c, fixReadsRedMainsName+" takes no argument")
	}
	lines, err := fixReadsLog(c).RedMains()
	return fixReadsPrint(c, fixReadsRedMainsName, lines, err)
}

// fixReadsMainRed is main_red: MainRed's line, or nothing. A read that
// failed exits fixReadsFailed, after the line when another red gave one.
func fixReadsMainRed(c *call) int {
	if len(c.args) != 0 {
		return fixMainUsage(c, fixReadsMainRedName+" takes no argument")
	}
	f, err := newFixMain(c, c.readCtx(), fixReadsMainRedName)
	if err != nil {
		return c.die(fixReadsFailed, fixReadsMainRedName+": "+err.Error())
	}
	line, err := f.reds.MainRed()
	var lines []string
	if line != "" {
		lines = []string{line}
	}
	return fixReadsPrint(c, fixReadsMainRedName, lines, err)
}

// fixReadsCIData is ci_data, CI output on stdin: CIData's text and a
// newline, or nothing for an empty stdin. A stdin that cannot be read prints nothing and exits fixReadsFailed.
func fixReadsCIData(c *call) int {
	if len(c.args) != 0 {
		return fixMainUsage(c, fixReadsCIDataName+" takes no argument, the CI output on stdin")
	}
	text, err := io.ReadAll(c.stdin)
	if err != nil || len(text) == 0 {
		return fixReadsPrint(c, fixReadsCIDataName, nil, err)
	}
	return fixReadsPrint(c, fixReadsCIDataName, []string{fixmain.CIData(string(text))}, nil)
}
