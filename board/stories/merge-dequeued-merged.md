---
kind: code
status: ready
fix: true
touches: [internal/merge/queued.go:onOpen, internal/merge/queued_test.go:removal reason merged]
estimate_lines: 80
---

# merge reads a queue removal whose reason is merged as a merge, not a dequeue

Found in the v0.46.0 retro. On 2026-12-13, `swarm.sh merge --head bd18741 https://github.com/ashourixyz/swarm-dev/pull/2012` printed `swarm: merge: dequeued (merged): no red check on the merge group's commit 3d04fe0` and exited 1. The PR had merged: GitHub showed it MERGED, and main's head was its merge commit 3d04fe0. Because merge stopped there, it never waited for CI on main and never ran reconcile, so the lead did both by hand.

The cause is in internal/merge/queued.go's onOpen. When a poll reads the PR as still open (GitHub's state lags the queue) with a REMOVED_FROM_MERGE_QUEUE_EVENT since the enqueue, onOpen takes the `len(gone) > 0 && !inQueue` case and returns queuedOut with dequeued's line, whatever the removal's reason. A removal whose reason is `merged` (any case) is the queue landing the PR, not dropping it.

Change: in onOpen, when the last removal since the enqueue has the reason merged, keep polling (set w.last to say the queue merged it and the PR does not read MERGED yet) instead of returning queuedOut, so the next poll's merged case ends it as a merge. Bound it as the `w.seen` case is bounded: after readTries polls that still read it open, return queuedOut as now, so a lasting lag cannot hang the run.

The code is in Go already. Any bash or Python this change touches moves to Go in the same PR.

**Done when:**
- (1) A Go test where a poll reads the PR open with a removal whose reason is `MERGED`, then the next poll reads it MERGED at the checked head, gets the merged result, not queuedOut. A second test with the reason `merged` gives the same.
- (2) A test where the PR still reads open readTries polls after such a removal gets queuedOut, as today.
- (3) A removal with any other reason (failed_checks, MERGE_CONFLICT) still returns queuedOut on the first poll, as today.
- (4) Break the new case (treat every removal as a dequeue again) and test (1) goes red; the PR quotes each `--- FAIL:` line.
- (5) scripts/select-tests.sh --run, go test ./... and the diff-run job pass.
