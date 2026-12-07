---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/agents.sh:close pane]
---

# swarm.sh close treats a pane herdr no longer has as closed

From the v0.39.0 run (2026-12-07). After the user merged https://github.com/ashourixyz/swarm-dev/pull/1435 by hand, `swarm.sh close codex-web-search` kept refusing: herdr answers `pane_not_found` for its recorded pane w89:p3S, yet close says "it is still open, and its tab record keeps it", so `.swarm/state/codex-web-search` stays.

When herdr reports the recorded pane not found, close counts the pane as closed and goes on (clears the state, logs the close). A pane herdr still lists stays a refusal, as today. It lands in Go where close is ported (port-close); until then the fix stays small in bash and says so.

**Done when:**
- A close whose recorded pane herdr reports not found clears the agent's state file and logs the close, in a test with a herdr stub.
- A close whose pane herdr still lists is refused as before, in the same test.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
