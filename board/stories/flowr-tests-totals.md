---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [helpers-shared, helpers-flow-queues]
needs: Nothing unmerged beyond what main has; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [tests/flow_totals_test.sh:flow, tests/flow_totals_test.sh:ROWS, tests/flow_totals_test.sh:row helper, tests/flow_totals_test.sh:LIB, U and M lines, tests/flow_totals_test.sh:header]
estimate_lines: 200
easy: false
---

# Tests-only: flow_totals_test.sh drives swarm.sh flow, so epic_totals can move to Go

Nothing unmerged. Tests only. tests/flow_totals_test.sh's flow() (:33-35) runs flow_report.py with SWARM_ROWS by hand. It runs `swarm.sh flow --since <day> [--epic <slug>]` with SWARM_FLOW_SECTIONS=epic_totals over a fixture project, and its nine rows (:23-32) come from what outcomes reads: a builder line per row in agents.tsv, each story's epic on its story file, session logs written by hand whose token counts list prices make 1.50, 0.50 and the rest (h's build has none, so it is not in the logs), and a gh stub answering outcomes' calls with each PR's state, createdAt, mergedAt and commits, so start_to_pr_min, pr_to_merge_min and main_merges are the test's numbers. d's PR is one gh cannot read. It rewrites only the header comment (:2-8), the LIB, U and M lines (:17-19), row() (:20-22), ROWS (:23-32) and flow() (:33-35); the checks below them stay as they are. Every expected value and check name stays; the header says how the rows are made. No fixture copies a real session log.

**Done when:**
- (1) tests/flow_totals_test.sh passes on the bash as it is, every expected value unchanged. (2) On a worktree copy without .git it goes red when flow_epic_totals.py counts a retried PR's pr_to_merge_min on each build, when it counts an open PR in main_merged_share, and when h's builder line is left out of agents.tsv (its not-in-the-logs note then goes). The PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
