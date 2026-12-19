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

Needs nothing from this epic. Tests only, on the bash. No fx_merge_* fixture makes reconcile fail (tests/diff_fixtures_merge.sh:33-86). New tests/diff_fixtures_merge_after.sh: fx_merge_reconcile_fail (`swarm.sh merge` with .swarm/reconcile.lock held and SWARM_RECONCILE_WAIT=1: the reconcile - event, the caveat in the story note, merge's die) and fx_merge_board_reconcile_fail (the same under --board: ready_tell's own die file, its warning, every running conductor noted). Its own file, so no other story's fixture file conflicts.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): merge_landed (bin/lib/merge.sh:1542-1565), merge's path for a PR merged elsewhere while it waited, has its own reconcile failure and caveat, so the file gains fx_merge_elsewhere_reconcile_fail. Each fixture that holds .swarm/reconcile.lock writes a holder file naming a live pid, as tests/reconcile_pull_test.sh:631 writes one: a lock with no holder file is broken once it is older than the wait, and reconcile would not fail.

**Done when:**
- (1) Each fixture runs clean head against head under tests/diff_run.sh. (2) On a worktree copy without .git, a fixture's run differs with merge_pr's reconcile-failure caveat dropped (bin/lib/merge.sh:1520) and with ready_tell's die file replaced by DIE_FILE (:1798); the PR quotes the diff lines. shellcheck and make check pass; scripts/select-tests.sh --run passes.
- fx_merge_elsewhere_reconcile_fail runs clean head against head, and its run differs on a worktree copy without .git with merge_landed's caveat dropped (bin/lib/merge.sh:1559); the PR quotes the diff lines.
