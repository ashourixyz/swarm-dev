---
kind: code
status: ready
depends_on: [upgrade-detached-flake-2]
touches: [bin/lib/lifecycle.sh:upgrade_reread, bin/lib/lifecycle.sh:upgrade_skip_closed, bin/lib/agents.sh:claude_agents]
estimate_lines: 120
easy: false
---

# swarm.sh upgrade prints who it will move before its slow reads, and bounds them

On 2026-12-09 two real `swarm.sh upgrade` runs to 0.41.0 on a loaded machine never printed their `will move:` line: run 1 logged `swarm: the binary has no command '_session-state'` 16 times in 14 minutes, run 2 logged nothing after its start line in 16 minutes, and neither moved an agent. The 0.40.0 upgrade on 2026-12-08 ended at its 2-hour limit with every agent left. Everything before `will move:` runs in the first upgrade_reread (bin/lib/lifecycle.sh, about line 6560 on origin/main at 2026-12-09): `herdr agent list` with no timeout (about 6644), upgrade_skip_closed (about 6727), whose `claude agents --json` read (bin/lib/agents.sh, about 886) has no timeout and whose loop starts several processes for each agent, and upgrade_whats_new. A read-only investigation found run 1's errors are per-agent passes of that loop, about 50 s each.

Bound each of those reads with a deadline, print `will move:` from herdr's list before the closed check, and make the per-agent closed check one pass over the listing in place of several processes per agent. Run 1's `_session-state` error came from a run started by the lead's pre-restart 0.40.0 session; say in the PR whether the upgrade should refuse to run under a binary older than its own bash.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test with a stubbed herdr list and a `claude agents` stub that hangs prints `will move:` within a few seconds and ends the read at its deadline with a line naming it.
- A test with N agents shows the closed check's process starts do not grow by several per agent (the count, before and after).
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
- scripts/select-tests.sh --run passes.
