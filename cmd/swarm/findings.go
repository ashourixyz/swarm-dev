package main

import (
	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/findings"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// findingsName is the entry's name: swarm.sh findings, a read-only command, which bin/swarm.sh's
// dispatch runs in the binary through its marker bin/ported/findings.
const findingsName = "findings"

// findingsUsage is the line a missing or empty <repo> or <pr> dies with. bash's ${1:?repo} named a
// line of bin/swarm.sh in its place.
const findingsUsage = "usage: swarm.sh findings <repo> <pr>"

func init() {
	register(findingsName, entry{needsFrame: true, run: func(c *call) int { return findingsRun(c, gh.Host{}, git.Repo{}) }})
}

// findingsRun is `swarm.sh findings <repo> <pr>`: findings.Run over the repo the frame's project and
// repos_dir find, its gh and git calls through host and repo. It exits 0 once it has printed, and 1
// with findings.Run's line. A <repo> or <pr> that is missing or empty dies with findingsUsage and exit
// 1; an argument past <pr> is ignored, as bash ignored it. It writes nothing.
func findingsRun(c *call, host iface.CodeHost, repo iface.Repo) int {
	if len(c.args) < 2 || c.args[0] == "" || c.args[1] == "" {
		return c.die(1, findingsUsage)
	}
	code, msg := findings.Run(findings.Input{
		Name: c.args[0], PR: c.args[1],
		Project: c.frame.project, ReposDir: c.frame.setting(reposDirKey),
		Host: host, Repo: repo, Store: c.store,
		Stdout: c.stdout, Stderr: c.stderr,
	})
	if msg != "" {
		return c.die(code, msg)
	}
	return code
}
