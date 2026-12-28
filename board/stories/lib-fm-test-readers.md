---
kind: code
status: ready
epic: bash-retired
port: true
touches: [tests/epic_layout_test.sh:bin/lib sources, tests/epic_reconcile_test.sh:bin/lib sources, tests/reconcile_combined_test.sh:bin/lib sources, tests/reconcile_pull_test.sh:bin/lib sources, tests/review_test.sh:bin/lib sources, tests/board_state_test.sh:bin/lib sources, tests/review_agent_test.sh:bin/lib sources, tests/escalate_ladder_test.sh:bin/lib sources, scripts/test-map.tsv:rows of the tests changed]
estimate_lines: 160
easy: false
---

# Eight tests read the board without sourcing bin/lib

Tests only, no behaviour change. These eight tests source bin/lib/board.sh (and in three of them build.sh, merge.sh and binary.sh) mostly to read one front matter key with get_fm: tests/epic_layout_test.sh, tests/epic_reconcile_test.sh, tests/reconcile_combined_test.sh, tests/reconcile_pull_test.sh, tests/review_test.sh, tests/board_state_test.sh, tests/review_agent_test.sh, tests/escalate_ladder_test.sh. Read the key through the binary, or through a small reader the tests already share if one exists, and run the other calls (review_agent_test.sh's review_pass, escalate_ladder_test.sh's start_unclear, board_state_test.sh's `bs` functions) through the command or the `_` entry the bash function itself runs. Where a check's subject is a bash function that a bash caller on the base still runs, and no command or `_` entry reaches the same behaviour, leave that one check as it is and list it in the PR with its caller: the port story that deletes the caller moves it.

**Done when:**
- (1) None of the eight sources a file under bin/lib other than binary.sh, but for the checks the PR lists with a live bash caller. (2) Each of the eight passes, with the same number of `ok` lines as on the base, both counts quoted in the PR. (3) On a worktree copy, one check in each changed test goes red when the value it reads is planted wrong; the PR quotes the FAIL lines. (4) shellcheck and scripts/select-tests.sh --run pass.
