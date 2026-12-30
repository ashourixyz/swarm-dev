package main

import (
	"errors"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// builderStateBound is how long a start's one read of herdr's agent list for builder_state may take
// (story.go): merge.sh's HERDR_LIST_WAIT, a read of the list's default bound.
const builderStateBound = 30 * time.Second

// builderStateListed is builder_state <slug> over list, the agent list the caller read already (stacked.go's):
// agentnames.BuilderState for <slug>'s builder, named as agent_name names it (cut at the frame's
// AGENT_NAME_MAX), with the frame's STATE_DIR's tab records: open, none or unknown. Only with HERDR_ENV 1 is
// the list read. The error is a frame AGENT_NAME_MAX or STATE_DIR it cannot use.
func builderStateListed(c *call, list, slug string) (string, error) {
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return "", errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return "", err
	}
	return agentnames.BuilderState(c.store, agentnames.Builder{
		InHerdr: c.frame.env["HERDR_ENV"] == "1",
		List:    func() ([]byte, error) { return []byte(list), nil },
		State:   state,
		Name:    agentnames.Cut(slug, limit),
	}), nil
}
