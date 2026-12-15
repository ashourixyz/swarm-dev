---
kind: code
status: ready
fix: true
epic: reliability
touches: [internal/next/ready.go:started, internal/next/ready_test.go]
estimate_lines: 60
---

# Count a worktree that cannot be read as a started build, not as none

A deferred `security-fails-open` finding on PR #2134. `one_off_started` (internal/next/ready.go `started`, :281-288) returns false on any `Stat` error of the story's worktree, so a worktree it cannot read (a permission error, an I/O error) reads as "no build". BoardReady and the conductors then treat the one-off as unstarted and can start a second build over the first. Fail closed: only a "not exist" error means not started. Any other Stat error counts as started, and is noted (`r.note`) with the path and the error, so the lead sees why.

**Done when:**
- A ready_test.go case with a store whose Stat of the worktree returns a permission error: started is true and the error is noted. Falsified by reverting: started is false.
- A missing worktree is still not started, and a directory still is.
