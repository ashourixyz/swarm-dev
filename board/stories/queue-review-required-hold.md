---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/merge/queued.go:queuedWait.onOpen, internal/merge/stop.go:queueQuery, internal/merge/enqueue.go:exit, docs/reference-merging.md:Merge queue]
estimate_lines: 140
easy: false
---

# A queued PR that waits on a required review is held for the user

**Scope:** Fixes [#3297](https://github.com/ashourixyz/swarm-dev/issues/3297).
- Add `reviewDecision` to `queueQuery`. In `onOpen`, a PR with auto-merge on, not in the queue and `REVIEW_REQUIRED` is stopped (auto-merge off) and ends the wait with a new exit, `queuedReview`.
- `enqueue.go`'s `exit` refuses it with `held: <PR URL> (the repo requires an approving review); the user merges it` and `Hold = DirectHoldReview`, as `directCall` does.
- A stop that leaves auto-merge on is the error exit, never the hold.
- Say so in the merge queue section of `docs/reference-merging.md`, one sentence per line.

**Done when:**
- A `queued` test: a read with `autoMergeRequest` set, no queue entry and `reviewDecision: REVIEW_REQUIRED` stops the PR and exits `queuedReview` on the first poll, not at the 3-hour limit. Drop the new case and it fails.
- An `enqueue` test: that exit logs no `merge <target> ok`, prints the `held:` line and leaves `Hold` at `review`.
- A read with `reviewDecision: APPROVED` and `BLOCKED` still waits.
