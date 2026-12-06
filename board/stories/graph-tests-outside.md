---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/report_snapshot_test.sh:bs sourced parts]
estimate_lines: 180
easy: false
---

# report_snapshot's graph checks run swarm.sh, not a shell with board.sh sourced

Tests-only, on the bash. tests/report_snapshot_test.sh:83-88 and :183-186 (`bs`) source board.sh to assert fm, board_snapshot and grants through the snapshot. Rewrite each part to run `swarm.sh status --all`, `swarm.sh grants <slug>` or `swarm.sh next` on a fixture board. Keep every state and index contract each part asserts today (the snapshot's states, its index and the counting wrappers' read counts), each as an external scenario; where a contract has no public route, say so in the PR and leave that part as it is. Add the lines blocked_why, open_deps and the costs readers produce as extra assertions. One mutation proof per rewritten check.

**Done when:**
- The rewritten parts do not source bin/lib/board.sh. Every contract the old parts asserted is asserted by a named check, listed in the PR body against the old line it replaces. The file passes on the bash. The PR body has FAIL lines from a worktree copy for each kept contract, and for blocked_why's `by hand: no depends_on` text changed and open_deps counting a done story as open.
