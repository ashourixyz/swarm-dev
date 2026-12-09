---
kind: code
status: ready
depends_on: []
touches: [internal/herdrwait/, bin/lib/agents.sh:wait idle]
estimate_lines: 120
easy: false
---

# swarm.sh wait --idle returns for an agent herdr shows done at an empty prompt

On 2026-12-09 `swarm.sh wait --idle conduct-port-next` ran for over 8 minutes without returning, while `herdr agent list` showed the pane `done` and its screen sat at an empty prompt with no shell running. The lead had to close the conductor without the wait. Find which read keeps wait from calling the agent idle (the session-state read, the background-task count, or the herdr state), and make it return `idle` or `done` for such an agent.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test with a stubbed herdr list showing the agent done, an empty prompt and no background task returns at once with `done` (or `idle`).
- A test with a live background task still waits, as now.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
