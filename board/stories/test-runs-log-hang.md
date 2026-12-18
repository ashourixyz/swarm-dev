---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/test_runs_log_test.sh, scripts/test.sh:test-runs log start and end lines]
estimate_lines: 40
easy: false
---

# tests/test_runs_log_test.sh finishes on every run

tests/test_runs_log_test.sh hung in CI on main at 4afab44, in test-shard (13), at about 2026-12-18 01:24Z, and was cut at the 600 s timeout. Its last output was the check "the next run writes one end line for the KILLed run" (tests/test_runs_log_test.sh:91), so the hang is in a later case or in the EXIT trap's cleanup (:20: it touches the go files, runs a bare `wait`, then stop_test_group). Later runs on main passed, so it's a flake. Each hang fails a shard and holds the merges behind it until someone reruns it.

Find the hang. These are the places it could be:
- until_held (:123-132) gives up after 10 s, so it can't hang by itself. But a held run whose go file never appears, or a `wait "${held_pids[@]}"` (:156) on a run that's still blocked, never returns.
- The bare `wait` in the EXIT trap waits on every child, including one stuck in scripts/test.sh's start-line read under load.
- scripts/test.sh itself can block, on its own lock or mark, while two runs start together against 30 stale marks (:144-157).

The PR names the line that hung, from a reproduction (for example a run under heavy load or with a sleep injected), and quotes it. If the cause is in scripts/test.sh and not in the test, fix scripts/test.sh. Give every wait in the test a bound, so a hang fails with a FAIL line in seconds and doesn't run to CI's timeout. #1012 is the earlier fix to this test's EXIT-trap cleanup: keep what it fixed.

**Done when:**
- The PR names the hang's cause and quotes the line that had it.
- A 30-run loop of `make test TESTS=tests/test_runs_log_test.sh` passes on macOS (the builder's machine) and on Linux (CI, or a dispatched run), and the PR quotes both counts.
- With the fix reverted in a worktree copy without .git, the reproduction hangs or fails, and the PR quotes the line it shows.
- shellcheck, make check and scripts/select-tests.sh --run pass.
