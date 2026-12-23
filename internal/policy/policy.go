// Package policy is the model and effort each role runs on: the one place the policy lives
// (docs/reference-models.md § Model and effort explains the reasoning). swarm.sh policy <role> prints
// a role's line, and every agent start reads it.
package policy

import (
	"slices"
	"strings"
)

// Settings are the settings a role's line reads, as bin/swarm.sh hands them over, checked at load.
type Settings struct {
	MinModel         string // min_model: a Claude role below it runs on it, at its own effort
	RiskyEffort      string // risky_effort: the effort code-risky builds at
	FallbackReviewer string // fallback_reviewer: the model review-fallback runs on; empty is fallbackModel
}

// role is one row of the table: a role, the program it runs in, its model and its effort.
type role struct {
	name, cli, model, effort string
}

// The roles whose line takes a setting, and review-fallback's model while fallback_reviewer is empty.
const (
	codeRisky      = "code-risky"      // its effort is risky_effort
	reviewFallback = "review-fallback" // its model is fallback_reviewer
	fallbackModel  = "sonnet"
)

// table holds every role, in the order bin/swarm.sh's ROLE_GROUPS lists them: design, planning,
// building, conducting. code-risky's effort and review-fallback's model come from Settings.
var table = []role{
	{"epic", "claude", "fable", "high"},         // co-writes a draft epic with the user, who waits on every turn
	{"epic-review", "claude", "fable", "xhigh"}, // attacks the finished draft before it is agreed
	{"hld", "claude", "fable", "high"},          // co-writes a draft HLD with the user, who waits on every turn
	{"hld-review", "claude", "fable", "xhigh"},  // attacks the finished HLD draft, its grants first, before it is agreed
	{"hld-lead", "claude", "fable", "xhigh"},    // one decomposition decides every epic an HLD becomes
	{"survey", "claude", "sonnet", "high"},      // reads and cites; feeds the lead, so not low
	{"lead", "claude", "opus", "xhigh"},         // one decomposition decides the whole epic
	// The skeptic checks a risk: high story before it is built, and one epic of a /plan-hld plan; the
	// critic checks the rest.
	{"skeptic", "claude", "opus", "high"},
	{"critic", "claude", "opus", "high"},
	{"codex", "codex", "default", "high"}, // a different model family, read-only
	{"code", "claude", "opus", "high"},
	{codeRisky, "claude", "opus", ""},           // Layer 3, teardown, safety or hygiene paths; risky_effort, xhigh by default
	{"code-sonnet", "claude", "sonnet", "high"}, // the sonnet_share sample of code stories, measured against code
	{"docs", "claude", "sonnet", "medium"},      // prose a reviewer reads, often held to a doc test
	{"chore", "claude", "haiku", "medium"},      // mechanical edits with a checkable result
	{"escalate", "claude", "fable", "xhigh"},    // only after a story failed twice, or an unreconcilable epic
	{"conduct", "claude", "opus", "high"},       // dispatches, reviews, merges one epic; a fresh session each time
	{"review", "claude", "opus", "high"},        // one story's PR review, the model the conductor reviewed with
	// codex's review when codex hit its usage or rate limit, was unreachable or timed out; started
	// only with fallback_reviewer set.
	{reviewFallback, "claude", "", "high"},
}

// ladder is the models a building role runs on, low to high, as bin/swarm.sh's LADDER_MODELS. A role
// whose model is one of them below min_model runs on min_model; any other model (codex's, a full
// model name in fallback_reviewer) is left as it is.
var ladder = []string{"haiku", "sonnet", "opus", "fable"}

// Ladder is a copy of the ladder's models, low to high: internal/ladder ranks models by it.
func Ladder() []string {
	return slices.Clone(ladder)
}

// Roles is every role's name, in the table's order.
func Roles() []string {
	names := make([]string, len(table))
	for i, r := range table {
		names[i] = r.name
	}
	return names
}

// UnknownRoleError is the error Line gives for a role the table does not hold.
type UnknownRoleError struct {
	Role string
}

// Error is bin/swarm.sh's die text for it, naming every role.
func (e UnknownRoleError) Error() string {
	return "unknown role '" + e.Role + "' (" + strings.Join(Roles(), " ") + ")"
}

// MinModelError is the error Line gives when min_model is not one of the ladder's models, which
// bin/swarm.sh's load refuses, so only a frame that skipped it gets here.
type MinModelError struct {
	MinModel string
}

// Error names the value and the models it may be.
func (e MinModelError) Error() string {
	return "min_model is '" + e.MinModel + "', not one of " + strings.Join(ladder, " ")
}

// Line is "<cli> <model> <effort>" for the role name: its row of the table, code-risky at
// s.RiskyEffort and review-fallback on s.FallbackReviewer (fallbackModel when empty), then its model
// raised to s.MinModel when it is one of the ladder's models below it.
func Line(name string, s Settings) (string, error) {
	i := slices.IndexFunc(table, func(r role) bool { return r.name == name })
	if i < 0 {
		return "", UnknownRoleError{Role: name}
	}
	floor := slices.Index(ladder, s.MinModel)
	if floor < 0 {
		return "", MinModelError{MinModel: s.MinModel}
	}
	r := table[i]
	switch r.name {
	case codeRisky:
		r.effort = s.RiskyEffort
	case reviewFallback:
		r.model = s.FallbackReviewer
		if r.model == "" {
			r.model = fallbackModel
		}
	}
	if rank := slices.Index(ladder, r.model); rank >= 0 && rank < floor {
		r.model = s.MinModel
	}
	return r.cli + " " + r.model + " " + r.effort, nil
}
