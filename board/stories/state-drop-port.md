---
kind: code
status: blocked
epic: port-board-writers
risk: high
port: true
depends_on: [nopy-expect, readers-exit]
needs: nopy-expect: FX_EXPECT, which tests/nopy_test.sh checks.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/frontmatter/drop.go, internal/frontmatter/drop_test.go, cmd/swarm/state_drop.go, cmd/swarm/state_drop_test.go, bin/ported/_state-drop, bin/lib/board.sh:state_drop, bin/lib/board.sh:delete_item, tests/diff_fixtures_state_drop.sh, tests/nopy_list.txt:state_drop_body line, scripts/test-map.tsv:state-drop row, scripts/allow/stage-3/state-drop-port.md]
estimate_lines: 200
easy: false
---

# state_drop and delete_item run the binary's _state-drop, so dropping board state has one copy

Needs nopy-expect's FX_EXPECT for the body fixture. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. risk high: delete_item removes board files, and reconcile (bin/lib/board.sh:2381, :2385 in reconcile_board, :2447 in drop_gone_state) and fix_main's retire_fixes (bin/lib/merge.sh:2640, called from clear_red_main at :2839, under fix_main's lock) keep calling it. merge.sh does not change. internal/frontmatter gains drop.go: Drop(item) is state_drop (:213): the state file and its lock removed, and a story's .swarm/escalated/<slug> block, each missing one ignored as rm -f does. It uses Store.Remove and Store.RemoveDir, on main. DeleteItem(item) is delete_item (:3053): Drop, then the item file removed, then `deleted: <file>`. EscalatedFile(slug) holds the .swarm/escalated/<slug> path, so reset-port reuses it. Entry `_state-drop [--item] <file>` in cmd/swarm/state_drop.go (--item is delete_item), with its marker. It stays out of READ_ONLY_COMMANDS: run by hand it deletes. In bin/lib/board.sh, state_drop and delete_item each become board_snap_written and `binary_run _state-drop ... || exit 1`, so a failed drop stops the shell in any context, as die does. delete_item stays for its callers: reconcile, retire_fixes and remove_item, until drop-port. No test that sources bin/lib reaches either: merge_queue_test.sh:209 stubs delete_item, and the PR checks again. New tests/diff_fixtures_state_drop.sh: public fixture fx_state_drop runs `swarm.sh drop` of an escalated story on a board outside the repo, and `swarm.sh reconcile` with an item file gone (drop_gone_state); the run compares .swarm/board-state/, .swarm/escalated/ and the output. Body fixture fx_state_drop_body runs the body without the frame: on a tree with bin/ported/_state-drop, the binary's entry with the frame's fields set as binary_run sets them; on the tree before, bin/lib/board.sh sourced with lib-tests-frame's frame. It prints the item folder's listing after the drop, and FX_EXPECT names its line `gone: <slug>`. scripts/test-map.tsv gains a state-drop row.

**Done when:**
- (1) In bin/lib/board.sh, state_drop and delete_item are board_snap_written and one binary_run line each; neither starts rm. (2) tests/diff_run.sh --base origin/main HEAD is clean for fx_state_drop and fx_state_drop_body. tests/nopy_list.txt has `state_drop_body python3 awk sed perl rm`, and tests/nopy_test.sh passes. (3) tests/reconcile_pull_test.sh, merge_queue_test.sh, escalated_block_test.sh and the tests that run fix_main's retire (the PR names them) pass. (4) On a worktree copy without .git, fx_state_drop goes red with Drop keeping the lock, and with the escalated block kept; the PR quotes them. go test ./... and scripts/select-tests.sh --run pass.
- It keeps finishsafe's done status (issue 2035, https://github.com/ashourixyz/swarm-dev/pull/2109): a test on a board outside a git repo moves a merged story to stories/done/ and reads `status: done` in the moved file through swarm.sh.
