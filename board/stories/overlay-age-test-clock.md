---
kind: chore
status: ready
depends_on: []
touches: [cmd/swarm/wait_pr_test.go:TestWaitPrCacheThroughOverlay]
estimate_lines: 8
easy: true
---

# The cached read's age test passes on a slow machine

TestWaitPrCacheThroughOverlay wants the second read's age note to be exactly `0\n`. The age is in whole seconds, so on a busy machine the second read falls in a later second and the note says 1 or 2. It failed 3 times in 20 runs at load 38 on 2026-12-30, and on a copy of main too (found while building #3204).

**Scope:**
- In that test only, take the time before the first read and after the second, and accept any whole number of seconds from 0 up to the time that passed, rounded up. Change no code outside the test.

**Done when:**
- The test still fails when the age note is missing, is not a number, or is older than the time that passed. The PR shows the FAIL line for each.
- It passes with a sleep of 2 seconds put between the two reads, where the old test fails.
- `go test -run TestWaitPrCacheThroughOverlay -count=20 ./cmd/swarm` passes.
