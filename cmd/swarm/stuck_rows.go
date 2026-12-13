package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
	"github.com/redscaresu/swarm-dev/internal/stuckrows"
)

// stuckRowsArgs is how many arguments _stuck-rows takes: <agents.tsv> <projects> <stuck> <panes> <roles>.
const stuckRowsArgs = 5

// stuckRowsUsage names _stuck-rows' arguments in its usage line.
const stuckRowsUsage = "_stuck-rows takes <agents.tsv> <projects> <stuck> <panes> <roles>"

func init() {
	// question_waits (bin/lib/lifecycle.sh) runs it, and _prompt-lines (prompt_lines.go) in-process, in
	// place of prompt_lines' old inline Python row program.
	register("_stuck-rows", entry{needsFrame: true, run: stuckRows})
}

// stuckRows is the _stuck-rows entry, the row program of prompt_lines: it reads herdr's agent list on
// stdin, <agents.tsv> and <stuck> (.swarm/lead/stuck), and prints stuckrows.Rows' rows, one per line,
// `<name>\t<pane>\t<key>`. <panes> is own_panes' output and <roles> CO_WRITER_ROLES. Each key's work
// is the newest own work in the agent's main session log under <projects> (sessiontail.LastWork).
// It writes nothing. Where the program failed as a whole (a list that is not herdr's JSON), it prints
// no row and exits 1 with one line, so the caller keeps what it had: _prompt-lines LEAD_SEEN's prompt:
// lines, question_waits no question. With any other number of arguments it exits exitUsage.
func stuckRows(c *call) int {
	if len(c.args) != stuckRowsArgs {
		return c.die(exitUsage, stuckRowsUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	agents, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_stuck-rows: reading the agent list: "+err.Error())
	}
	projects := c.args[1]
	in := stuckrows.Input{
		Agents: agents, Own: c.args[3], Roles: c.args[4], // outcome-scan: ok c.args[4] is the <roles> argument; this line reads no file's column
		AgentsLog: c.readOrNil(c.args[0]), Stuck: c.readOrNil(c.args[2]),
		Work: func(session string) (int64, bool) {
			path := report.Logs{Store: c.store}.SessionLog(projects, session, "")
			if path == "" {
				return 0, false
			}
			t, ok, err := sessiontail.LastWork(c.store, path)
			return t, ok && err == nil
		},
	}
	rows, err := stuckrows.Rows(in)
	if err != nil {
		return c.die(1, "_stuck-rows: "+err.Error())
	}
	if len(rows) > 0 {
		if _, err := fmt.Fprintln(c.stdout, strings.Join(rows, "\n")); err != nil {
			return c.die(1, "_stuck-rows: writing the rows: "+err.Error())
		}
	}
	return 0
}

// readOrNil is path's bytes through the store, or nil for a read that failed, which the row program
// takes as an empty file, as its Python's `except OSError: pass` did.
func (c *call) readOrNil(path string) []byte {
	data, err := c.store.ReadFile(path)
	if err != nil {
		return nil
	}
	return data
}
