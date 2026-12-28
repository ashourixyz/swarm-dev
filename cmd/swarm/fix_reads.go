package main

// fix_reads.go is the entries bash's readers of the red-main log, and the three helpers they quote CI
// output with, run through binary_run (bin/lib/merge.sh) but for _red-names-only: internal/fixmain's KeyReds, RedMains, MainRed,
// MainKey, CIData and RedNamesOnly, one entry each. None writes a file or calls gh.

import (
	"context"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	fixReadsKeyRedsName  = "_key-reds"
	fixReadsRedMainsName = "_red-mains"
	fixReadsMainRedName  = "_main-red"
	fixReadsMainKeyName  = "_main-key"
	fixReadsCIDataName   = "_ci-data"
	fixReadsNamesName    = "_red-names-only"

	fixReadsLive = "live" // _key-reds' second argument: only the reds no main-green has cleared

	// fixReadsFailed is the exit of a read or a print that failed, so a caller never takes an events.tsv it
	// cannot read for one with no red.
	fixReadsFailed = 1
)

func init() {
	register(fixReadsKeyRedsName, entry{needsFrame: true, run: fixReadsKeyReds})
	register(fixReadsRedMainsName, entry{needsFrame: true, run: fixReadsRedMains})
	register(fixReadsMainRedName, entry{needsFrame: true, run: fixReadsMainRed})
	// These three read only their arguments or stdin, so they need no frame.
	register(fixReadsMainKeyName, entry{run: fixReadsMainKey})
	register(fixReadsCIDataName, entry{run: fixReadsCIData})
	register(fixReadsNamesName, entry{run: fixReadsNames})
}

// fixReadsPrint ends the entry name with lines, one a line: exit 0, or fixReadsFailed with one line on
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

// fixReadsKeyReds is the _key-reds entry, `<key> [live]`, which key_reds runs: KeyReds' shas, one a line.
// No events.tsv holds no red; one that cannot be read exits fixReadsFailed.
func fixReadsKeyReds(c *call) int {
	live := len(c.args) == 2 && c.args[1] == fixReadsLive
	if len(c.args) != 1 && !live {
		return fixMainUsage(c, fixReadsKeyRedsName+" takes <owner/repo and base> ["+fixReadsLive+"]")
	}
	reds, err := fixReadsLog(c).KeyReds(c.args[0], live)
	return fixReadsPrint(c, fixReadsKeyRedsName, reds, err)
}

// fixReadsRedMains is the _red-mains entry, which red_mains runs: RedMains' lines, oldest first. An
// events.tsv that cannot be read exits fixReadsFailed.
func fixReadsRedMains(c *call) int {
	if len(c.args) != 0 {
		return fixMainUsage(c, fixReadsRedMainsName+" takes no argument")
	}
	lines, err := fixReadsLog(c).RedMains()
	return fixReadsPrint(c, fixReadsRedMainsName, lines, err)
}

// fixReadsMainRed is the _main-red entry, which main_red runs: MainRed's line, or nothing. A read that
// failed exits fixReadsFailed, after the line when another red gave one.
func fixReadsMainRed(c *call) int {
	if len(c.args) != 0 {
		return fixMainUsage(c, fixReadsMainRedName+" takes no argument")
	}
	f, err := newFixMain(c, context.Background(), fixReadsMainRedName)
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

// fixReadsMainKey is the _main-key entry, `<owner/repo> <base>`, which main_key runs: MainKey's key.
func fixReadsMainKey(c *call) int {
	if len(c.args) != 2 {
		return fixMainUsage(c, fixReadsMainKeyName+" takes <owner/repo> <base>")
	}
	return fixReadsPrint(c, fixReadsMainKeyName, []string{fixmain.MainKey(c.args[0], c.args[1])}, nil)
}

// fixReadsCIData is the _ci-data entry, CI output on stdin, which ci_data runs: CIData's text and a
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

// fixReadsNames is the _red-names-only entry, `<red checks>`: RedNamesOnly's line. No bash runs it.
func fixReadsNames(c *call) int {
	if len(c.args) != 1 {
		return fixMainUsage(c, fixReadsNamesName+" takes <red checks>")
	}
	return fixReadsPrint(c, fixReadsNamesName, []string{fixmain.RedNamesOnly(c.args[0])}, nil)
}
