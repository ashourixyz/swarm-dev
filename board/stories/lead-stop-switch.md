---
kind: code
status: blocked
epic: v041-fixes-speed
risk: high
port: true
depends_on: [lead-stop-go, ]
needs: lead-stop-go: the `_lead-stop` entry, which the hook runs in place of its own decision.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [hooks/lead-stop.sh:the decision, tests/diff_fixtures_hook_stop.sh, tests/speed_list.txt:hook_stop line, tests/nopy_list.txt:hook_stop line]
estimate_lines: 150
easy: false
---

# lead-stop.sh hands its whole decision to the binary's `_lead-stop`

Needs lead-stop-go: the `_lead-stop` entry this runs. hooks/lead-stop.sh keeps its gate (lead-session.sh's sourcing and the project lookup) and finds the binary by binary_find's rule written in sh, as hook-idle-switch finds it. It then runs `_lead-stop` with the hook's stdin and passes its stdout and exit on. With no binary it allows the stop, as on any error today. name(), live(), board_newer, fresh_step, keep_step, not_started, backlog_stopped, plan_drafted, started() and the python3 block go from the hook. lead-session.sh stays sh until hook-stop-switch (port-hooks), which builds on this one. hooks/ is protected: the user merges it. risk high: a fault blocks or frees every lead stop. The plan's budget, from this Mac on 2026-12-08 at load average 36 to 42 (survey): agent-state.sh idle took a median 0.32 s over 5 runs and lead-stop.sh's early exit 0.34 s. The Go path must take under half its base's median, measured back to back on this Mac with the load average quoted, so the two hooks together stay under about 0.33 s, and start at most half its base's processes in the speed job's strace count.

**Done when:**
- (1) tests/lead_stop_test.sh passes unchanged in what it asserts, including the cold-cache, cached, blocked, already-started and board-changed cases. (2) tests/diff_fixtures_hook_stop.sh has fixtures for a cold cache, a kept step that has started (allowed), one that has not (blocked), a story written after the kept step (read again), and stop_hook_active (allowed), and tests/diff_run.sh --base <base> is clean on them. (3) tests/speed_list.txt gains hook_stop, and tests/speed_run.sh on the PR shows its process starts at most half the base's, cold and cached. (4) tests/nopy_list.txt gains a hook_stop line naming python3, perl, mktemp and date, and tests/nopy_test.sh passes. (5) The PR body quotes the wall times on this Mac against the budget. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
