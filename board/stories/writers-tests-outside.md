---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [graph-tests-outside, readers-exit]
needs: graph-tests-outside: tests/report_snapshot_test.sh's bs harnesses, which it edits first.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/intervene_test.sh:kinds and causes reads, tests/next_agents_test.sh:conduct set_fm failure case, tests/board_state_test.sh:bs harness, tests/board_state_test.sh:s3 failed write case, tests/report_snapshot_test.sh:bs harnesses]
estimate_lines: 160
easy: false
---

# Tests-only: intervene_test.sh and the board-state failure cases reach the writers from outside

Needs tests/report_snapshot_test.sh's bs harnesses as graph-tests-outside leaves them. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. Tests only, against the bash; no file under bin/ changes. (1) tests/intervene_test.sh reads INTERVENE_KINDS and INTERVENE_CAUSES out of bin/swarm.sh with sed (:35, :37). Take both from intervene's own die texts, which list them (bin/swarm.sh:798-800). last_line (:40) is not this story's: the story that clears events_outcome's test importers before readers-exit rewrites it (contradictions). (2) Inventory every PATH stub in tests/ that breaks or slows a board-state write. Two are known: tests/board_state_test.sh:60-67 (a mv wrapper with mv.fail and mv.slow) and tests/next_agents_test.sh:457-460 (a mv that fails on board-state). The PR lists each stub found, the cases that use it, and what replaces each. A stub found beyond the two joins touches before the PR opens. (3) Replace the failure cases with a fault both writers fail on: the item's state folder made unwritable (chmod a-w). board_state_test.sh:119 (review s3 fails, no state file) and next_agents_test.sh:457-460 (conduct's set_fm fails by itself where errexit is off, bin/lib/build.sh:2607) use it, and keep their names and expected values. The mv wrapper's other cases (:155 and :160, one write for several keys; :164, two writers overlapping) cannot be made from outside: they stay, and state-writer-switch deletes them with their Go replacements named. (4) Every test that sources bin/lib/*.sh or tests/merge_fixture.sh and reaches set_fm, set_status, state_set or state_write gets binary_run's frame, as lib-tests-frame did (source bin/lib/binary.sh; set die, DIE_FILE, DIE_LEVEL, CONFIG_KEYS and BOARD). Two call a writer directly: board_state_test.sh:165-166 (bs set_fm) and report_snapshot_test.sh's bs harnesses. close_test.sh:203, incidents_test.sh:62, lead_queue_wait_test.sh:440 and merge_queue_test.sh:209 stub the function, so they need nothing. The PR lists every test that sources bin/lib with the writer it reaches, or none.

**Done when:**
- (1) tests/intervene_test.sh has no sed or grep over bin/swarm.sh and passes on the bash. (2) No case in tests/ stubs mv for a board-state path except board_state_test.sh's :155, :160 and :164, and the PR's inventory names each stub and case. board_state_test.sh and next_agents_test.sh pass. (3) On a worktree copy without .git, FAIL lines: intervene_test.sh with one cause removed from INTERVENE_CAUSES, and with a third kind added; next_agents_test.sh's conduct case with set_fm ending `|| true`; board_state_test.sh's s3 case with state_set's write check returning 0 in place of its die. The PR quotes them. (4) scripts/select-tests.sh --run passes.
