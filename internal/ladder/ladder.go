package ladder

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/policy"
)

// Rank is bin/swarm.sh's model_rank: how many of the ladder's models (internal/policy's Ladder, the one
// Go copy of LADDER_MODELS) come before model, and false for a model the ladder lacks.
func Rank(model string) (int, bool) {
	r := slices.Index(policy.Ladder(), model)
	return r, r >= 0
}

// Next is bash's ladder_next, once in bin/lib/lifecycle.sh, which the step-up runs in process: the first model of escalate (escalate_ladder, models separated by commas)
// ranked above model and not below minModel, which policy starts no role under. It is false when
// none is, or model is not one of the ladder's. A minModel off the ladder sets no floor, as bash's
// empty rank compared as 0.
func Next(model, escalate, minModel string) (string, bool) {
	rank, ok := Rank(model)
	if !ok {
		return "", false
	}
	floor, _ := Rank(minModel)
	for m := range strings.SplitSeq(escalate, ",") {
		if r, ok := Rank(m); ok && r > rank && r >= floor {
			return m, true
		}
	}
	return "", false
}

// LockDir is the step lock of slug under the project dir, .swarm/locks/step-up-<slug>, which a
// step-up and a restart of the story take (bash's step_lock): the one path every Go taker uses.
func LockDir(project, slug string) string {
	return filepath.Join(project, ".swarm", "locks", "step-up-"+slug)
}
