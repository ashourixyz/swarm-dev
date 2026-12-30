package main

// fix_reads.go is the readers of the red-main log and the helper that quotes CI output for them, which next
// and wait --lead run in process: internal/fixmain's RedMains, MainRed and CIData, one run each. None
// writes a file or calls gh. _key-reds, _red-mains and _main-key are entries too, which no product code
// runs: tests/events_tail_merge_test.sh does.

import (
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The names the runs' lines on stderr start with.
const (
	fixReadsKeyRedsName  = "_key-reds"
	fixReadsRedMainsName = "_red-mains"
	fixReadsMainRedName  = "_main-red"
	fixReadsMainKeyName  = "_main-key"
	fixReadsCIDataName   = "_ci-data"

	fixReadsLive = "live" // _key-reds' second argument: only the reds no main-green has cleared

	// fixReadsFailed is the exit of a read or a print that failed, so a caller never takes an events.tsv it
	// cannot read for one with no red.
	fixReadsFailed = 1
)

func init() {
	register(fixReadsKeyRedsName, entry{needsFrame: true, run: fixReadsKeyReds})
	register(fixReadsRedMainsName, entry{needsFrame: true, run: fixReadsRedMains})
	register(fixReadsMainKeyName, entry{run: fixReadsMainKey}) // reads only its arguments, so it needs no frame
}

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

// fixReadsKeyReds is the _key-reds entry, `<key> [live]`: KeyReds' shas, one a line.
// No events.tsv holds no red; one that cannot be read exits fixReadsFailed.
func fixReadsKeyReds(c *call) int {
	live := len(c.args) == 2 && c.args[1] == fixReadsLive
	if len(c.args) != 1 && !live {
		return fixMainUsage(c, fixReadsKeyRedsName+" takes <owner/repo and base> ["+fixReadsLive+"]")
	}
	reds, err := fixReadsLog(c).KeyReds(c.args[0], live)
	return fixReadsPrint(c, fixReadsKeyRedsName, reds, err)
}

// fixReadsRedMains is the _red-mains entry: RedMains' lines, oldest first. An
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

// fixReadsMainKey is the _main-key entry, `<owner/repo> <base>`: MainKey's key.
func fixReadsMainKey(c *call) int {
	if len(c.args) != 2 {
		return fixMainUsage(c, fixReadsMainKeyName+" takes <owner/repo> <base>")
	}
	return fixReadsPrint(c, fixReadsMainKeyName, []string{fixmain.MainKey(c.args[0], c.args[1])}, nil)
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
