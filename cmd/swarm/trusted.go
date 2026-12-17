package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/trust"
)

// trustedArgs is how many arguments _require-trusted takes: <cwd> <config>.
const trustedArgs = 2

func init() {
	// bash's require_trusted runs it in place of the Python helper it replaced.
	register("_require-trusted", entry{needsFrame: true, run: func(c *call) int {
		return requireTrusted(c, git.Repo{})
	}})
}

// requireTrusted is the _require-trusted entry, which bash's require_trusted (bin/lib/agents.sh) runs
// as `binary_run _require-trusted <cwd> <config>`: trust.Require over <config>, a .claude.json, read
// through the store. It exits 0, printing nothing, when Claude Code trusts the folder it keys <cwd> on
// (or the file cannot be read or is not JSON). When it does not, or that folder cannot be found (git
// past its bound, or <cwd> no folder), it dies with 1 and trust.Require's line, as bash's
// require_trusted died. With any other number of arguments it exits exitUsage with one line.
func requireTrusted(c *call, repo iface.Repo) int {
	if len(c.args) != trustedArgs {
		return c.die(exitUsage, "_require-trusted takes <cwd> <config>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	if err := trust.Require(repo, c.store, c.args[0], c.args[1]); err != nil {
		return c.die(1, err.Error())
	}
	return 0
}
