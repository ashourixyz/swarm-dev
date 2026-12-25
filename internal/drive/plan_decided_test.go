package drive

import "testing"

// If a ready lead story whose every **You:** step is decided kept its owner's-decision need, the lead
// would wait on the user after they answered; if one with a step undecided lost it, the user's stop
// would be skipped.
func TestPlanLeadDecided(t *testing.T) {
	decided := "decided: 2 (user, 2026-12-18): go"
	_, needs := Plan(Inputs{Lead: []LeadItem{
		{Slug: "asked", Status: "ready", Decided: decided},
		{Slug: "open", Status: "ready"},
	}})
	sameLines(t, "needs", needs, []string{
		"lead: asked is a ready kind: lead story, the lead's to run, " + decided,
		"lead: open is a ready kind: lead story, an owner's decision",
	})
}
