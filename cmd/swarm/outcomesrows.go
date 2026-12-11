package main

import (
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/outcomesrows"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// outcomesRowsArgs is how many arguments _outcomes-rows takes:
// <agents> <events> <since> <projects> <roles> <archive>.
const outcomesRowsArgs = 6

// outcomesRowsUsage names _outcomes-rows' arguments in its usage line.
const outcomesRowsUsage = "_outcomes-rows takes <agents> <events> <since> <projects> <roles> <archive>"

// outcomesRowsFailed is _outcomes-rows' exit code where outcomes_rows.py raised.
const outcomesRowsFailed = 1

// outcomesRowsModelVar is the escalate role's model (policy escalate), which the caller hands the
// entry, as bash's outcomes_report did: an escalate line pairs with an escalate build only when it
// started one on that model.
const outcomesRowsModelVar = "SWARM_ESCALATE_MODEL"

func init() {
	// Nothing in bin/ runs it since outcomes moved to Go, which reads the rows in-process; its body
	// fixture (tests/diff_fixtures_outcomes_rows.sh) still checks internal/outcomesrows' starts.
	register("_outcomes-rows", entry{needsFrame: true, run: outcomesRowsEntry})
}

// outcomesRowsEntry is the _outcomes-rows entry, `_outcomes-rows <agents> <events> <since>
// <projects> <roles> <archive>`: one row per builder line of <agents> whose role is one of the
// space-separated <roles>, from the day <since> on, each a line on stdout (outcomesrows.Reader). It
// reads SWARM_ESCALATE_MODEL, and the local zone from TZ, where a build with no session log starts
// at 00:00 on its day. It writes nothing. SWARM_ESCALATE_MODEL unset, where the Python raised
// KeyError, and anything else the Python raised at, exit outcomesRowsFailed with one line and no
// row; any other number of arguments exits exitUsage with one line.
func outcomesRowsEntry(c *call) int {
	if len(c.args) != outcomesRowsArgs {
		return c.die(exitUsage, outcomesRowsUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	model, ok := os.LookupEnv(outcomesRowsModelVar)
	if !ok {
		return c.die(outcomesRowsFailed, "_outcomes-rows: "+outcomesRowsModelVar+" is not set")
	}
	a := c.args
	r := outcomesrows.Reader{
		Logs:  outcomesrows.Logs{Logs: report.Logs{Store: c.store}},
		Rules: outcomesrows.Rules{EscalateModel: model, Loc: time.Local},
	}
	p := outcomesrows.Paths{Agents: a[0], Events: a[1], Projects: a[3], Archive: a[5]}
	rows, err := r.Rows(p, a[2], strings.Fields(a[4])) // outcome-scan: ok _outcomes-rows' arguments, not a row of events.tsv
	if err != nil {
		return c.die(outcomesRowsFailed, "_outcomes-rows: "+err.Error())
	}
	var out strings.Builder
	for _, row := range rows {
		out.WriteString(row + "\n")
	}
	// The rows are the run's whole output: a stdout that cannot take them leaves the caller none to read.
	if _, err := io.WriteString(c.stdout, out.String()); err != nil {
		return c.die(outcomesRowsFailed, "_outcomes-rows: write the rows: "+err.Error())
	}
	return 0
}
