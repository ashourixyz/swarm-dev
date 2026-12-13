---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_run.sh:FX_TIMEOUT, tests/diff_fixtures_hooks.sh:FX_TIMEOUT per fixture, tests/diff_run_hooks_test.sh:FX_TIMEOUT cases]
estimate_lines: 90
easy: true
---

# A hook fixture fails when its hook runs past hooks.json's timeout

Needs nothing from this epic or another. Tests only. The epic's Done when (5) asks that each hook ends inside its timeout on CI's fixture, but tests/diff_run.sh has one --timeout for every command (default 300 s, :15,:184), and port-guard's plan adds no per-fixture bound (.swarm/port-guard/lead.v1.json). Add FX_TIMEOUT, a fixture's own limit in whole seconds, under --timeout: past it the run is red as `TIMEOUT <fixture>`, as --timeout is. Its header line goes in the FX_ list (:37-46) as its own line. tests/diff_fixtures_hooks.sh's agent-state and reminder fixtures set it to 30 and its lead-stop fixtures to 60, hooks.json's timeouts. Its merge-guard fixtures, which hooks.json gives no timeout, set none. tests/diff_run_hooks_test.sh gains two cases: a fixture whose command sleeps past its FX_TIMEOUT is TIMEOUT, and one within it passes.

Keep the flakes fix in diff_run_test.sh: its clean case runs a fixed set of fixtures, not every one (https://github.com/ashourixyz/swarm-dev/pull/1944).

**Done when:**
- (1) tests/diff_run_hooks_test.sh passes with the new cases, and tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_hooks.sh. (2) On a worktree copy without .git, with FX_TIMEOUT ignored, the over-time case goes red; the PR quotes the FAIL line. (3) tests/diff_run_test.sh and scripts/select-tests.sh --run pass.
