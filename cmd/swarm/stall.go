package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/stall"
)

// The two forms _stall takes after <events.tsv>, and how many arguments each needs at least: story
// <name>, and age <slug> <name> [<sign>...]. The age form's signs start at stallAgeArgs.
const (
	stallStory     = "story"
	stallAge       = "age"
	stallStoryArgs = 3
	stallAgeArgs   = 4
)

// The places of _stall's arguments: the events.tsv path, the form, then the form's own.
const (
	stallEvents = iota
	stallMode
	stallName // story's <name>, and age's <slug>
	stallAgeName
)

// exitStall is _stall's exit when it can print no age, as python3 exited 1 where int() raised.
const exitStall = 1

func init() {
	// bash's stall_py ran it; the wait (wait.go) now reads stall.StoryFor in process, and the fixtures run
	// the entry.
	register("_stall", entry{needsFrame: true, run: stallCmd})
}

// stallCmd is the _stall entry, which bash's stall_py ran as
// `binary_run _stall <events.tsv> story <name>`, with the story rows (story_rows) on stdin, or
// `binary_run _stall <events.tsv> age <slug> <name> [<sign>...]`. story prints the slug of the story
// <name> builds (stall.StoryFor over stall.StoryRows of stdin), or an empty line with none; it reads
// no events.tsv. age prints the minutes since the newest sign of life (stall.Age over
// stall.LastSeen of events.tsv and the signs, on the real clock), or an empty line with no sign. It
// writes nothing, and exits 0. Where the minutes are no finite number it prints no line and exits
// exitStall with one line on stderr, and bash reads no age. With another form, or too few
// arguments, it exits exitUsage with one line.
func stallCmd(c *call) int {
	usage := "_stall takes <events.tsv> story <name>, or <events.tsv> age <slug> <name> [<sign>...], and was given "
	if len(c.args) <= stallMode {
		return c.die(exitUsage, usage+strconv.Itoa(len(c.args))+" argument(s)")
	}
	line := ""
	switch mode := c.args[stallMode]; {
	case mode == stallStory && len(c.args) == stallStoryArgs:
		// A stdin that cannot be read leaves no rows, so the name builds no story.
		text, _ := io.ReadAll(c.stdin)
		line = stall.StoryFor(c.args[stallName], stall.StoryRows(string(text)))
	case mode == stallAge && len(c.args) >= stallAgeArgs:
		seen := stall.LastSeen(c.store, c.args[stallEvents])
		signs := c.args[stallAgeArgs:] // outcome-scan: ok _stall's own arguments, the signs; it reads events.tsv through stall.LastSeen
		age, _, err := stall.Age(seen, c.args[stallName], c.args[stallAgeName], signs, clock.Real())
		if err != nil {
			return c.die(exitStall, "_stall: "+err.Error())
		}
		line = age
	default:
		return c.die(exitUsage, usage+strconv.Itoa(len(c.args))+" argument(s), the form "+strconv.Quote(mode))
	}
	// A stdout that fails to take the line leaves bash an empty answer, as a failed python3 did.
	_, _ = c.stdout.Write([]byte(line + "\n"))
	return 0
}
