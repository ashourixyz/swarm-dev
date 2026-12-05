---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_graph.sh, tests/speed_list.txt:status_board and next_board lines]
estimate_lines: 160
easy: true
---

# Populated-board fixtures for status and next, on the bash, for the graph ports' parity and speed

Tests-only, on the bash. The speed rows for next and status today run on empty boards (tests/diff_fixtures_cmds.sh:18), so a port that adds one binary start per story would pass them. New tests/diff_fixtures_graph.sh: `swarm.sh status --all` and `swarm.sh next` on a board with at least 20 stories across 4 epics. It has blocked stories (depends_on open, a hand step `operator:x`, a `#` comment in depends_on, a CR line ending), a split epic with an open child, an epic with only after-lead stories, parent loops, and costs holds (money, none, unknown, unreadable, a stacked money hold). Speed lines `status_board` and `next_board` name fixtures fx_status_board and fx_next_board.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` is clean for the new fixtures, on the bash. tests/speed_list.txt's two new lines name their fixtures, and the speed job passes. The PR body shows from a worktree copy that fx_status_board's output changes when blocked_why's `by hand` text changes.
