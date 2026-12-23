package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/resend"
)

// resendBoxArgs is how many arguments _resend-box takes: <agents.tsv> <name> <projects> <since> <slack>.
const resendBoxArgs = 5

// resendBoxUsage names _resend-box's arguments in its usage line.
const resendBoxUsage = "_resend-box takes <agents.tsv> <name> <projects> <since> <slack>"

// The exits of _resend-box, which resend_pass reads.
const (
	boxUnsent  = 10 // a paste in the box, and no turn since
	boxClear   = 11 // no paste in the box
	boxUnknown = 12 // a paste, and no session log to say whether a turn ran
	boxTurned  = 13 // a paste, and a turn since
)

// resendBoxExits is the exit of each of resend.Box's verdicts.
var resendBoxExits = map[resend.Verdict]int{
	resend.BoxUnsent: boxUnsent, resend.BoxClear: boxClear, resend.BoxUnknown: boxUnknown, resend.BoxTurned: boxTurned,
}

func init() {
	// resend_pass (bin/lib/lifecycle.sh) runs it in place of its inline program over panes.py.
	register("_resend-box", entry{needsFrame: true, run: resendBox})
}

// resendBox is the _resend-box entry, the box check of resend_pass: it reads a pane's text on stdin and
// exits with resend.Box's verdict on it for <name>'s session (the last agents.tsv line at <agents.tsv>
// that names it) under <projects>, <since> and <slack>: boxClear, boxUnsent, boxTurned or boxUnknown.
// It writes nothing. Text that is not UTF-8, and a session log that TurnSince fails on, exit 1, as
// python3's uncaught error did, which resend_pass tries again next poll. With any other number of
// arguments it exits exitUsage.
func resendBox(c *call) int {
	if len(c.args) != resendBoxArgs {
		return c.die(exitUsage, resendBoxUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slack := c.args[4] // outcome-scan: ok c.args[4] is the <slack> argument; this line reads no file's column
	q := resend.BoxQuery{Log: c.args[0], Name: c.args[1], Projects: c.args[2], Since: c.args[3], Slack: slack}
	text, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_resend-box: reading the pane: "+err.Error())
	}
	v, err := resend.Box(c.store, q, string(text))
	if err != nil {
		return c.die(1, "_resend-box: "+err.Error())
	}
	return resendBoxExits[v]
}
