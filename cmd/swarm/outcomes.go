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

// outcomesReworkVar is the one setting outcomes reads beside the frame: a --since that bounds
// rework's search in place of outcomes' own. flow hands its --since to outcomes.Report itself, and
// the tests set this to run outcomes as flow runs it.
const outcomesReworkVar = "SWARM_REWORK_SINCE"

func init() {
	// swarm.sh outcomes. The dataset and flow entries run outcomes.Report in their own process, with
	// outcomesIn's input.
	register("outcomes", entry{needsFrame: true, run: outcomesCmd})
}

// outcomesCmd is swarm.sh outcomes [--since YYYY-MM-DD] (outcomes.Report, over the frame's logs,
// lists, settings, gh cache and backlog conductor). It prints the rows, then the recurring block, and
// exits 0. Every stop exits outcomesFailed with its line, after what the join made before it failed.
// It runs gh and git from PATH, and writes nothing but .swarm/outcomes-prs.tsv and the gh cache. It
// reads GitHub's budget first (reportBudget), before outcomes.Report parses the arguments: a budget
// under half, or one it cannot read, is a stop that prints no row. flow and dataset run
// outcomes.Report itself, not this entry, so their run reads the budget once.
func outcomesCmd(c *call) int {
	if code, refused := reportBudget(c, gh.Host{}, "outcomes", outcomesFailed); refused {
		return code
	}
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
// cache and backlog conductor, gh and git from PATH, and the environment's rework setting. dataset
// and flow run outcomes in-process over the same; flow sets its own rework bound and fresh read.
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
		ReworkSince: os.Getenv(outcomesReworkVar),
		Loc:         time.Local, Stderr: c.stderr,
	}
}
