---
kind: code
status: ready
depends_on: []
touches: ["internal/usage/usage.go:Warn", "internal/usage/usage_test.go:Warn's usage-at cases", "tests/usage_estimate_test.sh:the malformed-reading cases", "tests/diff_fixtures_usage.sh"]
estimate_lines: 40
easy: true
fix: true
---

# usage.Warn floors the time it writes to usage-at, so a poll just after never reads as earlier

`a malformed reading: a poll past it warns again` (tests/usage_estimate_test.sh:139) failed on main twice on board-only commits: d20bd34 (run 51664777740) and c3c81d6 (run 51697589640). It also failed in a merge queue run for #2836. Each passed on rerun.

The builder found the cause (re-scope, 2026-12-25). The poll helper already runs every poll with `SWARM_USAGE_EVERY=0` (tests/usage_estimate_test.sh:62), so the test is not the fault. `usage.Warn` (internal/usage/usage.go:197) skips its read when `now - t < a.Every`, where `t` is usage-at. It writes usage-at as `fixed(now, 0)` (:207), which rounds to the nearest whole second. A poll in the second half of a second stores a time up to 0.5 s in the future. The next poll a few hundred ms later then sees `now - t < 0`, which is below an Every of 0, so it returns without warning. Whether it fails depends on where in the second each poll lands.

Write usage-at as `fixed(math.Floor(now), 0)`, so `now - t` is never negative. Change nothing else in Warn. If the diff run shows the changed bytes of usage-at, add the stage allow entry `scripts/allow/stage-<n>/usage-estimate-flake.md` for them (n from scripts/stage-from.txt) and list it in touches.

**Done when:**
- A Go test in internal/usage: Warn called at `now = N + 0.9` and then at `now = N + 0.95` with Every 0 warns both times. With `fixed(now, 0)` restored, the second call returns nothing, and the PR quotes that FAIL line.
- tests/usage_estimate_test.sh passes 20 runs in a row. The PR quotes the count.
- go test ./internal/usage/ and scripts/select-tests.sh --run pass, and the diff run passes with the allow entry if one is needed.
