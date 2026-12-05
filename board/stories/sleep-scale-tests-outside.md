---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/sleep_scale_test.sh:sourced sections]
estimate_lines: 160
easy: false
---

# sleep_scale_test's sourced sections drive swarm.sh from outside, one scenario per contract

Tests-only, on the bash, apart from the graph. tests/sleep_scale_test.sh:43-50, :75 and :94-99 source agents.sh and board.sh. They check start_agent's retries, deliver_prompt's waits, the sleep floors and that `board stories` ignores SIGPIPE. list-readers-switch forwards slug_list and fm_list, which `board stories` reaches, so a sourced shell with no frame breaks. Rewrite each section to drive swarm.sh from outside, with an equivalent external scenario per contract. Name each contract and its scenario in the PR. One mutation per contract.

**Done when:**
- tests/sleep_scale_test.sh sources neither bin/lib/agents.sh nor bin/lib/board.sh. It passes on the bash. The PR body lists the four contracts with the check that now covers each, and a FAIL line from a worktree copy for each: start_agent's retry count cut to one, deliver_prompt's wait skipped, a sleep floor dropped, and `board stories` made to die on SIGPIPE.
