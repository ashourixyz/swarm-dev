---
kind: code
status: blocked
epic: port-board-writers
risk: high
port: true
depends_on: [finish-drop-go, state-drop-port, writer-bounds, nopy-expect, readers-exit, port-board-pr]
needs: finish-drop-go: internal/boarditem. state-drop-port: frontmatter.DeleteItem. writer-bounds: remove_item and unstart as it bounds them, REMOVE_WAIT and the SWARM_REMOVE_WAIT row. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/finish.go, cmd/swarm/finish_test.go, cmd/swarm/remove_item.go, bin/ported/finish, bin/ported/_remove-item, bin/lib/board.sh:finish_item, bin/lib/board.sh:hld_unfinished, bin/lib/board.sh:unstart, bin/lib/board.sh:remove_item, bin/swarm.sh:finish dispatch arm, tests/diff_fixtures_finish.sh, tests/nopy_list.txt:finish_body line, tests/speed_list.txt:finish line, docs/port/exit-codes.tsv:finish rows, docs/port/swarm-names.tsv:SWARM_REMOVE_WAIT row, bin/lib/board.sh:REMOVE_WAIT, scripts/test-map.tsv:internal/boarditem row]
estimate_lines: 250
easy: false
---

# finish runs in Go, and bash's remove_item runs the binary for drop

Needs finish-drop-go's internal/boarditem, state-drop-port's DeleteItem, writer-bounds' bounded remove_item and unstart and SWARM_REMOVE_WAIT, and nopy-expect's FX_EXPECT. Uses port-board-pr's Go board_pr start and open (contradictions: port-board-pr has no stories yet). Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. risk high: it deletes board files, worktrees and branches, on origin too. Entry finish in cmd/swarm/finish.go, with its marker. It wires boarditem's DeleteItem to state-drop-port's, the board PR to port-board-pr's Go, and the git bound to SWARM_REMOVE_WAIT, else 60 s. No bash arm is added. drop_story still calls remove_item, so bash's remove_item becomes `binary_run _remove-item <verb> <slug> <file> [<reason>] || exit 1` (P3), an entry with its marker that drop-port deletes. Delete finish_item, hld_unfinished, unstart, REMOVE_WAIT and the finish dispatch arm; remove_item, their last other caller, now runs the Go. docs/port/swarm-names.tsv's SWARM_REMOVE_WAIT row names cmd/swarm/finish.go and remove_item.go in place of bin/lib/board.sh. Public fixture fx_finish in tests/diff_fixtures_finish.sh: a board outside the repo (story, epic, finished HLD, each refusal); a board in the repo with a local bare origin and a gh stub answering the board PR's calls (FX_CALLS names them); a second run pushing to the same PR; an HLD refused on origin's base. Body fixture fx_finish_body runs a board outside the repo without the frame, FX_EXPECT `deleted: `. docs/port/exit-codes.tsv's finish rows name the Go, and tests/speed_list.txt gains a finish line.

From the plan PR's codex pass: it waits on port-board-pr's Go board_pr in its own depends_on, since unblock reads only a story's own dependencies, not its epic's.

**Done when:**
- (1) bin/ has no finish_item, hld_unfinished or unstart, and remove_item is one binary_run line. (2) tests/board_pr_kinds_test.sh, pr_removes_story_test.sh, epic_finish_test.sh, escalate_ladder_test.sh and writer_bounds_test.sh pass. (3) tests/diff_run.sh --base origin/main HEAD is clean for fx_finish, fx_finish_body and fx_state_drop (drop through `_remove-item`). tests/nopy_list.txt has `finish_body python3 awk sed perl basename rm mktemp`, every program the deleted bash started on that path, and tests/nopy_test.sh passes. (4) On a worktree copy without .git, fx_finish goes red with the HLD read from the worktree in place of origin's base; the PR quotes it. The speed job's finish row is within bounds; go test ./... and scripts/select-tests.sh --run pass.
