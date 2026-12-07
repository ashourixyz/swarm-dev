---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [readers-exit, port-tell]
needs: none; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_reconcile.sh, tests/speed_list.txt:reconcile_merged line]
estimate_lines: 280
easy: false
---

# Tests-only: differential fixtures for reconcile

Needs nothing from this epic. Tests only, on the bash. New tests/diff_fixtures_reconcile.sh, each running `swarm.sh reconcile` on a fixture project with gh and herdr stubs and an upstream, so the run compares output, exit, the board and its state, the worktrees and events.tsv: fx_reconcile_merged (a story in review whose PRs merged, finished and deleted; one left on the board by its PR, marked done; an epic), fx_reconcile_closed (a closed PR back to ready, its build cleared with no builder, kept with one open), fx_reconcile_found (a ready story whose branch's PR merged, found: and finished), fx_reconcile_unread (gh fails: cannot read, not pulling), fx_reconcile_kept (a merged build with uncommitted work: kept:), fx_reconcile_gone (a pulled commit took a story off the board: drop_gone_state's merged: line and state drop), fx_reconcile_batch (one repo with three PRs: one graphql call; one repo with one PR: gh pr view; gh exiting non-zero with a partial answer, one alias null: the resolved PRs kept, the null one read alone, as pr_batch_read does, bin/lib/board.sh:3725), fx_reconcile_lock (SWARM_RECONCILE_WAIT=1 with .swarm/reconcile.lock held: the die line). tests/speed_list.txt gains reconcile_merged.

**Done when:**
- (1) Each fixture runs clean head against head under tests/diff_run.sh. (2) On a worktree copy without .git, a fixture's run differs with each of these broken: kept_build's uncommitted check, the pull held after an unread PR, pr_batch's single-PR repo skip, pr_batch_read's partial answer dropped on a non-zero gh, and gone_merged's merged answer; the PR quotes the diff lines. shellcheck and make check pass; scripts/select-tests.sh --run passes.
