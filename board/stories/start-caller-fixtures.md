---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [start-fixtures, readers-exit]
needs: start-fixtures: tests/diff_fixtures_start.sh's herdr and claude stubs and tests/diff_run.sh's uuid and marker masks.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_start_callers.sh]
estimate_lines: 240
easy: false
---

# Differential fixtures for every bash caller that starts an agent

Uses start-fixtures' FX_HERDR and claude stubs and its masks. Tests-only. Every start-fixtures fixture runs `swarm.sh agent`; none goes through start_agent's other callers, which pass their own arguments. New tests/diff_fixtures_start_callers.sh, the same command on both trees: `swarm.sh story <slug>` (build_story: OUTER_START_RETRY, its env: names, a start that runs nothing and is started again), `swarm.sh review-agent <slug> <PR URL>` (OUTER_START_RETRY, its tee of stderr), `swarm.sh conduct <epic>` (PANE_WORKSPACE, the conductor's workspace), `swarm.sh step-up <slug> <trigger>` (a rung's model, 8th argument), `swarm.sh restart <slug>` with no session to resume (restart_fresh), and the fallback reviewer. Each fixture's stdout, stderr, exit, files written and stub calls are compared.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and head against head are clean on every fixture in tests/diff_fixtures_start_callers.sh. (2) On a worktree copy without .git, a head tree whose build_story drops OUTER_START_RETRY makes the story fixture differ, and one whose start_conductor drops PANE_WORKSPACE makes the conduct fixture differ; the PR quotes both diffs.
