package main

import (
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/dataset"
)

// datasetArgs is how many paths datasetWriter takes:
// <board> <agents> <events> <findings> <projects> <archive> <out>.
const datasetArgs = 7

// datasetWriter is the writer over its seven paths, <board> <agents> <events> <findings>
// <projects> <archive> <out>, its project the folder two above <findings>. It runs git from PATH and
// writes on c's streams.
func datasetWriter(c *call, a [datasetArgs]string) dataset.Dataset {
	return dataset.Dataset{
		Records: dataset.Records{
			Store: c.store,
			Paths: dataset.Paths{Agents: a[1], Events: a[2], Projects: a[4], Archive: a[5], // outcome-scan: ok datasetWriter's paths, not a row of events.tsv
				Project: dataset.ProjectOf(a[3]), Out: a[6]},
		},
		Git:    dataset.NewGit(git.Repo{}, c.store, c.stderr),
		Board:  a[0],
		Stdout: c.stdout,
	}
}
