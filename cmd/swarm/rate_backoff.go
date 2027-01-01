package main

// rateBackoffFile is the budget file under the frame's project, bin/lib/merge.sh's GH_RATE.
const rateBackoffFile = ".swarm/gh-rate"

// rateBackoffMode is the setting that picks whether a poll loop, or the gh shim's read of a PR,
// a PR list or a repo, goes by GraphQL or REST (ghrate.Mode).
const rateBackoffMode = "gh_api"
