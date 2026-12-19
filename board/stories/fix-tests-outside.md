---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [readers-exit, port-tell]
needs: none; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [tests/retire_fixes_ancestry_test.sh, tests/merge_queue_test.sh:red-main race case, docs/port/tests.tsv:tests/retire_fixes_ancestry_test.sh row, docs/port/tests.tsv:tests/merge_queue_test.sh row]
estimate_lines: 220
easy: false
---

# Tests-only: retire_fixes_ancestry_test.sh and merge_queue_test.sh's red-main race drive swarm.sh from outside

Needs nothing from this epic. Tests only, on the bash (P2 step 1). tests/retire_fixes_ancestry_test.sh sources agents.sh and merge.sh and calls fix_main, red_mains and retire_fixes (:57-83,:85-217); tests/merge_queue_test.sh's cases at :166-238 source merge.sh and calls clear_red_main and red_mains while a stubbed fix_main logs a second red. Rewrite each to drive swarm.sh: a red through `swarm.sh _fix-main <repo> <base> <sha>` (main_red_run, bin/lib/lifecycle.sh:3699) with gh stubs for the base head and CI; which red covers the base through `swarm.sh next`'s fix-main step (main_red, bin/lib/merge.sh:2299); a green through `swarm.sh reconcile` (green_mains, bin/lib/merge.sh:2284) with a gh stub that logs the second red while CI is read. Keep every case's expected value. docs/port/tests.tsv: retire_fixes_ancestry_test.sh's row says it reaches nothing inside; merge_queue_test.sh's row (helpers') drops the red-main reach and keeps the rest.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): both files grew. retire_fixes_ancestry_test.sh now also holds the move of an open story (fix_open), the held and started cases, and hung-git cases that call fix_ancestry itself. merge_queue_test.sh has three cases that source merge.sh, not one: the race, red_mains' main-green lines and fix_main's own lock. All of them go outside, since mainfix-switch and fix-reads-switch turn these functions into Go. A case that cannot be driven through swarm.sh (the lock freed once, and a .swarm/ that cannot be made, are the likely ones) is named in the PR for the lead.

**Done when:**
- (1) No line of tests/retire_fixes_ancestry_test.sh or merge_queue_test.sh:166-238 sources bin/lib or calls fix_main, red_mains, retire_fixes, clear_red_main or fix_lock; every case keeps its expected value and passes on the bash. (2) On a worktree copy without .git, a rewritten check goes red with each of these broken: fix_superseded's ancestry check skipped, clear_red_main's newest-red re-read under the lock dropped (bin/lib/merge.sh:2277), and retire_fixes' `-` path retiring nothing; the PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh passes. shellcheck and make check pass; scripts/select-tests.sh --run passes.
- No line of either file calls fix_open, fix_ancestry or fix_superseded, and on a worktree copy without .git the moved-story check goes red with fix_open's move skipped; the PR quotes the FAIL line.
