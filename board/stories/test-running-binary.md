---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [panes-runner-methods, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared. panes-runner-methods: AgentRunner.Processes. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach test_running, through agent_stalled.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/testrun/testrun.go, internal/testrun/testrun_test.go, cmd/swarm/test_running.go, bin/ported/_test-running, bin/lib/agents.sh:test_running, bin/lib/lifecycle.sh:stuck_test_run, bin/lib/agents.sh:test_running header paragraph, bin/lib/lifecycle.sh:stuck_test_run comment, bin/lib/panes.py:TEST_RUN, bin/lib/panes.py:test_running, docs/port/sites.tsv:test_running row, docs/port/sites.tsv:stuck_test_run row, tests/diff_fixtures_test_running.sh, tests/speed_list.txt:test_running line, bin/swarm.sh:_test-running in READ_ONLY_COMMANDS, tests/events_test.sh:_test-running in RO_EXPECTED, tests/nopy_list.txt:fx_test_running_body line]
estimate_lines: 210
easy: false
---

# test_running and stuck_test_run run the binary over ps

Needs AgentRunner.Processes from panes-runner-methods. New rules package internal/testrun: TEST_RUN and test_running (panes.py:514-519,524-548). A process under the pane's shell (herdr's shell_pid, from the process info bash passes in) whose command runs a test suite; a parent cycle or a missing parent ends the walk. Entry _test-running <process-info JSON> in cmd/swarm/test_running.go reads ps through Processes with its 10 s bound and exits 0 or 1. agents.sh's test_running and lifecycle.sh's stuck_test_run run it in place of python3, and both keep their herdr process-info reads. TEST_RUN_STALLS stays in panes.py for bg_running (bg-running-binary). Delete TEST_RUN and test_running from panes.py, and both sites' sites.tsv rows. TEST_RUN_STALLS sits between the two: on a git conflict with bg-running-binary, keep both deletions. Fix the comments that name panes.py's test_running: its paragraph of agents.sh's panes.py header (:59-64), test_running's doc (agents.sh:1452) and stuck_test_run's (lifecycle.sh:3737). Marker bin/ported/_test-running. _test-running writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). The tests that source bin/lib alone and reach test_running have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) Unit tests: `make test`, `gmake check`, `bash scripts/test.sh` and `scripts/test.sh` under the pane's shell are runs; `grep scripts/test.sh` and a run under another shell are not; a parent cycle ends the walk. (2) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_test_running.sh that run `swarm.sh wait <agent> --stall` and one `wait --lead 0` poll, with stub herdr process info and a stub ps: a test run under the pane, one under another pane, no shell_pid. (3) The fixtures go red on a worktree copy without.git with the Go's walk stopping one parent short. (4) tests/nopy_list.txt gains fx_test_running_body with python3: it runs `swarm.sh _test-running` on process info for a pane whose shell runs make test under a stub ps, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_test-running, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
