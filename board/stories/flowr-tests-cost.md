---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [helpers-shared, helpers-flow-queues]
needs: Nothing unmerged beyond what main has; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [tests/cost_test.sh:rungs, tests/cost_test.sh:rows]
estimate_lines: 220
easy: false
---

# Tests-only: cost_test.sh's per-rung checks drive swarm.sh flow, so cost can move to Go

Nothing unmerged. Tests only. tests/cost_test.sh's rungs() (:188-191) runs flow_report.py with SWARM_ROWS by hand. It runs `swarm.sh flow --since 2026-09-15 [--until <day>]` with SWARM_FLOW_SECTIONS=cost over the fixture project G, TZ=UTC. The rows at :177-186 come from what outcomes reads: a builder line per rung for s-a to s-i, the close lines that give closes and close_cause step-up:<trigger>, escalate builds for attempt 2, session logs whose first time is a row's started, and a gh stub answering outcomes' calls with each PR's state and whether the story merged; s-i's calls fail, so its story_merged is empty. Every expected value and check name stays (:193-213); the comment above rungs says how the rows are made. The file's other checks already run swarm.sh. No fixture copies a real session log.

**Done when:**
- (1) tests/cost_test.sh passes on the bash as it is, every expected value unchanged. (2) On a worktree copy without .git it goes red when flow_cost.py reads a build with a later attempt as merged, when it takes a hold after the next attempt started as this one's, and when s-a's close line is left out (its row then shows no step-up close). The PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
