---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [tell-arms, red-scan-switch, readers-exit, port-story]
needs: tell-arms: the `_review-round` bash arm. red-scan-switch: the `_build-started` entry and its marker.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [tests/restart_test.sh:lifecycle harness, tests/restart_test.sh:round_after, tests/diff_fixtures_review_rounds.sh, docs/port/tests.tsv:tests/restart_test.sh row]
estimate_lines: 170
easy: false
---

# tests/restart_test.sh reads build_started and review_round through swarm.sh, and fixtures for the round

Needs tell-arms' `_review-round` bash arm and red-scan-switch's `_build-started` entry, which this test drives in place of the libraries. Tests only (P2 step 1), before review-rounds-go. lifecycle() (tests/restart_test.sh:105-112) and round_after (:256-261) source agents, board, build and lifecycle with no binary_run frame and call build_started and review_round. red-scan-switch makes build_started one binary_run line, so there `$(build_started)` prints nothing and the check at :130 (before equals after) passes on two empty values; review-rounds-go would do the same to review_round. Rewrite both to run `swarm.sh _build-started <slug>` and `swarm.sh _review-round <slug>` through run()'s env (both are read-only commands, so no event line is added). Add a check that lifecycle's build_started value is the one e1's fixture events give, so :130 can fail. Keep every expected value, the kept-close checks (:251-261) among them. docs/port/tests.tsv:141's row moves from port-board-writers to port-review-agent (port-board-writers left it, board/epics/port-board-writers.md:39) and names no reach left. New tests/diff_fixtures_review_rounds.sh runs `swarm.sh _review-round <slug>` on both trees over events.tsv fixtures, one per rule of review_rounds (bin/lib/build.sh:928-941): fx_review_round_kept (a story start after a kept close), fx_review_round_reset (close, reset and drop lines), fx_review_round_reopened, fx_review_round_tells (ok tells and herdr-sent ones), fx_review_round_stepup, fx_review_round_recheck (a recheck refused with a full round due, counted once) and fx_review_round_tail (a key=value tail).

**Done when:**
- (1) lifecycle() and round_after source no bin/lib file. (2) tests/restart_test.sh passes on the tree as it is. On a worktree copy without .git it goes red with review_rounds' kept rule dropped (the kept close checks) and with build_started printing nothing (the :130 check); the PR quotes the FAIL lines. (3) tests/diff_run.sh --base origin/main HEAD and head against head are clean on every new fixture, and a head tree that counts a recheck twice in one round makes fx_review_round_recheck differ; the PR quotes the diff. (4) docs/port/tests.tsv's row names port-review-agent; tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
