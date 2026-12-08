---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
risk: high
depends_on: []
touches: [internal/boardlock/, cmd/swarm/board_lock.go, bin/ported/_board-lock, bin/lib/board.sh:state_lock, bin/lib/board.sh:open_deps, bin/lib/board.sh:unblock_startable, tests/board_lock_test.sh, docs/port/locks.tsv, docs/reference-lead.md:unblock]
estimate_lines: 280
easy: false
---

# A board lock left by a killed writer no longer blocks every reconcile, and unblock cannot hang for hours

On 2026-12-08 reconcile died after at least 8 merges since 2026-12-07, each with `board state: .swarm/reconcile is locked (.swarm/reconcile.lock is still there after 300s)`. The lock was an empty directory made at 09:08 by a writer that had since died. A 0.39.0 `unblock --startable --backlog` had also run for 18 hours. Every story that waited on a merge stayed blocked until the lead removed the lock by hand. state_lock (bin/lib/board.sh) takes the lock with mkdir and records no owner, and its own comment says a killed writer leaves it.

In Go, a new entry `_board-lock take|release <dir>` (rules in internal/boardlock, the pid check through the store's pid method), which state_lock and its release call:
1. **Holder recorded.** Taking the lock writes the holder's pid and start time into the lock directory, made only where none is.
2. **Stale lock cleared.** A waiter that finds the lock held by a pid that is no longer running, or with no holder file and older than the wait, removes it, logs `board-lock <dir> stale (pid <p>)` to events.tsv, and takes it. A lock whose holder runs is never taken, however old.
3. **Unblock is bounded.** `unblock` and `unblock --startable` stop after a deadline (a module constant, a few minutes), release any lock they hold, and print a `swarm: unblock: stopped after <N>s at <what it was reading>` line on stderr, so a hang names its cause and never holds the board for hours.
4. **An epic is not a stack parent.** unblock_startable's `(stacked on <parents>)` names only open stories in depends_on, never an epic: on 2026-12-08 it printed `startable: ci-gate-switch (stacked on helpers-ci-gate-modes helpers-ci-gate-main)` for days though those epics had no branch, and a conductor held the story by hand each time. An open epic in depends_on still keeps the story blocked, as now.

bash keeps only the calls into the binary; the PR adds the lock take site's row under docs/port/ as AGENTS.md says, and names the port story that carries the rest of state_lock (port-board-writers).

**Done when:**
- A test: a lock directory left by a pid that has exited is cleared and taken by the next state write, with the events.tsv line; a lock held by a running pid still makes the writer wait and die as now.
- A test: an unblock that hits the deadline exits with the stderr line and leaves no lock behind.
- A test: a ready story whose depends_on names an open epic and no open story prints `startable: <slug>` with no `(stacked on ...)`; one naming an open story still prints it.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
- gofmt, go vet, go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
