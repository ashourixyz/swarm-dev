package main

import (
	"io"
	"os"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outcomes"
	"github.com/redscaresu/swarm-dev/internal/policy"
)

// outcomesFailed is outcomes' exit code on every stop, the usage line too, as bash's die gave.
const outcomesFailed = 1

// The environment outcomes reads beside the frame. flow_report (bin/lib/reports.sh) sets both on its
// run; once flow is in Go it hands them over itself.
const (
	outcomesFreshVar  = "SWARM_GH_FRESH"     // flow --no-cache: no cached record or PR line is read
	outcomesReworkVar = "SWARM_REWORK_SINCE" // flow's --since, which bounds rework's search in place of outcomes' own
)

func init() {
	// swarm.sh outcomes, and bash's flow_report, which runs `binary_run outcomes`; the dataset entry
	// runs it in-process (outcomesIn).
	register("outcomes", entry{needsFrame: true, run: outcomesCmd})
}

// outcomesCmd is swarm.sh outcomes [--since YYYY-MM-DD] (outcomes.Report, over the frame's logs,
// lists, settings, gh cache and backlog conductor). It prints the rows, then the recurring block, and
// exits 0. Every stop exits outcomesFailed with its line, after what the join made before it failed.
// It runs gh and git from PATH, and writes nothing but .swarm/outcomes-prs.tsv and the gh cache.
func outcomesCmd(c *call) int {
	rows, block, err := outcomes.Report(outcomesIn(c, c.args))
	if _, werr := io.WriteString(c.stdout, rows+block); werr != nil && err == nil {
		return c.die(outcomesFailed, "outcomes: write the rows: "+werr.Error())
	}
	if err != nil {
		return c.die(outcomesFailed, err.Error())
	}
	return 0
}

// outcomesIn is what outcomes.Report reads for a run with args: the frame's logs, lists, settings, gh
// cache and backlog conductor, gh and git from PATH, and the environment's fresh and rework settings.
// dataset runs outcomes in-process over the same.
func outcomesIn(c *call, args []string) outcomes.ReportIn {
	f := c.frame
	return outcomes.ReportIn{
		Args: args, Store: c.store, Repo: git.Repo{},
		Host:  func(dir string) iface.CodeHost { return gh.Host{Dir: dir} },
		Board: f.board, ProjectDir: f.project, ReposDir: f.setting(reposDirKey),
		AgentsLog: f.agentsLog, EventsLog: f.eventsLog, FindingsLog: f.findingsLog,
		ClaudeProjects: f.claudeProjects, SessionsDir: f.sessionsDir,
		BuilderRoles: f.builderRoles, FindingReviewers: f.findingReviewers,
		Policy: policy.Settings{
			MinModel:         f.setting(policyMinModelKey),
			RiskyEffort:      f.setting(policyRiskyKey),
			FallbackReviewer: f.setting(policyFallbackKey),
		},
		Backlog: f.backlogConductor, GHCache: f.ghCache,
		Fresh: os.Getenv(outcomesFreshVar) != "", ReworkSince: os.Getenv(outcomesReworkVar),
		Loc: time.Local, Stderr: c.stderr,
	}
}
