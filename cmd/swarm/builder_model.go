package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/ladder"
)

func init() {
	// bash's builder_model (bin/lib/lifecycle.sh) runs it in place of its awk over agents.tsv.
	register("_builder-model", entry{needsFrame: true, run: builderModelCmd})
}

// builderModelCmd is the _builder-model entry, which bash's builder_model runs as `binary_run
// _builder-model <slug>`. It prints ladder.BuilderModel over the frame's agents.tsv (AGENTS_LOG) on a
// line of its own: the model of the newest line for <slug>'s builder, an empty line for none, as the
// awk printed. An agents.tsv that cannot be read holds no line, as the awk's 2>/dev/null left it. It
// exits 0, 1 when stdout fails, and exitUsage with one line for other than one argument or a frame
// AGENT_NAME_MAX that is no whole number.
func builderModelCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_builder-model takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(exitUsage, "_builder-model: the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	data, _ := c.store.ReadFile(c.frame.agentsLog)
	if _, err := io.WriteString(c.stdout, ladder.BuilderModel(string(data), c.args[0], limit)+"\n"); err != nil {
		return c.die(1, "_builder-model: cannot print: "+err.Error())
	}
	return 0
}
