---
kind: code
status: ready
epic: bash-retired
port: true
touches: [tests/events_tail_lead_test.sh:bin/lib sources, tests/events_tail_merge_test.sh:bin/lib sources, tests/incidents_test.sh:bin/lib sources, tests/merge_rules_own_release_test.sh:bin/lib sources, tests/report_deadline_test.sh:bin/lib sources, tests/wait_pr_deadline_test.sh:bin/lib sources, tests/review_handoff_gaps_test.sh:bin/lib sources, tests/agent_liveness_test.sh:bin/lib sources, tests/report_snapshot_test.sh:bin/lib sources, tests/state_lock_test.sh:bin/lib sources, scripts/test-map.tsv:rows of the tests changed]
estimate_lines: 280
easy: false
---

# Ten tests call the binary's entries, not bin/lib's functions

Tests only, no behaviour change. These ten tests source bin/lib's .sh files and set up swarm.sh's frame by hand to call one function: tests/events_tail_lead_test.sh, tests/events_tail_merge_test.sh, tests/incidents_test.sh, tests/merge_rules_own_release_test.sh, tests/report_deadline_test.sh, tests/wait_pr_deadline_test.sh, tests/review_handoff_gaps_test.sh, tests/agent_liveness_test.sh, tests/report_snapshot_test.sh, tests/state_lock_test.sh. Most of those functions only run a binary entry (stepped_up_since runs `_stepped-up-since`, conductor_name `_conductor`), so call the command or the entry in swarm.sh's own frame and drop the hand-made one. A check whose rule a Go test already holds goes, with that Go test named in the PR. Where a check's subject is a bash function that a bash caller on the base still runs, and no command or `_` entry reaches the same behaviour, leave that one check as it is and list it in the PR with its caller: the port story that deletes the caller moves it. tests/report_deadline_test.sh passed in 0 s with merge.sh deleted, so its source failing must end the test, or go.

**Done when:**
- (1) None of the ten sources a file under bin/lib other than binary.sh, but for the checks the PR lists with a live bash caller. (2) Each of the ten passes. The PR gives each test's `ok` count here and on the base, and names the Go test that holds each check that went. (3) On a worktree copy, one check in each changed test goes red when the value it reads is planted wrong; the PR quotes the FAIL lines. (4) shellcheck and scripts/select-tests.sh --run pass.
