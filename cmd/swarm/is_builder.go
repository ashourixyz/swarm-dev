package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// isBuilderNo is _is-builder's exit code when the agent is no builder, as is_builder's failed test was.
const isBuilderNo = 1

func init() {
	// No bash runs it: the prompt: lines run it in process (leadReadsManualSlug).
	register("_is-builder", entry{needsFrame: true, run: isBuilder})
}

// isBuilder is the _is-builder entry, `_is-builder <name>`, bash's is_builder.
// It exits 0 when the role on <name>'s newest line of the frame's agents.tsv (AGENTS_LOG) is one of
// the frame's BUILDER_ROLES (waitagent.IsBuilder), and isBuilderNo otherwise: with no line for <name>,
// and with no agents.tsv or one that cannot be read, as the awk's failure was. It prints nothing and
// writes nothing. With other than one argument it exits exitUsage with one line.
func isBuilder(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_is-builder takes <name>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	// A log that cannot be read holds no line, as the awk's 2>/dev/null left it.
	data, _ := c.store.ReadFile(c.frame.agentsLog)
	if !waitagent.IsBuilder(string(data), c.args[0], c.frame.builderRoles) {
		return isBuilderNo
	}
	return 0
}
