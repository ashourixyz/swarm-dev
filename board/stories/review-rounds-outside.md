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

Needs tell-arms' `_review-round` bash arm and red-scan-switch's `_build-started` entry, which this test drives in place of the libraries. Tests only (P2 step 1), before review-rounds-go. lifecycle() (tests/restart_test.sh:105-114) and round_after (:258-263) source agents, board, build, lifecycle and binary and call build_started and review_round. Rewrite both to run `swarm.sh _build-started <slug>` and `swarm.sh _review-round <slug>` through run()'s env (both are read-only commands, so no event line is added: `_build-started` is in READ_ONLY_COMMANDS, bin/swarm.sh:754, and `_review-round` has bin/readonly/_review-round). Keep every expected value, the kept-close checks (:253-263) among them. docs/port/tests.tsv:168's row moves from port-board-writers to port-review-agent (port-board-writers finished without it, #2571) and names no reach left. New tests/diff_fixtures_review_rounds.sh runs `swarm.sh _review-round <slug>` on both trees over events.tsv fixtures, one per rule of review_rounds (bin/lib/build.sh:361-374): fx_review_round_kept (a story start after a kept close), fx_review_round_reset (close, reset and drop lines), fx_review_round_reopened, fx_review_round_tells (ok tells and herdr-sent ones), fx_review_round_stepup, fx_review_round_recheck (a recheck refused with a full round due, counted once) and fx_review_round_tail (a key=value tail).

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): red-scan-switch (#2299) gave lifecycle() binary_run's frame (tests/restart_test.sh:110-112), so build_started already prints its value there. The check the plan would add is on main: :133 holds that both read e1's build and its second round, so :132 cannot pass on two empty values. What is left is the move outside, which takes the bin/lib reach off docs/port/tests.tsv's row.

**Done when:**
- (1) lifecycle() and round_after source no bin/lib file. (2) tests/restart_test.sh passes on the tree as it is. On a worktree copy without .git it goes red with review_rounds' kept rule dropped (the kept close checks) and with build_started printing nothing (the :132-133 checks); the PR quotes the FAIL lines. (3) tests/diff_run.sh --base origin/main HEAD and head against head are clean on every new fixture, and a head tree that counts a recheck twice in one round makes fx_review_round_recheck differ; the PR quotes the diff. (4) docs/port/tests.tsv's row names port-review-agent; tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
