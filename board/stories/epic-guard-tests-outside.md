---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/board_pr_test.sh:epic ticket and stage gate cases, tests/merge_rules_test.sh:epic ticket and stage gate cases, tests/next_test.sh:draft lead cases, tests/lead_handler_test.sh:draft lead cases, tests/diff_fixtures_epic_guard.sh]
estimate_lines: 220
easy: false
---

# The epic ticket and stage gate checks drive board-pr, merge and next from outside

Tests-only, on the bash. epic_unticketed, stage_gate and draft_lead_why (bin/lib/board.sh:2055-2344) are run by board_pr (bin/lib/lifecycle.sh:167,174), merge (bin/lib/merge.sh:420,427) and waiting_on_user (bin/lib/board.sh:2835). tests/board_pr_test.sh, merge_rules_test.sh, next_test.sh and lead_handler_test.sh check them. Rewrite every part of those files that sources board.sh or merge.sh to reach these rules, so it drives swarm.sh board-pr, merge or next. Add public-command fixtures in tests/diff_fixtures_epic_guard.sh, the same command on both trees: board-pr open on an unticketed epic, a merge of a board PR the stage gate refuses, a reused agreed epic, an HLD ticket with the epics grant at the base only, and next's draft-lead line.

**Done when:**
- No part of the four files sources board.sh or merge.sh for these rules; the PR body lists any part left and why. The four files pass on the bash. `tests/diff_run.sh --base origin/main HEAD` is clean for the new fixtures. The PR body has FAIL lines from a worktree copy with hld_ticket reading the head only, and with stage_gate allowing every stage.
