package main

import (
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/outcomesjoin"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// outcomesJoinArgs is how many arguments _outcomes-join takes: <findings> <board> <events>.
const outcomesJoinArgs = 3

// outcomesJoinFailed is _outcomes-join's exit code where outcomes_join.py raises.
const outcomesJoinFailed = 1

// The environment the join's caller hands it, as bash's outcomes_report did.
const (
	metaVar    = "SWARM_META"              // per slug, its kind, risk, PRs, epic and whether gh answered
	rowsVar    = "SWARM_ROWS"              // outcomes_rows' rows
	sinceVar   = "SWARM_REWORK_SINCE"      // flow's --since, else outcomes' own, which bounds rework's search
	backlogVar = "SWARM_BACKLOG_CONDUCTOR" // the backlog conductor's name today (conductor_name backlog)
)

func init() {
	// Nothing in bin/ runs it since outcomes moved to Go, which runs the join in-process; its body
	// fixture (tests/diff_fixtures_outcomes_join.sh) still checks internal/outcomesjoin's starts.
	register("_outcomes-join", entry{needsFrame: true, run: outcomesJoin})
}

// outcomesJoin is the _outcomes-join entry, `_outcomes-join <findings> <board> <events>`: the
// binary's outcomes_join.py (outcomesjoin.Join). It reads SWARM_META, SWARM_ROWS, SWARM_REWORK_SINCE
// and SWARM_BACKLOG_CONDUCTOR here. The gh cache reads SWARM_GH_CACHE and SWARM_GH_FRESH, and the
// findings readers SWARM_FINDING_REVIEWERS, each from the environment.
// It runs gh and git from PATH, and writes nothing but the gh cache. SWARM_META or SWARM_ROWS
// unset, where the Python raises KeyError, and anything else the Python raises at, exit
// outcomesJoinFailed with one line; any other number of arguments exits exitUsage with one line.
func outcomesJoin(c *call) int {
	if len(c.args) != outcomesJoinArgs {
		return c.die(exitUsage, "_outcomes-join takes <findings> <board> <events>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	meta, ok := os.LookupEnv(metaVar)
	if !ok {
		return c.die(outcomesJoinFailed, "_outcomes-join: "+metaVar+" is not set")
	}
	rows, ok := os.LookupEnv(rowsVar)
	if !ok {
		return c.die(outcomesJoinFailed, "_outcomes-join: "+rowsVar+" is not set")
	}
	j := outcomesjoin.Join{
		Store: c.store,
		Repo:  git.Repo{},
		Rework: outcomesjoin.Rework{
			// Outcomes runs before flow makes its gh state file, so this GH shares no limit through one.
			GH:       &report.GH{Host: gh.Host{}, Store: c.store},
			Cache:    ghcache.Cache{Store: c.store},
			Findings: report.Findings{Store: c.store},
		},
		Meta: meta, Rows: rows, Since: os.Getenv(sinceVar), Backlog: os.Getenv(backlogVar),
		Stdout: c.stdout, Stderr: c.stderr,
	}
	if err := j.Run(outcomesjoin.Paths{Findings: c.args[0], Board: c.args[1], Events: c.args[2]}); err != nil {
		return c.die(outcomesJoinFailed, "_outcomes-join: "+err.Error())
	}
	return 0
}
