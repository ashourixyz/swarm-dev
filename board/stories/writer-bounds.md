---
kind: code
status: blocked
epic: port-board-writers
fix: true
depends_on: [handover-switch, readers-exit]
needs: handover-switch: bin/lib/handover.sh's handover_report, which it edits and this bounds.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/board.sh:open_pr, bin/lib/board.sh:build_exists, bin/lib/board.sh:remove_item, bin/lib/board.sh:unstart, bin/lib/board.sh:UNBLOCK_WAIT, bin/lib/board.sh:REMOVE_WAIT, bin/lib/handover.sh:handover_report, tests/writer_bounds_test.sh, docs/port/swarm-names.tsv:SWARM_UNBLOCK_WAIT row, docs/port/swarm-names.tsv:SWARM_REMOVE_WAIT row, docs/port/swarm-names.tsv:SWARM_HANDOVER_WAIT row, scripts/test-map.tsv:writer_bounds row]
estimate_lines: 200
easy: false
---

# Fix: the writers' gh, herdr and git calls get a time bound, in bash, before the Go ports keep it

Needs bin/lib/handover.sh's handover_report as handover-switch leaves it, which this edits. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. fix: true, a behaviour change on purpose: today these calls can hang for ever. The Go ports must bound every call: iface.Repo.Run refuses a Bound that is not positive (internal/iface/iface.go:50-63), and internal/layers fails a gh or herdr start with no deadline. So the bounds land here, in the bash, and each port then keeps them, with no difference to explain. Each call runs under `within` (bin/lib/merge.sh:2747): open_pr's git remote get-url and gh pr list (bin/lib/board.sh:2981); build_exists' git show-ref (:2960); remove_item's git cat-file, ls-tree, show and rm (:3095); unstart's git worktree remove, branch -D, ls-remote and push --delete (:3135); and handover_report's git calls and herdr agent list (bin/lib/handover.sh; its gh pr list already has `within 60`). One constant per family, no magic numbers, each 60 s as handover's gh pr list already has, and each overridable so a test need not wait 60 s: UNBLOCK_WAIT beside open_pr (SWARM_UNBLOCK_WAIT; open_pr and build_exists), REMOVE_WAIT beside remove_item (SWARM_REMOVE_WAIT; remove_item and unstart), and HANDOVER_WAIT in bin/lib/handover.sh (SWARM_HANDOVER_WAIT). So each family's bash use goes with one later story. docs/port/swarm-names.tsv gains the three rows at their sorted places, and the doc that lists the other SWARM_*_WAIT names gets them (the PR names it). A call killed by its bound fails as the call failing does today: the same text, the same exit. unstart stays best effort: a bound that fires there is ignored, as its failures are. New tests/writer_bounds_test.sh runs unblock, finish (a board in the repo, a local bare origin), drop and handover with a stub git, gh or herdr that sleeps for ever on one call, and the family's override at 1. within starts perl per call, so the speed job's rows say whether unblock and finish slow down; the PR quotes them.

**Done when:**
- (1) Each call listed above runs under within with its family's constant; the PR lists them by function. (2) tests/writer_bounds_test.sh passes: each command ends within 10 s with its existing failure text and exit for the hung call. (3) On a worktree copy without .git, it goes red with within dropped from open_pr's gh pr list, and from remove_item's cat-file; the PR quotes them. (4) tests/backlog_test.sh, stacked_test.sh, pr_removes_story_test.sh, epic_finish_test.sh, handover_test.sh and port_swarm_names_test.sh pass, and the speed job's rows are within bounds. scripts/select-tests.sh --run passes.
