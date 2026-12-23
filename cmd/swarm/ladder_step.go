package main

import (
	"errors"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/ladder"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

// The settings the ladder step reads, and the bash form it runs.
const (
	ladderStepLadderKey = "escalate_ladder"
	ladderStepMinKey    = "min_model"
	ladderStepChild     = "_step-up"
	ladderStepUsage     = "_ladder-step takes <slug> <trigger> [findings]"
)

func init() {
	// No bash calls it now: the wait (wait.go), close, tell and the red scan run newLadderStep in process,
	// and tests/diff_fixtures_ladder.sh runs the entry.
	register("_ladder-step", entry{needsFrame: true, run: ladderStepCmd})
}

// ladderStep is ladder_step <slug> <trigger> [findings], as newLadderStep makes it: its exit code.
type ladderStep func(slug, trigger, findings string) int

// ladderStepCmd is the _ladder-step entry: `_ladder-step <slug> <trigger> [findings]`, which exits as
// newLadderStep's step does (0, 1, STEP_UP_PARTWAY, STEP_UP_BUSY or the _step-up's own code). An empty
// slug or trigger, or other than two or three arguments, exits exitUsage with one line, and a frame it
// cannot read exits 1 with one line.
func ladderStepCmd(c *call) int {
	if n := len(c.args); n < 2 || n > 3 {
		return c.die(exitUsage, ladderStepUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	if c.args[0] == "" || c.args[1] == "" {
		return c.die(exitUsage, ladderStepUsage+", and was given an empty <slug> or <trigger>")
	}
	step, err := newLadderStep(c)
	if err != nil {
		return c.die(1, "_ladder-step: "+err.Error())
	}
	findings := ""
	if len(c.args) == 3 {
		findings = c.args[2]
	}
	return step(c.args[0], c.args[1], findings)
}

// newLadderStep is stepup.LadderStep over c's frame, the one wiring of it: the _ladder-step entry's, and
// the wait's, close's, tell's and the red scan's in place of the bridge. The lock names this process, and build
// starts and builder models are read from the frame's events.tsv and agents.tsv. The step-up is `<bash>
// <home>/bin/swarm.sh _step-up <slug> <trigger> [findings]` through c.swarm, <bash> bash's path on PATH
// as bash's "${BASH}" gave it (bridgeBashPath), with c's environment (a stalled one's reads
// among it), stdin, stdout and stderr, and under c's context when it has one, so a
// red scan's step-up dies at wait-pr's deadline. It catches no signal. It fails on a frame whose
// STEP_UP_BUSY or AGENT_NAME_MAX is no whole number.
func newLadderStep(c *call) (ladderStep, error) {
	busy, err := c.frame.stepUpBusy()
	if err != nil {
		return nil, err
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return nil, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	d := stepup.LadderDeps{
		Store: c.store, ProjectDir: c.frame.project, Pid: os.Getpid(), Busy: busy,
		Ladder: c.frame.setting(ladderStepLadderKey), MinModel: c.frame.setting(ladderStepMinKey),
		BuildStarted: func(slug string) string {
			return eventreads.BuildStarted(c.store, c.frame.eventsLog, slug, agentnames.Cut(slug, limit))
		},
		BuilderModel: func(slug string) string {
			// As builder_model's awk 2>/dev/null, an agents.tsv that cannot be read holds no line.
			data, _ := c.store.ReadFile(c.frame.agentsLog)
			return ladder.BuilderModel(string(data), slug, limit)
		},
		StepUp: func(slug, trigger, findings string) int {
			args := []string{slug, trigger}
			if findings != "" {
				args = append(args, findings)
			}
			// As bash's "${BASH}" ran it, so its ps line, which the differential run labels its calls by, is as it was.
			b := *c
			b.bridgeBashPath = true
			return b.swarm(c.stdout, ladderStepChild, args...)
		},
	}
	return func(slug, trigger, findings string) int { return stepup.LadderStep(d, slug, trigger, findings) }, nil
}
