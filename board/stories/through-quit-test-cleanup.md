---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/adapter/gh/through_test.go]
estimate_lines: 15
easy: true
---

# The QUIT test waits for its stub gh before its temp folder goes

**Scope:**

`TestThroughWithNoSignalLeft` (internal/adapter/gh/through_test.go) failed the merge queue run of the v0.52.1 release: https://github.com/ashourixyz/swarm-dev/actions/runs/52890173901. No assertion failed, only the cleanup: `TempDir RemoveAll cleanup: unlinkat ...: directory not empty`. It cost the release a queue run.

- Likely cause, from reading the code, not proven: QUIT ends the child test process, and the stub gh outlives it. The watcher then sends the stub TERM, and the stub writes `got TERM` to its log in the temp folder while the test is deleting that folder. Prove it first, for example by making the stub's write slower in a copy.
- Fix it in the test: once the child has ended, wait, with a bound, for the stub's `got TERM` line, as `TestThroughKilledCallerEndsGh` already does. Share that wait between the two tests. A plain sleep, or a cleanup that ignores the error, does not count. Change no product code. If the cause is in the product, stop and tell the lead.
- `TestThroughKilledCallerEndsGh` is safe only if the stub writes nothing in the folder after that line. Check that this holds for both tests' stub modes (`run` and `trap`).

**Done when:**
- The PR shows the failure made to happen on the base, with the stub slowed, and the same run passing with the fix.
- `go test -run 'TestThrough' -count=20 -timeout 10m ./internal/adapter/gh` passes, and the PR gives its time beside the base's.
- The diff changes only `through_test.go`.
