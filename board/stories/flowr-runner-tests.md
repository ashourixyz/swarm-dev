---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [flowr-runner-go, flowq-section-input, flowq-tests-outside, gh-limit-handover, helpers-shared, helpers-flow-queues]
needs: flowr-runner-go (the Go runner and its _flow-sections entry); flowq-section-input and flowq-tests-outside (the section input and the outside-driven flow tests); gh-limit-handover (TestFlowGHLimit and SWARM_GH_STATE); helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [tests/flow_sections_test.sh, tests/diff_fixtures_flow.sh:fx_flow_sections, cmd/swarm/section_test.go:TestFlowGHLimit]
estimate_lines: 220
easy: false
---

# flow's section tests drive the Go runner's entry, ahead of the switch

Tests-only, ahead of flowr-runner-switch, from that story's review. Moves TestFlowGHLimit (gh-limit-handover) onto the _flow-sections entry. Swaps every .py drop-in section in tests/flow_sections_test.sh and the fx_flow_sections fixture for fixture-section markers, which also passes on the Python runner. For each check the switch's review lists: the gh state checks move to a Go test of the runner; the .py-comparison and no-binary checks are deleted, each with its reason in the PR body. The cross-section gh limit keeps SWARM_GH_STATE: the mutation 'a section ignores SWARM_GH_STATE' goes red.


From the plan's codex review: One mechanism carries the gh limit across sections: SWARM_GH_STATE. Each section builds its own report.GH and loads the spent limit from that file; no report.GH is shared across the run. The mutation that proves it is 'a section ignores SWARM_GH_STATE'. This replaces any wording here about one report.GH serving the run or about separate GH instances.

**Done when:**
- tests/flow_sections_test.sh and fx_flow_sections use no .py drop-in section, and pass on both the Python runner and the Go runner.
- TestFlowGHLimit runs through the _flow-sections entry and goes red when a section ignores SWARM_GH_STATE (shown on a worktree copy without .git).
- Each deleted check is named in the PR body with its reason.
