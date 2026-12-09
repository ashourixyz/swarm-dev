package main

import (
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/dataset"
)

// datasetArgs is how many arguments _dataset takes:
// <board> <agents> <events> <findings> <projects> <archive> <out>.
const datasetArgs = 7

// datasetUsage names _dataset's arguments in its usage line.
const datasetUsage = "_dataset takes <board> <agents> <events> <findings> <projects> <archive> <out>"

// datasetFailed is _dataset's exit code where dataset.py raised.
const datasetFailed = 1

// The environment dataset_report (bin/lib/reports.sh) hands the entry.
const (
	datasetRowsVar = "SWARM_ROWS" // outcomes' rows, header first, without the recurring block
	datasetPRsVar  = "SWARM_PRS"  // per merged PR of a finished story: slug, repo, url, mergedAt, merge commit, headlines
)

func init() {
	// dataset_report (bin/lib/reports.sh) runs it to write .swarm/dataset.jsonl.
	register("_dataset", entry{needsFrame: true, run: datasetEntry})
}

// datasetEntry is the _dataset entry, `_dataset <board> <agents> <events> <findings> <projects>
// <archive> <out>`: one JSON line per finished story in <out>, its plan beside what its build took,
// with the last run's lines of the stories this run cannot read kept (dataset.Dataset). It reads
// SWARM_ROWS and SWARM_PRS, a SWARM_PRS unset reading as empty. The project is the folder two above
// <findings>. It runs git from PATH and fetches each repo's origin once, and writes only <out>. It
// prints the `wrote` line on stdout. SWARM_ROWS unset, and anything else dataset.py raised at, exit
// datasetFailed with one line and leave <out> as it was; any other number of arguments exits exitUsage.
func datasetEntry(c *call) int {
	if len(c.args) != datasetArgs {
		return c.die(exitUsage, datasetUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	rows, ok := os.LookupEnv(datasetRowsVar)
	if !ok {
		return c.die(datasetFailed, "_dataset: "+datasetRowsVar+" is not set")
	}
	a := c.args
	d := dataset.Dataset{
		Records: dataset.Records{
			Store: c.store,
			Paths: dataset.Paths{Agents: a[1], Events: a[2], Projects: a[4], Archive: a[5], // outcome-scan: ok _dataset's arguments, not a row of events.tsv
				Project: dataset.ProjectOf(a[3]), Out: a[6]},
		},
		Git:    dataset.NewGit(git.Repo{}, c.store, c.stderr),
		Board:  a[0],
		Stdout: c.stdout,
	}
	if err := d.Run(rows, os.Getenv(datasetPRsVar)); err != nil {
		return c.die(datasetFailed, "_dataset: "+err.Error())
	}
	return 0
}
