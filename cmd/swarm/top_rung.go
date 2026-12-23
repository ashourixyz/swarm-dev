package main

import (
	"errors"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/ladder"
)

// topRungLadderKey is the escalate_ladder setting topRungRead reads.
const topRungLadderKey = "escalate_ladder"

func init() {
	// tell's findings rounds read it through tellRules.TopRung; by hand it is read-only (bin/readonly/_top-rung).
	register("_top-rung", entry{needsFrame: true, run: topRungCmd})
}

// topRungCmd is the _top-rung entry, `swarm.sh _top-rung <slug>`, which was bash's top_rung: it exits 0
// when topRungRead holds <slug>'s builder on or above the ladder's top rung, and 1 when not, printing
// nothing. Other than one argument, or a frame AGENT_NAME_MAX that is no whole number with the ladder
// set, exits exitUsage with one line.
func topRungCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_top-rung takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	top, err := topRungRead(c, c.args[0])
	if err != nil {
		return c.die(exitUsage, "_top-rung: "+err.Error())
	}
	if !top {
		return 1
	}
	return 0
}

// topRungRead is ladder.TopRung for slug's builder: its model (ladder.BuilderModel over the frame's
// agents.tsv) under the frame's escalate_ladder and min_model. With the ladder off it reads nothing, as
// bash's top_rung did; an agents.tsv that cannot be read holds no builder. It fails only on a frame
// AGENT_NAME_MAX that is no whole number.
func topRungRead(c *call, slug string) (bool, error) {
	escalate := c.frame.setting(topRungLadderKey)
	if escalate == "" {
		return false, nil
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return false, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	data, _ := c.store.ReadFile(c.frame.agentsLog)
	return ladder.TopRung(ladder.BuilderModel(string(data), slug, limit), escalate, c.frame.setting(policyMinModelKey)), nil
}
