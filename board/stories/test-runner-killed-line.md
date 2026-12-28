---
kind: code
status: ready
port: true
touches: [scripts/test.sh:the watchdog's end, tests/test_runner_test.sh:stop_case]
estimate_lines: 15
easy: true
---

# A stopped test run prints no "Killed: 9" line on macOS

tests/test_runner_test.sh fails on main on this Mac (b6b7ecd26, 2026-12-28), 2 checks of it, and passes in CI on Linux. A TERM to `make test` ends scripts/test.sh's watchdog with a KILL, and macOS's bash then prints `scripts/test.sh: line 141: <pid> Killed: 9 ( sleep "${limit}"; ...` on the run's output. The check allows only the first file's run line, so `xargs-phase` and `serial-phase` both go red. Builders see it as a failure of their own and stop to trace it.

Find which path ends the watchdog after the TERM (the job's own stop, or its trap), and keep bash from reporting that job there. The normal end of a file already hides it with `2>/dev/null` around its kill and wait. Keep the KILL to the watchdog's group: the comment above it says why a TERM was lost. Do not loosen the test's check.

**Done when:**
- `make test TESTS=tests/test_runner_test.sh` passes on macOS 10 runs out of 10, and the PR quotes the two FAIL lines on the base beside it.
- A TERM to make still leaves no process of the run within 10 s, and a file past TEST_FILE_TIMEOUT still ends as TIMEOUT: tests/test_runs_log_test.sh and the other tests of scripts/test.sh pass.
- tests/test_runner_test.sh has no check removed or loosened, and shellcheck over scripts/test.sh is clean.
