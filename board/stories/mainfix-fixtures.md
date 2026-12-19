---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [readers-exit, port-tell]
needs: none; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_fix_main.sh, tests/speed_list.txt:fix_main_run line]
estimate_lines: 240
easy: false
---

# Tests-only: differential fixtures for wait --lead's _fix-main run and a red main cleared by reconcile

Needs nothing from this epic. Tests only, on the bash. tests/diff_fixtures_merge.sh's fx_merge_red_main (:64) already covers merge's fix_main. New tests/diff_fixtures_fix_main.sh, each running swarm.sh with gh stubs, comparing output, exit, the fix-main story file byte for byte, .git/info/exclude and events.tsv: fx_fix_main_run (`_fix-main . main <sha>`: stale when the head moved, green now, pending now, red only on checks the base does not require, a required check absent, a required check still running, then red: the story written with its fence, cause and FAIL lines; a second run for the same red writes nothing), fx_fix_main_retire (two reds, the newer descending from the older: the older's unstarted fix retired), fx_fix_main_green (`swarm.sh reconcile` with the base's head green: main-green and the fix retired). fx_merge_flaky (a story merge whose base CI passed on a rerun: the flaky: line and the flake event naming the story's target) and fx_merge_board_flaky (the same under --board, the target the PR URL), both in tests/diff_fixtures_fix_main.sh, as main_notes reads the target from merge_pr's MERGE_TARGET (bin/lib/merge.sh:1199,1909). tests/speed_list.txt gains fix_main_run.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): a second red on a repo whose commits the clone cannot read now moves the open story into the new one (fix_open, bin/lib/merge.sh:2145), so the file gains fx_fix_main_move: two such reds, the first's story carried into the second's and retired.

**Done when:**
- (1) Each fixture runs clean head against head under tests/diff_run.sh. (2) On a worktree copy without .git, a fixture's run differs with each of these broken: the fence growing past a run of backticks in a log line, the `not required:` exit, fix_superseded's retire clear_red_main's main-green line, and main_notes' flake event with its target dropped; the PR quotes the diff lines. shellcheck and make check pass; scripts/select-tests.sh --run passes.
- fx_fix_main_move runs clean head against head, and its run differs on a worktree copy without .git with the move skipped; the PR quotes the diff lines.
