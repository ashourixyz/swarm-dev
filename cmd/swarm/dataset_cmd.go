package main

import (
	"errors"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/dataset"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outcomes"
)

// datasetCmdFailed is dataset's exit code on every stop, the usage line too, as bash's die gave.
const datasetCmdFailed = 1

// datasetCmdWriterPrefix starts the line of a writer that fails, as the _dataset entry's die says it.
const datasetCmdWriterPrefix = "_dataset: "

func init() {
	// swarm.sh dataset.
	register("dataset", entry{needsFrame: true, run: datasetCmd})
}

// datasetCmd is swarm.sh dataset (dataset.Report): outcomes over the frame, run in-process with no
// arguments, gh from PATH in each story's repo, then the writer over the frame's paths, writing
// <project>/.swarm/dataset.jsonl. outcomes hands on each story's merged PRs (outcomes.ReportIn's
// Merged), so dataset makes no merged PR list of its own for a story outcomes answered for, settled
// or not. It prints the writer's `wrote` line and exits 0. Every stop exits
// datasetCmdFailed with its line, and every stop before the writer leaves the file as it was. It
// reads GitHub's budget first (reportBudget), before dataset.Report parses the arguments, and the
// outcomes run inside reads it no more: a budget under half, or one it cannot read, is such a stop.
func datasetCmd(c *call) int {
	if code, refused := reportBudget(c, gh.Host{}, "dataset", datasetCmdFailed); refused {
		return code
	}
	f := c.frame
	merged := map[string]string{}
	oin := outcomesIn(c, nil)
	oin.Merged = func(slug, lines string) { merged[slug] = lines }
	err := dataset.Report(dataset.ReportIn{
		Args: c.args, Store: c.store, Repo: git.Repo{},
		Host: func(dir string) iface.CodeHost { return gh.Host{Dir: dir} },
		Outcomes: func() (string, error) {
			rows, block, err := outcomes.Report(oin)
			return rows + block, err
		},
		Merged: merged,
		Write: func(rows, prs string) error {
			w := datasetWriter(c, [datasetArgs]string{f.board, f.agentsLog, f.eventsLog, f.findingsLog,
				f.claudeProjects, f.sessionsDir, f.project + dataset.ReportOut})
			if err := w.Run(rows, prs); err != nil {
				return errors.New(datasetCmdWriterPrefix + err.Error())
			}
			return nil
		},
		Board: f.board, ProjectDir: f.project, ReposDir: f.setting(reposDirKey), AgentsLog: f.agentsLog,
		Stderr: c.stderr,
	})
	if err != nil {
		return c.die(datasetCmdFailed, err.Error())
	}
	return 0
}
