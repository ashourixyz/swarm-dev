package main

// remove_item.go is the _remove-item entry, which bash's remove_item (bin/lib/board.sh) runs for
// drop_story until drop-port moves drop to Go and deletes them both.

import (
	"context"
	"strconv"
)

// removeItemUsage starts the line a call with the wrong arguments prints.
const removeItemUsage = "_remove-item takes <verb> <slug> <file> [<reason>]"

// The fewest and the most arguments _remove-item takes.
const (
	removeItemMinArgs = 3
	removeItemMaxArgs = 4
)

func init() {
	register("_remove-item", entry{needsFrame: true, run: runRemoveItem})
}

// runRemoveItem is `_remove-item <verb> <slug> <file> [<reason>]`: boarditem's RemoveItem over the
// board finish acts on (finishBoard). It prints what RemoveItem prints, and a refusal or a failure
// dies with its line and exits finishFailed, which remove_item passes on as its die. Any other number
// of arguments exits exitUsage with one line. A TERM, HUP or INT exits as finish's does.
func runRemoveItem(c *call) int {
	if n := len(c.args); n < removeItemMinArgs || n > removeItemMaxArgs {
		return c.die(exitUsage, removeItemUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	why := ""
	if len(c.args) == removeItemMaxArgs {
		why = c.args[3]
	}
	return refsStopped(func(stop context.Context) int {
		if err := finishBoard(c, stop).RemoveItem(c.args[0], c.args[1], c.args[2], why); err != nil {
			return c.die(finishFailed, err.Error())
		}
		return 0
	})
}
