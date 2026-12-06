---
kind: code
status: blocked
epic: port-board-pr
risk: high
fix: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/lifecycle.sh:PULL_WAIT and PULL_LOCAL_WAIT, bin/lib/lifecycle.sh:keys_only, bin/lib/lifecycle.sh:key_moves, bin/lib/lifecycle.sh:keys_meet_base, bin/lib/lifecycle.sh:keys_to_state, bin/lib/lifecycle.sh:blob_of, bin/lib/lifecycle.sh:put_back, bin/lib/lifecycle.sh:pull_board_repo, tests/pull_bounds_test.sh, docs/port/swarm-names.tsv:SWARM_PULL_WAIT row, docs/port/swarm-names.tsv:SWARM_PULL_LOCAL_WAIT row, docs/reference-merging.md:reconcile pull paragraph, scripts/test-map.tsv:tests/pull_bounds_test.sh row]
estimate_lines: 150
easy: false
---

# Fix: reconcile's pull gets a time bound on each git call, in bash, before the Go keeps it

Needs no story. fix: true, a behaviour change on purpose: today a hung git call hangs reconcile's pull for ever, and the Go must bound every git call (iface.Repo.Run refuses a Bound that is not positive). Each git call in pull_board_repo and its helpers (keys_only, key_moves, keys_meet_base, keys_to_state, blob_of, put_back; bin/lib/lifecycle.sh:289-469) runs under within (bin/lib/merge.sh:2749), with one of two constants. PULL_WAIT=60 (SWARM_PULL_WAIT) is for the fetch, the one call that reaches origin. PULL_LOCAL_WAIT=600 (SWARM_PULL_LOCAL_WAIT) is for every local git call (show, hash-object, cat-file, checkout, merge-base, log, diff, status, rev-parse, ls-files and merge --ff-only): a kill mid-write can leave index.lock and a half-updated main checkout. A call killed at its bound fails as that call failing does today: the same PULL_WHY and incident, and on a refused merge every change put back. docs/reference-merging.md's reconcile pull paragraph gains one line naming the two waits. docs/port/swarm-names.tsv gains the two rows at their sorted places. No fixture's output changes, since none hangs, so no allow-list entry; the PR says so (P14), and names pull-switch as the story that ports this bash.

**Done when:**
- (1) Each git call in those functions runs under within with its constant; the PR lists them by function and constant. (2) New tests/pull_bounds_test.sh, each wait set to 1 and each hung stub starting a sleeping child: a git that hangs on fetch, and reconcile ends within 10 s with the pull's 'cannot fetch' line; a git that hangs on merge --ff-only (PULL_LOCAL_WAIT=1), and reconcile ends within 10 s with the refused-pull line and every file and state put back. In each case no process of the hung call's group is left. (3) On a worktree copy without .git, each case goes red with its within dropped; the PR quotes the FAIL lines. (4) tests/reconcile_pull_test.sh, incidents_test.sh, doc_check_test.sh and port_swarm_names_test.sh pass; shellcheck, make check and scripts/select-tests.sh --run pass.
