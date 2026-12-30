package main

import (
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// bgRunningMin and bgRunningMax are how many arguments _bg-running takes:
// <agents.tsv> <name> <projects> <stall_minutes> [<now>].
const (
	bgRunningMin = 4
	bgRunningMax = 5
)

// bgRunningBetween is the first argument of the form that asks bgtasks' Between:
// --between <agents.tsv> <name> <projects> <herdr status> [<session>]. bgRunningBetweenMin and
// bgRunningBetweenMax count them all.
const (
	bgRunningBetween    = "--between"
	bgRunningBetweenMin = 5
	bgRunningBetweenMax = 6
	// bgRunningBetweenStatus is where herdr's status sits among the arguments.
	bgRunningBetweenStatus = 4
)

// The words the --between form prints: bgRunningBetweenYes when the agent is between turns, and
// bgRunningBetweenNo, with exit bgRunningNo, when it is not or its log cannot be read.
const (
	bgRunningBetweenYes = "between"
	bgRunningBetweenNo  = "busy"
)

// bgRunningNo is _bg-running's exit code when the session waits on no background task that counts,
// and when the Python would have raised, as the inline program's exit 1 and its traceback were.
const bgRunningNo = 1

func init() {
	// Neither form has a bash caller left: next and a note's later wake run bgRunningBetweenCmd in process
	// (next.go's nextBetween), and the wait and the stall reads ask internal/bgtasks. No program runs the
	// entry now; bg_running_test.go calls bgRunningCmd itself.
	register("_bg-running", entry{needsFrame: true, run: func(c *call) int {
		return bgRunningCmd(c, herdr.Runner{}, clock.Real)
	}})
}

// bgRunningCmd is the _bg-running entry, which bash's bg_running ran as
// `binary_run _bg-running <agents.tsv> <name> <projects> <stall_minutes> [<now>]`. It exits 0 when
// <name>'s Claude session, the one agents.tsv records for it (sessions.SessionID), has a background
// task that counts (bgtasks.Scan over its log under <projects>, the folder taken as a glob pattern,
// then Running, asking runner whether a process holds each output file, with now's time when <now>
// is ""), and bgRunningNo otherwise. A log that cannot be read has none. It prints nothing and writes
// nothing. Where the Python raised (a log line or argument it could not read), it exits bgRunningNo
// with one line on stderr, and logs no outcome, as the traceback did not.
//
// `_bg-running --between <agents.tsv> <name> <projects> <herdr status> [<session>]` is
// bgRunningBetweenCmd's. With any other arguments it exits exitUsage with one line.
func bgRunningCmd(c *call, runner iface.AgentRunner, now func() time.Time) int {
	if len(c.args) > 0 && c.args[0] == bgRunningBetween {
		return bgRunningBetweenCmd(c, runner)
	}
	if len(c.args) < bgRunningMin || len(c.args) > bgRunningMax {
		return c.die(exitUsage, "_bg-running takes <agents.tsv> <name> <projects> <stall_minutes> [<now>], and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	at := ""
	if len(c.args) == bgRunningMax {
		at = c.args[bgRunningMax-1] // outcome-scan: ok the <now> argument, epoch seconds; no file is read
	}
	s := sessions.Sessions{Store: c.store, Projects: c.args[2]}
	lines, _ := s.Log(s.SessionID(c.args[0], c.args[1]))
	tasks, err := bgtasks.Scan(lines)
	running := false
	if err == nil {
		running, err = tasks.Running(c.args[3], at, float64(now().UnixNano())/nanosPerSecond, runner)
	}
	if err != nil {
		// A stderr that fails to take the line leaves the same exit code, which is what bash reads.
		_, _ = c.stderr.Write([]byte("swarm: _bg-running: " + err.Error() + "\n"))
		return bgRunningNo
	}
	if !running {
		return bgRunningNo
	}
	return 0
}

// bgRunningBetweenCmd is `_bg-running --between <agents.tsv> <name> <projects> <herdr status>
// [<session>]`, which nextBetween runs in process. It prints bgRunningBetweenYes and exits 0 when the
// session is between turns (bgtasks' Between over its log, with herdr's status for it), and otherwise
// prints bgRunningBetweenNo and exits bgRunningNo. The session is <session>, the one a caller resolved
// (herdr's for the agent's pane, say), or with none or "" the one agents.tsv records for <name>, followed
// to where a /clear moved it (restartSessionCurrent), as bash's upgrade_sid followed it. No session,
// or a log that cannot be read, is not between turns, since nothing shows the turn or its tasks. A log
// line Scan cannot read gives one line on stderr too. With another count of arguments it exits
// exitUsage with one line.
func bgRunningBetweenCmd(c *call, runner iface.AgentRunner) int {
	if len(c.args) < bgRunningBetweenMin || len(c.args) > bgRunningBetweenMax {
		return c.die(exitUsage, "_bg-running --between takes <agents.tsv> <name> <projects> <herdr status> [<session>], and was given "+
			strconv.Itoa(len(c.args)-1)+" argument(s)")
	}
	s := sessions.Sessions{Store: c.store, Projects: c.args[3]}
	id := ""
	if len(c.args) == bgRunningBetweenMax {
		id = c.args[bgRunningBetweenMax-1]
	}
	if id == "" {
		if id = s.SessionID(c.args[1], c.args[2]); id != "" {
			id = restartSessionCurrent(c, id)
		}
	}
	between := false
	if lines, ok := s.Log(id); ok {
		var err error
		if between, err = bgtasks.Between(lines, c.args[bgRunningBetweenStatus], runner); err != nil { // outcome-scan: ok herdr's status argument; no file is read
			// A stderr that fails to take the line leaves the same exit code, which is what bash reads.
			_, _ = c.stderr.Write([]byte("swarm: _bg-running --between: " + err.Error() + "\n"))
		}
	}
	word, rc := bgRunningBetweenNo, bgRunningNo
	if between {
		word, rc = bgRunningBetweenYes, 0
	}
	// A stdout that fails to take the word leaves the exit code, which is what bash reads.
	_, _ = c.stdout.Write([]byte(word + "\n"))
	return rc
}
