---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_board_writers.sh, tests/speed_list.txt:unblock line, tests/speed_list.txt:reset line, tests/speed_list.txt:dialog line, tests/speed_list.txt:plan_unasked line]
estimate_lines: 280
easy: false
---

# Tests-only: differential fixtures for plan-unasked, reset, dialog and unblock

Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. Tests only. New tests/diff_fixtures_board_writers.sh, each fixture running `swarm.sh <command>` on a fixture board, so the run compares stdout, stderr, exit, .swarm/board-state/ and .swarm/events.tsv. fx_plan_unasked: a later epic, --declined, an active epic refused, a bad slug, two epics. fx_reset: attempts only; escalated (kind: lead) with escalated_from a kind and with NO_KIND_LINE; a held story (held_for) keeps attempts; a second reset refused after an ok reset line; nothing to reset; no reason. fx_dialog: accepted, dismissed, a bad result, no story. fx_unblock: every dep done (ready); an open dep that is ready with an open PR (a gh stub answers `gh pr list`; FX_CALLS names it), so stacked; the same with story/<slug> already there (not stacked); held_by with its worktree and without (held_by and prs dropped); a hand-step dep; nothing blocked. fx_unblock_startable: an epic, --backlog, an epic whose file is gone, a story whose last event is reconcile's reopen. tests/speed_list.txt gains unblock, reset, dialog and plan_unasked lines, one fixture name to a line. reset-port, dialog-port, plan-unasked-port, unblock-switch and state-writer-switch compare these.

**Done when:**
- (1) tests/diff_run.sh --times 3 HEAD HEAD is clean for each fixture. (2) On a worktree copy without .git, the run against the tree with one rule broken goes red: reset keeping attempts on a story that is not held, and unblock readying a story whose open dep has no PR. The PR quotes the lines. (3) The speed job's rows for the four lines are within bounds, and scripts/select-tests.sh --run passes.
