---
kind: code
status: ready
fix: true
touches: [internal/startretry/retry.go, bin/lib/agents.sh:start retry, tests/agent_start_retry_test.sh]
estimate_lines: 150
easy: false
---

# Agent and review-agent starts retry with a short back-off before they fail

Under load, `swarm.sh review-agent` and `story` fail with a pane not found, an agent_not_found or an environment the pane did not take, and the next try works (issue https://github.com/ashourixyz/swarm-dev/issues/688). The lead runs them again by hand. Filed for v0.39.0 on 2026-12-06, at the user's request.

Retry those three failures up to twice with a short back-off inside the start, then fail as today. Reuse port-agent-starts' start retry rules where they have landed.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- A stand-in herdr that fails twice with agent_not_found then succeeds starts the agent; one that fails three times fails with today's message. This is in tests/agent_start_retry_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
