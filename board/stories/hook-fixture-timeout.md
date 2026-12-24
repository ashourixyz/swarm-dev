---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_run.sh:FX_TIMEOUT, tests/diff_fixtures_hooks.sh:FX_TIMEOUT per fixture, tests/diff_fixtures_hook_stop.sh:FX_TIMEOUT per fixture, tests/diff_fixtures_hook_idle.sh:FX_TIMEOUT per fixture, tests/diff_run_hooks_test.sh:FX_TIMEOUT cases]
estimate_lines: 90
easy: true
---

# A hook fixture fails when its hook runs past hooks.json's timeout

Needs nothing from this epic or another. Tests only. The epic's Done when (5) asks that each hook ends inside its timeout on CI's fixture, but tests/diff_run.sh has one --timeout for every command (default 300 s, :16, TIMEOUT=300 at :225, watched by watch_group at :609-616), and port-guard's stories add no per-fixture bound (board/stories/pg-*.md). Add FX_TIMEOUT, a fixture's own limit in whole seconds, under --timeout: past it the run is red as `TIMEOUT <fixture>`, as --timeout is. Its header line goes in the FX_ list (:47-60) as its own line, and build's declare -p of the FX_ settings (:605) carries it. tests/diff_fixtures_hooks.sh's agent-state and reminder fixtures set it to 30 and its lead-stop fixtures to 60, hooks.json's timeouts. Its merge-guard fixtures, which hooks.json gives no timeout, set none. tests/diff_run_hooks_test.sh gains two cases: a fixture whose command sleeps past its FX_TIMEOUT is TIMEOUT, and one within it passes.

Re-read (2026-12-24, reread-port-hooks, main dba9f730f): two hook fixture files merged since the plan, tests/diff_fixtures_hook_stop.sh (lead-stop-switch, #1601: six fixtures through stop_lead, :24-60) and tests/diff_fixtures_hook_idle.sh (hook-idle-switch, #1586: five through idle_agent, :19-32). They are hook fixtures too, so stop_lead sets FX_TIMEOUT to 60 and idle_agent to 30, as hooks.json gives lead-stop.sh and agent-state.sh.

Keep the flakes fix in diff_run_test.sh: its clean case runs a fixed set of fixtures, not every one (https://github.com/ashourixyz/swarm-dev/pull/1944).

**Done when:**
- (1) tests/diff_run_hooks_test.sh passes with the new cases, and tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_hooks.sh, tests/diff_fixtures_hook_stop.sh and tests/diff_fixtures_hook_idle.sh. (2) On a worktree copy without .git, with FX_TIMEOUT ignored, the over-time case goes red; the PR quotes the FAIL line. (3) tests/diff_run_test.sh and scripts/select-tests.sh --run pass.
