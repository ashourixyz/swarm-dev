package ladder

// TopRung is bash's top_rung (bin/lib/lifecycle.sh): with escalate (escalate_ladder) set, model, the
// build's, is one of the ladder's models (Rank) with no rung of escalate above it (Next, under
// minModel), as a Fable build is on a ladder that tops out lower (sonnet,opus), so no step-up is left.
// It is false with escalate empty, and for a model the ladder lacks.
func TopRung(model, escalate, minModel string) bool {
	if escalate == "" {
		return false
	}
	if _, ok := Rank(model); !ok {
		return false
	}
	_, ok := Next(model, escalate, minModel)
	return !ok
}
