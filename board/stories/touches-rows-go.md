---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [list-file-no-clash]
needs: list-file-no-clash (ready, no epic): touchesrows' list-file rule, and it edits touches_rows.py first.
touches: [internal/touchesrows/rows.go, internal/touchesrows/rows_test.go, cmd/swarm/touches_rows.go, bin/ported/_touches-rows, bin/lib/build.sh:touches_rows, bin/lib/touches_rows.py:main mode, docs/port/copies.tsv:build.sh touches_rows row, docs/port/copies.tsv:board_state_test row, tests/board_state_test.sh:touches_rows check, tests/diff_fixtures_touches_rows.sh, tests/nopy_list.txt:touches_rows_body line]
estimate_lines: 220
easy: false
---

# touches_rows.py's main mode is Go

No deps in this epic. Uses list-file-no-clash's list-file rule in internal/touchesrows (it edits touches_rows.py first), and Front, Entries, Overlap and Deps on main. Written to move unchanged into a stage-2 epic: readers-exit's Done when wants no .py left under bin/lib (board/epics/readers-exit.md:13), and this mode is the last one left once port-next ports idle_now's --idle mode (contradictions, user). internal/touchesrows/rows.go: Rows, the main mode (touches_rows.py:209-217): each story of another epic whose touches overlap, with its parents, its children and its own epic left out, status read state-first (held for held_by:). Entry `_touches-rows <slug>`; bash touches_rows (bin/lib/build.sh:2073-2075) becomes one binary_run line for touches_overlap. Delete the main mode and docs/port/copies.tsv:113. tests/board_state_test.sh:181 runs the Python main mode: it runs `swarm.sh _touches-rows` instead, and copies.tsv:114 goes. If no other mode is left in touches_rows.py, delete the file, record internal/touchesrows' two Python comparison tests' cases as Go testdata, and do P8's list edits; the PR says which held.

From the plan PR's codex pass: it must land before readers-exit's exit gate (no .py file under bin/lib), so it waits on none of this epic's stage-3 blockers; only on its own dependencies.

**Done when:**
- (1) touches_rows is one binary_run line and touches_rows.py has no main mode. (2) Go tests from the bash's recorded rows, not a run of the Python: a parent, a child, the same epic, held, review, a list-file clash. On a worktree copy without .git they go red with a child not left out and with held_by: ignored; quoted. (3) tests/epic_overlap_test.sh, stacked_test.sh, board_state_test.sh and concurrency_check_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean on fx_touches_rows_body, which runs the binary directly with the fixture's frame. (4) tests/nopy_list.txt has `touches_rows_body python3`; tests/nopy_test.sh, port_copies_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
