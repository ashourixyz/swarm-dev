---
kind: code
status: blocked
epic: port-release-gates
port: true
depends_on: [port-board-readers]
needs: the epics this one waits on (port-board-readers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_release_stage.sh, tests/speed_list.txt:stage_next_held line]
estimate_lines: 290
easy: false
---

# The differential run covers the retro gate, the stage rule and the report's board snapshot through next and merge --release, on the bash

Tests only, on the bash; needs no story of this epic. A new tests/diff_fixtures_release_stage.sh, the same command on both trees, built on tests/merge_fixture.sh as diff_fixtures_release_gates.sh is. Retro gate, through next and merge --release: a minor with a done retro; one with none (next's `retro v<x.y.0>` step, merge's refusal); a retro file with neither field (a note); covers: starting after the tag. Stage rule, through next (the cases tests/next_test.sh:1122-1260 checks, as fixtures): `release <S>` with no epic of S left; a patch below a held stage with no staged work merged; held after a staged epic's story was deleted since the tag, and after one kept at status: done; a stage one patch above the tag; a malformed stage, named once; a deleted epic's stage read at its deleting commit's parent; a parent: chain that carries the stage; an epic origin/<base> still has that the checkout deleted. The report's snapshot (report_start's promise that an edit to a board file during a report shows only on the next one, bin/lib/merge.sh:2729-2734): fx_stage_next_mid_edit runs `swarm.sh next` with HERDR_ENV=1 and an FX_HERDR stub whose `herdr agent list` call first rewrites a held epic's stage: line to none and a done story's status: to review, then answers. next reads that list after report_start and before next_step (bin/lib/board.sh:1116-1127), so the bash answers from the snapshot it took before the edit. Add a stage_next_held line to tests/speed_list.txt.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` is clean for every fixture in the new file. On a worktree copy without .git, each break shows a difference, quoted in the PR: retro_done skipping the covers: start check; staged_chain ignoring parent:; release_stage reading a deleted epic's malformed stage as held; board_snap_read failing at once, so release_stage's get_fm reads the edited files (fx_stage_next_mid_edit then differs). tests/next_test.sh and scripts/select-tests.sh --run pass.
