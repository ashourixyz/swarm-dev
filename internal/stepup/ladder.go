// This file holds ladder_step and step_due, moved from bin/lib/lifecycle.sh, where ladder_step is now one
// binary_run line: the step-up swarm.sh makes for a trigger it saw itself (close, wait --stall, tell,
// watch, a review pane's wait-pr), one at a time under the story's step lock. cmd/swarm/ladder_step.go
// runs it, as the _ladder-step entry and for the Go callers.

package stepup

import (
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/ladder"
)

// ladderNothing is LadderStep's code when no step-up is due, or with the ladder off.
const ladderNothing = 1

// LadderDeps is what LadderStep and Due read and run.
type LadderDeps struct {
	// Store takes and frees the step lock and looks for the story's .step-up marker.
	Store iface.Store
	// ProjectDir is PROJECT_DIR, under which the lock and the marker are.
	ProjectDir string
	// Pid is the pid the lock names: this process's, which runs until the step-up ends.
	Pid int
	// Ladder and MinModel are the escalate_ladder and min_model settings.
	Ladder, MinModel string
	// Busy is STEP_UP_BUSY: the code when another step-up or a restart of the story holds the lock.
	Busy int
	// BuildStarted is build_started: when the story's build started, empty with none.
	BuildStarted func(slug string) string
	// BuilderModel is builder_model: the model of the story's builder, empty with none.
	BuilderModel func(slug string) string
	// StepUp is `swarm.sh _step-up <slug> <trigger> [findings]`, a swarm.sh of its own, so its die ends
	// it alone: its exit. An empty findings passes no third argument.
	StepUp func(slug, trigger, findings string) int
}

// LadderStep is ladder_step <slug> <trigger> [findings]: with the ladder off it reads nothing, takes no
// lock and gives 1. Else it reads when the build started, then takes the story's step lock, tried once:
// held, it gives Busy. Under the lock, with a step-up Due it runs StepUp and gives its exit (0 stepped
// up, STEP_UP_PARTWAY after the close, any other nothing closed); with none due it gives 1. The lock is
// freed once it is taken, on every return.
func LadderStep(d LadderDeps, slug, trigger, findings string) int {
	if d.Ladder == "" {
		return ladderNothing
	}
	since := d.BuildStarted(slug)
	lock := ladder.LockDir(d.ProjectDir, slug)
	if dirlock.TakePid(d.Store, lock, d.Pid) != nil {
		return d.Busy
	}
	// As bash's rm -rf, a lock that cannot be removed is left for the next taker's dead-pid check.
	defer func() { _ = dirlock.ReleasePid(d.Store, lock) }()
	if !Due(d, slug, since) {
		return ladderNothing
	}
	return d.StepUp(slug, trigger, findings)
}

// Due is step_due <slug> <since>: a step-up of slug is due when its build is still the one that started
// at since (another step-up came first otherwise), its builder's model has a rung above it (none has
// with the ladder empty), and no .step-up marker is there (a step-up that failed after closing the
// builder waits on --resume). As bash's -e, a marker that cannot be looked at counts as none.
func Due(d LadderDeps, slug, since string) bool {
	if d.BuildStarted(slug) != since {
		return false
	}
	if _, ok := ladder.Next(d.BuilderModel(slug), d.Ladder, d.MinModel); !ok {
		return false
	}
	_, err := d.Store.Stat(d.ProjectDir + resumeBriefs + slug + resumeMarker)
	return err != nil
}
