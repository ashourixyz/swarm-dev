---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [tidy-panes-binary, start-fixtures, nopy-expect, readers-exit, port-agent-starts]
needs: tidy-panes-binary: tests/diff_fixtures_tidy.sh and its stubs, which this extends; start-fixtures: the herdr and claude stub functions; nopy-expect: FX_EXPECT, which the body fixtures set; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_tidy.sh:worktree and board fixtures, tests/speed_list.txt:tidy worktree line]
estimate_lines: 240
easy: false
---

# Differential fixtures for tidy's worktrees and tidy --board

Needs tidy-panes-binary's tests/diff_fixtures_tidy.sh and its stubs, which this extends, start-fixtures' stub functions and nopy-expect's FX_EXPECT; copy none of them. Tests only, on the bash. In tests/diff_fixtures_tidy.sh: fx_tidy_worktrees (one removable worktree, and one kept for each reason in tidy_worktrees' order: story on the board, locked, a pane open in it, its branch's PR open, uncommitted work, HEAD not on origin); fx_tidy_worktrees_yes (the removed count and the freed size line); fx_tidy_board (a later story unchanged for over TIDY_BOARD_DAYS, an epic off the board, a depends_on gone from history, a built epic) and fx_tidy_board_nogit. Commits carry fixed dates (GIT_COMMITTER_DATE), so both trees see the same ages. Two body fixtures, fx_tidy_worktrees_body and fx_tidy_board_body, run the binary's tidy (--yes, and --board) directly with the frame's variables when bin/ported/tidy is there, and nothing on a tree without it, as fx_pane_clear_body does; each sets FX_EXPECT to a line tidy prints. A speed_list line for tidy_worktrees.

Re-read (2026-12-18, reread-port-close, main 158a6edc): fx_tidy_worktrees gains a kept board/<name> worktree whose branch has no origin ref (`its board PR is not opened yet`, bin/lib/lifecycle.sh:2389-2465). fx_tidy_board gains an epic with a "**Decided by the lead (<day>)**" list (tidy_board_decided, :2551-2586). Done when (2) gains: the board-PR reason dropped, and the decided list's order flipped.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every new fixture, run twice. (2) On a worktree copy without .git, a fixture differs for each break: two of tidy_worktrees' reasons swapped, kb_size's MB step moved, and the 30 days read as 31. The PR quotes the hunks. (3) tests/speed_run.sh finds a fixture for the new speed_list line.
