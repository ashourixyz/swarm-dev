---
kind: code
status: blocked
epic: port-reconcile
fix: true
depends_on: [readers-exit, port-tell]
needs: none; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/board.sh:RECONCILE_READ_WAIT, bin/lib/board.sh:repo_nwo, bin/lib/board.sh:pr_batch_read, bin/lib/board.sh:branch_merged, bin/lib/board.sh:pr_state, tests/reconcile_read_bounds_test.sh, scripts/test-map.tsv:tests/reconcile_read_bounds_test.sh row, docs/port/swarm-names.tsv:SWARM_RECONCILE_READ_WAIT row, scripts/allow/stage-3/reconcile-read-bounds.md]
estimate_lines: 120
easy: false
---

# Fix: reconcile's four unbounded gh reads get a deadline, and a read past it counts as unread

Needs nothing from this epic. A behaviour change, so its own fix: true story, small and in bash (AGENTS.md's Go-first rule); reconcile-reads-go and reconcile-build-go port it. pr_batch_read's gh api graphql, pr_state's gh pr view, branch_merged's two gh pr list and repo_nwo's gh repo view (bin/lib/board.sh:1972,2032,2074,2111) run with no bound, so a hung gh hangs every merge. Each runs through within (bin/lib/merge.sh:2549) with SWARM_RECONCILE_READ_WAIT, else RECONCILE_READ_WAIT=60 s, a new constant beside PR_BATCH_MAX, as SWARM_RECONCILE_WAIT is read for the lock. docs/port/swarm-names.tsv gains its row. A read past it fails, and reconcile already treats a failed read as unread: no pull, the `cannot read` line. No fixture's output changes, since none hangs gh, so no allow-list entry; the PR says so (P14).

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): the four reads are still unbounded, so this stays, as a loop exception to the Go-first rule (board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2): a hung gh hangs every merge. Its PR names reconcile-reads-go and reconcile-build-go as the port stories that pick it up. A case that holds reconcile's lock does so with a holder file naming a live pid, as tests/reconcile_pull_test.sh:631 writes one. The allow entry in touches is written only if a fixture differs.

**Done when:**
- (1) New tests/reconcile_read_bounds_test.sh runs `swarm.sh reconcile` with SWARM_RECONCILE_READ_WAIT=1 and a gh stub that hangs, once for each of the four reads, and checks reconcile ends within a few seconds with bash's not-pulling or cannot-read line. (2) Each case goes red on a worktree copy without .git with its within dropped; the PR quotes the FAIL lines. (3) tests/reconcile_pull_test.sh, epic_reconcile_test.sh and tests/port_swarm_names_test.sh pass. shellcheck and make check pass; scripts/select-tests.sh --run passes.
