---
kind: code
status: ready
fix: true
risk: high
touches: [bin/lib/lifecycle.sh:upgrade, bin/lib/lifecycle.sh:UPGRADE_WAIT_MS, docs/reference-lead.md:upgrade, tests/upgrade_test.sh]
estimate_lines: 200
easy: false
---

# `swarm.sh upgrade` stops at its time limit, and a stop signal ends all of it

On 2026-12-04 the 0.33.0 upgrade (started 21:30 UTC) was still running at 2 hours 16 minutes, past its 2-hour limit (UPGRADE_WAIT_MS, bin/lib/lifecycle.sh:5426), with `herdr agent start` timing out on agent after agent. A TERM to its pid did not stop it: it ran as a chain of subshells (22600, 23031, 22094), and the signal reached only the top one. The lead had to KILL each by pid. Only one upgrade runs per project, so the stuck one blocked the 0.34.0 upgrade.

The upgrade ends at UPGRADE_WAIT_MS measured from its start, however long a single herdr call or round takes: a call that would run past the deadline is not started, and one in flight is bounded by what is left. It runs its work in one process group, and a TERM or INT to its pid stops the whole group, removes .swarm/upgrade.pid and writes a last log line saying it was stopped and which agents it had not moved. On reaching the limit it writes the same line with "time limit".

**Done when:**
- With a herdr stub whose agent start hangs, an upgrade with SWARM_UPGRADE_WAIT_MS set short ends within that limit plus a small grace, logs "time limit" and the agents not moved, and removes its pid file.
- A TERM to the upgrade's pid while a stubbed herdr call hangs ends every process of the upgrade within a few seconds, logs "stopped", and removes the pid file.
- A second `swarm.sh upgrade` after either case starts at once instead of saying one already runs.
- Each case is in tests/upgrade_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
