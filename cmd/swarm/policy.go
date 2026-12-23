package main

import "github.com/redscaresu/swarm-dev/internal/policy"

// policyUsage is policy's usage line.
const policyUsage = "usage: swarm.sh policy <role>"

// The settings policy reads from the frame.
const (
	policyMinModelKey = "min_model"
	policyRiskyKey    = "risky_effort"
	policyFallbackKey = "fallback_reviewer"
)

func init() {
	// bash's start_agent, step_role and step_up run it too, as `binary_run policy <role>`; outcomes
	// reads policy escalate in-process, and restart (restart.go) its role's line.
	register("policy", entry{needsFrame: true, run: policyCmd})
}

// policyCmd is swarm.sh policy <role>: it prints the role's "<cli> <model> <effort>" line
// (policy.Line, over the frame's min_model, risky_effort and fallback_reviewer) and exits 0. An
// unknown role, or a min_model the frame gives that is not a ladder model, dies with exit 1, the
// first naming every role. No role, an empty one or more than one exits exitUsage. It writes no file
// but the die file; a stdout that fails to take the line exits 1.
func policyCmd(c *call) int {
	if len(c.args) != 1 || c.args[0] == "" {
		return c.die(exitUsage, policyUsage)
	}
	line, err := policy.Line(c.args[0], policy.Settings{
		MinModel:         c.frame.setting(policyMinModelKey),
		RiskyEffort:      c.frame.setting(policyRiskyKey),
		FallbackReviewer: c.frame.setting(policyFallbackKey),
	})
	if err != nil {
		return c.die(1, err.Error())
	}
	if _, err := c.stdout.Write([]byte(line + "\n")); err != nil {
		return c.die(1, "policy: writing the line: "+err.Error())
	}
	return 0
}
