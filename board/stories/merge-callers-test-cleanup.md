---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/moved_merge_callers_test.go, cmd/swarm/moved_merge_gates_test.go]
estimate_lines: 30
easy: true
---

# A merge test waits for the step it starts before its temp folder goes

**Scope:**

`TestMovedMergeCallersPane/a_review_agent's_pane` (cmd/swarm/moved_merge_callers_test.go, from #3246) failed one merge queue run: https://github.com/ashourixyz/swarm-dev/actions/runs/52848066184. No assertion failed, only the cleanup: `TempDir RemoveAll cleanup: unlinkat ...: directory not empty`. Each repeat costs a queue run for every PR behind it.

- Likely cause, not proven: in that case the merge goes through and starts the detached step that closes the review agent's pane, and that step still writes in the temp folder when the test ends. "a review agent's pane, merge = human" takes the same path. Prove it first, for example by making the step slower in a copy.
- Fix it in the test's own setup: wait for that step to end, with a bound, before the test returns. A plain sleep, or a cleanup that ignores the error, does not count. Change no product code. If the cause is in the product, stop and tell the lead.
- If another test in cmd/swarm starts the same step through the same helper, the fix goes in the helper so it covers both.

**Done when:**
- The PR shows the failure made to happen on the base, with the step slowed, and the same run passing with the fix.
- `go test -run TestMovedMergeCallersPane -count=20 -timeout 10m ./cmd/swarm` passes, and the PR gives its time beside the base's.
- The diff changes only `_test.go` files.
