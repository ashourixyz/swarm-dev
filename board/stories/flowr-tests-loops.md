---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [helpers-shared, helpers-flow-queues]
needs: Nothing unmerged beyond what main has; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [tests/flow_review_loops_test.sh:loops, tests/flow_review_loops_test.sh:decline-only run, tests/flow_review_loops_test.sh:verdict run, tests/flow_review_loops_test.sh:gloops, tests/flow_review_loops_test.sh:header]
estimate_lines: 220
easy: false
---

# Tests-only: flow_review_loops_test.sh drives swarm.sh flow, so review_loops can move to Go

Nothing unmerged: swarm.sh flow, outcomes and SWARM_FLOW_SECTIONS are on main. Tests only (P2's first step). tests/flow_review_loops_test.sh runs bin/lib/flow_report.py by hand four times (loops :154-157, the decline-only run :253, the verdict run :310, gloops :345), and this epic deletes it. Each runs `swarm.sh flow` with SWARM_FLOW_SECTIONS=review_loops over its fixture project, with --since, --until and --epic for loops' arguments, the project's config setting escalate_ladder (flow_sections hands it over as SWARM_LADDER), and a gh stub first on PATH. flow builds the rows itself from agents.tsv (bin/lib/reports.sh:504) and overwrites SWARM_ROWS. So the rows the test writes by hand (rows :148-152, drows :251-252) come from agents.tsv builder lines and a stub that answers outcomes' `pr list --head story/<slug>` with each build's PR and state, as review_yield_test.sh's stub does; any other call fails as gh does with no network. The verdict and deferred runs, which pass no rows, get their builders' rows with no PR. Every expected value and check name stays; the header comment says how the rows are made.

**Done when:**
- (1) tests/flow_review_loops_test.sh passes on the bash as it is, every expected value unchanged. (2) On a worktree copy without .git it goes red when flow_review_loops.py lets a review after a decline-only line close a new round, when it gives a finding to the first build on its PR rather than the one whose rounds hold it, and when the gh stub answers no PR (s-held's PR then comes from no row). The PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
