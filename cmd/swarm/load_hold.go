package main

import (
	"errors"
	"io"
	"io/fs"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/loadhold"
)

// loadHoldArgs is how many arguments _load-hold takes: <slug> <max_load>.
const loadHoldArgs = 2

// loadHoldExit is _load-hold's code when it holds the start, as bash's die gave.
const loadHoldExit = 1

// loadReadBound bounds the run of uptime and getconf together.
const loadReadBound = 5 * time.Second

// loadTailBytes is how much of events.tsv's end is read first. A minute of lines is far less, so the
// whole file is read only when every line in the tail is inside the window (loadhold.Starts).
const loadTailBytes = 1 << 20

func init() {
	// bash's load_hold (bin/lib/build.sh) runs it, for story --strict and wait --lead's drive.
	register("_load-hold", entry{needsFrame: true, run: loadHold})
}

// loadHold is the _load-hold entry, which bash's load_hold runs as `binary_run _load-hold <slug>
// <max_load>`. With max_load off it runs nothing and exits 0. Otherwise it reads the machine's load and
// cores (uptime, getconf) and counts the builds this project started in the last minute (events.tsv's
// story lines), then exits loadHoldExit with loadhold.Hold's refusal as its die line when the load per
// core is over max_load, and 0 when it is not. A load or core count it cannot read holds nothing, and
// says so on stderr; so does an events.tsv it cannot read, whose starts it then counts as none. With
// any other number of arguments it exits exitUsage with one line.
func loadHold(c *call) int {
	if len(c.args) != loadHoldArgs {
		return c.die(exitUsage, "_load-hold takes <slug> <max_load>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, maxLoad := c.args[0], c.args[1]
	if maxLoad == loadhold.Off {
		return 0
	}
	uptime, cores := c.store.MachineLoad(loadReadBound)
	line, warning := loadhold.Hold(slug, maxLoad, loadhold.Reading{Uptime: uptime, Cores: cores, Starts: c.recentStarts(slug)})
	if warning != "" {
		_, _ = io.WriteString(c.stderr, warning+"\n") // a warning that cannot be shown changes no decision
	}
	if line != "" {
		return c.die(loadHoldExit, line)
	}
	return 0
}

// recentStarts is loadhold.Starts over events.tsv (agents.sh's EVENTS_LOG) at the real clock, as its
// lines carry the real time: its tail first, and the whole file when the tail cannot tell. A missing log counts none; a log that
// cannot be read counts none too, with a warning on stderr naming slug.
func (c *call) recentStarts(slug string) int {
	path := c.frame.eventsLog
	now := clock.Real()
	tail, size, err := c.store.ReadTail(path, loadTailBytes)
	n, sure := loadhold.Starts(tail, size <= loadTailBytes, now)
	if err == nil && !sure {
		var data []byte
		if data, err = c.store.ReadFile(path); err == nil {
			n, _ = loadhold.Starts(data, true, now)
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		_, _ = io.WriteString(c.stderr, "swarm: warning: "+slug+": "+events.LogFile+" could not be read ("+err.Error()+
			"), so the builds started in the last minute count as none\n") // as above
		return 0
	}
	if err != nil {
		return 0
	}
	return n
}
