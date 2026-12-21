package main

// stacked_parents.go is the _stacked-parents entry: bash's stacked_parents (bin/lib/merge.sh) runs it in
// one binary_run line, so internal/stacked's Parents is the one copy of its rule. handover_brief
// (bin/lib/lifecycle.sh) and stacked_child (bin/lib/merge.sh) read it through that line, and the review
// brief's stack note (cmd/swarm/review_brief.go) calls Parents in process.

import (
	"errors"
	"io/fs"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/stacked"
)

// stackedParentsEntry is the entry's name.
const stackedParentsEntry = "_stacked-parents"

// How many arguments _stacked-parents takes: <child>, then an optional mode.
const (
	stackedParentsMinArgs = 1
	stackedParentsMaxArgs = 2
)

// exitStackedParentsRead is _stacked-parents' exit when events.tsv is there but cannot be read: a
// caller then never reads a failed read as a build with no parents.
const exitStackedParentsRead = 1

// stackedParentsModes are the modes the entry takes, as stacked_parents' callers pass them: none (an
// empty or missing word), on and left.
var stackedParentsModes = map[string]stacked.ParentsMode{
	"": stacked.ParentsNone, string(stacked.ParentsOn): stacked.ParentsOn, string(stacked.ParentsLeft): stacked.ParentsLeft,
}

func init() {
	register(stackedParentsEntry, entry{needsFrame: true, run: stackedParentsCmd})
}

// stackedParentsCmd is the _stacked-parents entry, which bash runs as `binary_run _stacked-parents <child>
// [on|left]`. It reads the frame's events.tsv through the store and prints stacked.Parents' answer for
// <child> in that mode on one line, an empty line for none, and exits 0. A log the frame names none of,
// or one that is not there, has no rows, so its line is empty. It writes nothing. A log that is there
// but cannot be read exits exitStackedParentsRead with one line naming it, and prints nothing. Any other
// number of arguments, or a mode other than on or left, exits exitUsage with one line.
func stackedParentsCmd(c *call) int {
	if len(c.args) < stackedParentsMinArgs || len(c.args) > stackedParentsMaxArgs {
		return c.die(exitUsage, stackedParentsEntry+" takes <child> [on|left], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	word := ""
	if len(c.args) == stackedParentsMaxArgs {
		word = c.args[1]
	}
	mode, ok := stackedParentsModes[word]
	if !ok {
		return c.die(exitUsage, stackedParentsEntry+": the mode is on or left, not "+strconv.Quote(word))
	}
	rows, err := stackedParentsRows(c)
	if err != nil {
		return c.die(exitStackedParentsRead, stackedParentsEntry+": reading "+c.frame.eventsLog+": "+err.Error())
	}
	// A stdout that fails to take the line leaves bash an empty answer, as awk's failed print did.
	_, _ = c.stdout.Write([]byte(stacked.Parents(rows, c.args[0], mode) + "\n"))
	return 0
}

// stackedParentsRows is the frame's events.tsv as awk -F'\t' reads it, a row per line: none when the
// frame names no log or the log is not there, and the read's error when it is there and cannot be read.
func stackedParentsRows(c *call) ([][]string, error) {
	if c.frame.eventsLog == "" {
		return nil, nil
	}
	data, err := c.store.ReadFile(c.frame.eventsLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return next.FrontEventRows(data), nil
}
