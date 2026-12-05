---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [helpers-shared, helpers-flow-queues]
needs: Nothing unmerged beyond what main has; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [tests/model_fit_test.sh:section, tests/model_fit_test.sh:row sets, tests/model_fit_test.sh:header]
estimate_lines: 300
easy: false
---

# Tests-only: model_fit_test.sh's section checks drive swarm.sh flow, so model_fit can move to Go

Nothing unmerged. Tests only. tests/model_fit_test.sh's section() (:60-63) runs flow_report.py with SWARM_ROWS and SWARM_STORIES by hand, over seven row sets (ROWS :41, CLOSED, UNKNOWN, HIGH, NEAR and the edits at :147-148) and two story sets (STORIES :50, SPLIT). section() runs `swarm.sh flow` with SWARM_FLOW_SECTIONS=model_fit over a fixture project per row set: board story files with kind, risk, estimate_lines and touches (flow_sections reads them with story_text), a builder line per row in agents.tsv with its model and effort, session logs written by hand whose list prices give each cost_usd and subagent_cost_usd, the findings that give findings_fixed, and a gh stub answering outcomes' calls with each PR's state and merged_at and the merged PRs whose fix texts give the rework column. fixes() (:116-120) imports report.rework_of, which helpers-shared's row (docs/port/tests.tsv:107) owns and this epic does not delete: it stays. Every expected value and check name stays; the header says how the rows are made. No fixture copies a real session log.

**Done when:**
- (1) tests/model_fit_test.sh passes on the bash as it is, every expected value unchanged. (2) On a worktree copy without .git it goes red when flow_model_fit.py counts a story under its last build's model, when it prints a cell's measures under MIN_STORIES stories, and when s1's subagent session is left out (its subagent row then goes). The PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
