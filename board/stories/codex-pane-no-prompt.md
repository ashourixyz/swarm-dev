---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/agents.sh:codex pane start, tests/codex_test.sh:pane start]
estimate_lines: 60
easy: true
---

# A codex agent started in a pane never stops on an approval prompt

https://github.com/ashourixyz/swarm-dev/issues/1388 (comment of 2026-12-07): on 0.39.0 with codex-cli 0.169.0, a planning swarm's `codex` reviewer stopped twice on an approval prompt for `git fetch`, and `swarm.sh wait` reported it `blocked` until the user closed it. https://github.com/ashourixyz/swarm-dev/pull/1379 gave `CODEX_SAFE_ARGS` (bin/swarm.sh:1293) to `codex exec review` only. The pane codex that `swarm.sh agent ... codex <brief>` starts (bin/lib/agents.sh:797) gets the sandbox and trust overrides but no approval policy, so its first command that needs the network asks.

Start the pane codex with the same settings: `approval_policy="never"` and `web_search="disabled"` from `CODEX_SAFE_ARGS`, keeping its own `-s` sandbox (read-only, or workspace-write on its output folder) rather than CODEX_SAFE_ARGS' read-only sandbox mode. A command that needs approval then fails inside the sandbox and the reviewer carries on.

This is a small fix to bash not yet ported; start-agent-go (port-agent-starts) carries it into Go, and the PR says so.

**Done when:**
- tests/codex_test.sh's pane-start case, with a herdr stub that logs its arguments, shows `approval_policy="never"` and `web_search="disabled"` on the pane codex's start line, with its `-s` sandbox kept, for both the read-only and the output-folder starts.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
