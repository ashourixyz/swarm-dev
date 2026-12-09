---
kind: code
status: ready
depends_on: []
touches: [internal/merge/requeue.go, internal/merge/requeue_test.go, bin/lib/merge.sh:dequeue requeue call]
estimate_lines: 150
easy: false
---

# swarm.sh merge requeues once when a queue run fails only on a test the PR does not touch

In the v0.41.0 window, flaky tests dropped PRs from the merge queue at least 9 times (diff_run 'two copies compare clean', TestCIGateQueueMain, upgrade_detached_test.sh). Each time `swarm.sh merge` exited on `dequeued (failed_checks)`, and four PRs then sat unrequeued for 1 to 9 hours (https://github.com/ashourixyz/swarm-dev/pull/1566, https://github.com/ashourixyz/swarm-dev/pull/1461, https://github.com/ashourixyz/swarm-dev/pull/1633, https://github.com/ashourixyz/swarm-dev/pull/1639). In Go: when a dequeue's only red checks are test jobs whose failing files the PR's diff does not touch, and the same files passed on the PR's own head, merge requeues the same head once and logs `merge <slug> requeued (flake: <files>)`. A second failure, or a failing file the PR touches, stops as now.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Touches (lead, 2026-12-09):** narrowed to the new files this story adds, so it builds beside the other stories in the same package. Put the new rules in those files; edit a shared file only for the one call that wires them in.

**Done when:**
- A test where the queue run fails on a file the PR does not touch requeues once and merges on the second run, with the events line.
- A second failure on the same file stops with today's refusal; a failure on a file the PR touches never requeues.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
