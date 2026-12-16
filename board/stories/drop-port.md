---
kind: code
status: blocked
epic: port-board-writers
risk: high
port: true
depends_on: [finish-port, nopy-expect, readers-exit, port-board-pr]
needs: finish-port: the wiring in cmd/swarm/finish.go and the `_remove-item` entry, which this deletes. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/drop.go, cmd/swarm/drop_test.go, cmd/swarm/remove_item.go, bin/ported/drop, bin/ported/_remove-item, bin/lib/board.sh:drop_story, bin/lib/board.sh:remove_item, bin/swarm.sh:drop dispatch arm, tests/diff_fixtures_drop.sh, tests/nopy_list.txt:drop_body line, tests/speed_list.txt:drop line, docs/port/exit-codes.tsv:drop rows, docs/port/swarm-names.tsv:SWARM_REMOVE_WAIT row, scripts/allow/stage-3/drop-port.md]
estimate_lines: 160
easy: false
---

# drop runs in Go, and bash's remove_item is gone

Needs finish-port's cmd/swarm/finish.go wiring (the board PR, DeleteItem, the bound) and its `_remove-item` entry, which this deletes, and nopy-expect's FX_EXPECT. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. risk high: it deletes board files and branches. Entry drop in cmd/swarm/drop.go, with its marker, wired as finish's is, with boarditem.Drop (its checks, then RemoveItem). Delete drop_story, remove_item, the drop dispatch arm, the `_remove-item` entry and bin/ported/_remove-item. Public fixture fx_drop in tests/diff_fixtures_drop.sh: an escalated story on a board outside the repo and in it (a gh stub; FX_CALLS names its calls), a plain story refused, no reason, a bad slug. Body fixture fx_drop_body, FX_EXPECT `dropped: `. docs/port/exit-codes.tsv's drop and _remove-item rows follow, docs/port/swarm-names.tsv's SWARM_REMOVE_WAIT row names cmd/swarm/drop.go in place of remove_item.go, and tests/speed_list.txt gains a drop line.

From the plan PR's codex pass: it waits on port-board-pr's Go board_pr in its own depends_on, which keeps the order explicit; main's unblock reads the epic's depends_on too (internal/unblockscan/unblockscan.go:195-201), so the line is belt and braces, not the only guard.

**Done when:**
- (1) bin/ has no drop_story or remove_item, and there is no `_remove-item` entry or marker. (2) tests/pr_removes_story_test.sh, escalate_ladder_test.sh, escalated_block_test.sh and writer_bounds_test.sh pass. (3) tests/diff_run.sh --base origin/main HEAD is clean for fx_drop, fx_drop_body and fx_state_drop. tests/nopy_list.txt has `drop_body python3 awk sed perl basename rm mktemp`, and tests/nopy_test.sh passes. (4) On a worktree copy without .git, fx_drop goes red with a plain story allowed; the PR quotes it. The speed job's drop row is within bounds; go test ./... and scripts/select-tests.sh --run pass.
- It keeps red-main-story-repo's drop of an unstarted fix-main story (issue 2036): that story's tests/events_test.sh drop cases pass unchanged.
