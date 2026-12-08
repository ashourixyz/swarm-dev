---
kind: code
status: blocked
epic: v041-fixes-speed
risk: high
port: true
depends_on: [hook-idle-go, ]
needs: hook-idle-go: the _agent-idle entry and its args-then-end output, which the hook runs.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [hooks/agent-state.sh:report path, tests/diff_fixtures_hook_idle.sh, tests/speed_list.txt:hook_idle line, tests/nopy_list.txt:hook_idle line, tests/resume_report_test.sh:SLOWPY case]
estimate_lines: 150
easy: false
---

# agent-state.sh's report path runs the binary, still under sh, and still starts herdr itself

Needs hook-idle-go: the `_agent-idle` entry this runs. hooks/agent-state.sh keeps its gate (SWARM_AGENT, HERDR_PANE_ID and a SWARM_RESUME file) and finds the binary by binary_find's rule written in sh, as hook-state-switch plans it: SWARMDEV_BIN when set, else <root>/swarm, an executable file, the root from $0 by parameter expansion. For working, idle and blocked it runs `_agent-idle` with the hook's stdin and, only when the last line is `end`, starts `"${HERDR_BIN_PATH:-herdr}" pane "$@" < /dev/null > /dev/null 2>&1 &` with the lines before it, as today. On `sh`, or no binary, or no `end`, it falls through to today's sh path, which keeps the /clear move and release. So the report path starts no python3 or sed. hooks/ is protected: the user merges it. risk high: it runs on every Stop of every agent, and a fault leaves every agent's herdr state wrong. hook-state-switch (port-hooks) later replaces this with `_agent-state` for every state. The plan's budget, from this Mac on 2026-12-08 at load average 36 to 42 (survey): agent-state.sh idle took a median 0.32 s over 5 runs and lead-stop.sh's early exit 0.34 s. The Go path must take under half its base's median, measured back to back on this Mac with the load average quoted, so the two hooks together stay under about 0.33 s, and start at most half its base's processes in the speed job's strace count.

**Done when:**
- (1) tests/diff_fixtures_hook_idle.sh has fixtures for a Stop of the pane's own session, a nested session and a cleared session, and tests/diff_run.sh --base <base> is clean on them. (2) tests/speed_list.txt gains hook_idle, and tests/speed_run.sh on the PR shows its process starts at most half the base's. (3) tests/nopy_list.txt gains a hook_idle line naming python3 and sed, and tests/nopy_test.sh passes. (4) tests/resume_report_test.sh passes, its SLOWPY case slowing the binary on the report path. (5) The PR body quotes the wall times on this Mac against the budget. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
