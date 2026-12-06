---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_release_grant.sh]
estimate_lines: 230
easy: false
---

# The differential run covers the release's grant check under merge = human, the board state among it, on the bash

Needs no story. Tests only, on the bash. New tests/diff_fixtures_release_grant.sh, on diff_fixtures_release_gates.sh's helpers as main has them (it edits none), each fixture the same `swarm.sh merge --release <url>` on both trees under merge = human. release_grant, release_done and release_story (bin/lib/merge.sh:3798-3872): no story merged since the tag; a story under no HLD; under a draft HLD; under an agreed HLD that grants release (passes); grants: unreadable; a story deleted in a merge commit (its first parent only); a story branch's merge of the base, not listed; an epic gone on origin but present at the deleting commit's parent; a done story whose PR gh cannot list; a story that is done only in .swarm/board-state (its file still on origin's board, status active) and merged since the tag under no grant, which is refused, as get_fm reads the state with BOARD naming the view (:3832); the board outside the repo.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash.
- On a worktree copy without .git, each break shows a difference, and the PR quotes the lines: release_story passing a draft HLD; the status read with BOARD left as the real board (the board-state fixture differs); --first-parent dropped; release_done answering merged when gh fails.
- scripts/select-tests.sh --run passes.
