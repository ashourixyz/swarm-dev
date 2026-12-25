---
kind: code
status: ready
depends_on: []
touches: ["cmd/swarm/upgrade.go:live", "cmd/swarm/upgrade_test.go:a stopped start's left line", "tests/upgrade_detached_test.sh:the TERM while a restart is under way case"]
estimate_lines: 80
easy: true
fix: true
---

# upgrade prints a builder's left line for a start the stop cut off, and the case dumps its logs when it fails

`the builder cut off mid-restart is left with its resume hint, the tally counts it` (tests/upgrade_detached_test.sh:154) failed on main at f8f7cf4 (run 51808696767): want `1|upgrade stopped: 0 moved, 3 left (exit 143); not moved: b1 b2 conduct-e`, got `0|...` with the same last line.

Re-scoped 2026-12-25 from its builder's findings. The old premise was wrong: the hint is set in memory (internal/upgrade/record.go:105, from the Hint callback at cmd/swarm/upgrade.go:807) before the first ctrl+c (internal/upgradeone/one.go:285), so the test has no mark on disk to wait on, and a delay before it does not fail the case.

What the failed run shows: its last line is upgrade's own `upgrade stopped: ... (exit 143)`, so the run ended by itself and was not killed by the case's `kill -9` (the 30 s end-wait did not run out). The tally counts b1 as left, but the run printed no `b1: left on 0.21.0: ...` line. So, as the builder suspected, `w.live()` (cmd/swarm/upgrade.go:727) can drop the killed start's result once the stop's context is cancelled, and the per-agent left line goes with it.

Fix it in the Go:
- Every agent the tally counts as left gets its left line, with its resume hint when one was recorded, even when its start's result arrives after the stop's context is cancelled, or never arrives.
- Add a Go test in cmd/swarm that cancels the stop's context while one start is in flight, and checks that the left line is printed for that agent.

In the shell case, on a FAIL print the upgrade's log and herdr's call log to stderr, so a later failure shows its cause.

**Done when:**
- The Go test fails without the fix (the PR quotes its FAIL line) and passes with it.
- tests/upgrade_detached_test.sh passes 15 runs in a row with `make test TESTS=tests/upgrade_detached_test.sh JOBS=1` (it is SLOW), and the PR quotes the count.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass, and the diff run passes with no allow entry.
