package main

import (
	"path/filepath"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

// rateBackoffFile is the budget file under the frame's project, bin/lib/merge.sh's GH_RATE.
const rateBackoffFile = ".swarm/gh-rate"

// rateBackoffMode is the setting that picks whether a poll loop reads by GraphQL or REST (ghrate.Mode).
const rateBackoffMode = "gh_api"

// rateBackoffREST reports whether gh_api's rule gives REST for one read made now, outside a poll loop.
func rateBackoffREST(c *call) bool {
	file := ghrate.File{Store: c.store, Path: filepath.Join(c.frame.project, rateBackoffFile)}
	return file.Form(ghrate.Mode(c.frame.setting(rateBackoffMode)), "", clock.Real().Unix()) == ghrate.FormREST
}
