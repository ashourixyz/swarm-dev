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
// as `binary_run _require-trusted <cwd> <config>`. It finds the folder Claude Code keys trust for
// <cwd> on (trust.Root), reads <config>, a .claude.json, through the store and decides with
// trust.Decide. It exits 0, printing nothing, when Claude Code trusts that root (or the file cannot
// be read or is not JSON). When it does not, it dies with 1 and the line naming the root and the
// trust prompt, as bash's require_trusted died. A root it cannot find (git past its bound, or <cwd>
// no folder) dies with 1 too. With any other number of arguments it exits exitUsage with one line.
func requireTrusted(c *call, repo iface.Repo) int {
	if len(c.args) != trustedArgs {
		return c.die(exitUsage, "_require-trusted takes <cwd> <config>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	cwd, config := c.args[0], c.args[1]
	root, inGit, err := trust.Root(repo, c.store, cwd)
	if err != nil {
		return c.die(1, "cannot find the folder Claude Code would trust for "+cwd+": "+err.Error())
	}
	data, err := c.store.ReadFile(config)
	if code := trust.Decide(data, err, root, inGit); code != 0 {
		return c.die(code, "Claude Code does not trust "+root+" yet, so the agent would stall on its trust prompt. Run claude in "+root+" once, accept the prompt, then try again.")
	}
	return 0
}
