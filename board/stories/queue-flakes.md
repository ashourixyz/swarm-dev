---
kind: code
status: ready
port: true
depends_on: []
touches: [cmd/swarm/signals_test.go:TestFrameStopEndsAnOwnStopsTree, tests/wait_lead_test.sh:what lands between two runs]
estimate_lines: 60
easy: true
---

# Tests-only: two tests that drop good PRs from the merge queue pass on a busy machine

Needs nothing. Each failed once in the merge queue on 2026-12-29, on a PR that cannot have broken it, and each cost every PR behind it a new round of checks:

- `TestFrameStopEndsAnOwnStopsTree/frame-stop-tree`, on macOS (run 52600332914, #3093): "the child ended exit status 1, stderr "", want exit 7". The test's own comment says it goes red when the entry's processes end before the entry has the signal. Find which it is: a race in the test, or one in the stop code a user could hit. If it is the code, stop and say so in the PR; that is a story of its own.
- `tests/wait_lead_test.sh`, "an item that appears between two runs wakes the second at once" (run 52592628777, #3085, a board-only PR): `returned 5` gives a loaded runner 5 seconds, and the next check then passed, so the right item was printed late.

Reproduce each first, with at most 4 load loops and only for the timed run. Wait on the event where one exists; loosen no bound a test exists to check, and add no retry.

**Done when:**
- The PR quotes each failure reproduced on the base, or says after 40 loaded runs that it did not fail, and why the change still removes the cause.
- Each test passes 40 of 40 under the same load, the Go one with `-race` too, and each still goes red when what it guards is broken.
- No file but tests changes, besides this story's own file.
