---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [readers-exit, port-tell]
needs: none; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_merge_after.sh]
estimate_lines: 120
easy: false
---

# Tests-only: differential fixtures for a merge whose reconcile fails

Needs nothing from this epic. Tests only, on the bash. No fx_merge_* fixture makes reconcile fail (tests/diff_fixtures_merge.sh:33-72). New tests/diff_fixtures_merge_after.sh: fx_merge_reconcile_fail (`swarm.sh merge` with .swarm/reconcile.lock held and SWARM_RECONCILE_WAIT=1: the reconcile - event, the caveat in the story note, merge's die) and fx_merge_board_reconcile_fail (the same under --board: ready_tell's own die file, its warning, every running conductor noted). Its own file, so no other story's fixture file conflicts.

**Done when:**
- (1) Each fixture runs clean head against head under tests/diff_run.sh. (2) On a worktree copy without .git, a fixture's run differs with merge_pr's reconcile-failure caveat dropped (bin/lib/merge.sh:1786) and with ready_tell's die file replaced by DIE_FILE (:2234); the PR quotes the diff lines. shellcheck and make check pass; scripts/select-tests.sh --run passes.
