package main

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// resendBoxArgs is how many arguments _resend-box takes: <agents.tsv> <name> <projects> <since> <slack>.
const resendBoxArgs = 5

// resendBoxUsage names _resend-box's arguments in its usage line.
const resendBoxUsage = "_resend-box takes <agents.tsv> <name> <projects> <since> <slack>"

// anyTime is the <since> that counts any turn in the session, where the slack is never read.
const anyTime = "-"

// The exits of _resend-box, which resend_pass reads.
const (
	boxUnsent  = 10 // a paste in the box, and no turn since
	boxClear   = 11 // no paste in the box
	boxUnknown = 12 // a paste, and no session log to say whether a turn ran
	boxTurned  = 13 // a paste, and a turn since
)

func init() {
	// resend_pass (bin/lib/lifecycle.sh) runs it in place of its inline program over panes.py.
	register("_resend-box", entry{needsFrame: true, run: resendBox})
}

// resendBox is the _resend-box entry, the box check of resend_pass: it reads a pane's text on stdin
// and exits boxClear when screen.UnsentBrief finds no paste in its input box. Otherwise it asks
// sessions.TurnSince whether <name>'s session (the last agents.tsv line at <agents.tsv> that names it)
// has a turn under <projects> later than <slack> seconds before <since>, or any turn with a <since>
// of "-". It exits boxUnsent for none, boxTurned for one and boxUnknown when it cannot say. A <slack>
// that is not a whole number reads as a turn, as panes.py's unreadable time does. It writes nothing.
// Text that is not UTF-8, and a session log that TurnSince fails on, exit 1, as python3's uncaught
// error did, which resend_pass tries again next poll. With any other number of arguments it exits
// exitUsage.
func resendBox(c *call) int {
	if len(c.args) != resendBoxArgs {
		return c.die(exitUsage, resendBoxUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	log, name, projects, since := c.args[0], c.args[1], c.args[2], c.args[3]
	slack := c.args[4] // outcome-scan: ok c.args[4] is the <slack> argument; this line reads no file's column
	text, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_resend-box: reading the pane: "+err.Error())
	}
	// python3 read stdin as strict UTF-8 under a UTF-8 locale.
	if !utf8.Valid(text) {
		return c.die(1, "_resend-box: the pane's text is not UTF-8")
	}
	if !screen.UnsentBrief(string(text)) {
		return boxClear
	}
	n := 0
	if since != anyTime {
		if n, err = strconv.Atoi(strings.TrimSpace(slack)); err != nil {
			return boxTurned
		}
	}
	s := sessions.Sessions{Store: c.store, Projects: projects}
	turn, err := s.TurnSince(s.SessionID(log, name), since, n)
	if err != nil {
		return c.die(1, "_resend-box: "+err.Error())
	}
	switch turn {
	case sessions.NoTurn:
		return boxUnsent
	case sessions.Turned:
		return boxTurned
	default:
		return boxUnknown
	}
}
