---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [bin/lib/lifecycle.sh:lead_lock, bin/lib/lifecycle.sh:lead_signal, tests/binary_dispatch_test.sh:wait --lead route replaced case]
estimate_lines: 80
easy: true
---

# A replaced wait --lead prints its replaced: line every time

tests/binary_dispatch_test.sh:717 ("wait --lead route: the earlier run is replaced: one replaced: line, exit 143") fails at random. #2627 (8822a59) added it.
On 2026-12-21 it failed main's CI at 1687e3d (run 50751365550, test-shard (12)), and the merge-queue run for #2618 on both test-shard (12) and macOS. A rerun of the same job on the same commit passed. Each failure is `want '143|replaced: a newer wait --lead watches now', got '143|'`: the earlier run exits 143, but its stdout is empty.

The earlier run gets lead_lock's USR1 (bin/lib/lifecycle.sh:2531), and lead_signal (:2497) is meant to print the replaced: line and exit 143. lead_lock sends a KILL 5 s later if the holder is still there (:2533). So a 143 with no line means the run ended on a TERM, or on USR1 before its trap was set, not through lead_signal. A loaded runner makes the window wider.

Find which. Then make an earlier run that a newer one stops always print the replaced: line, or fix the test if it is the test's own setup that races. The likely spots are: the window before lead_traps sets the USR1 trap (the test may signal a run that has written .swarm/lead/pid but has not yet set its traps), a TERM sent to the group, and a read child that holds the trap back. Fix it where all callers route through. Do not just loosen the test.

This is the swarm's own loop (wait --lead), so it is loop: true. Name in the PR the port story that picks up this bash (port-lead-wait's lw-* stories), as AGENTS.md asks of a loop fix in place.

**Done when:**
- The PR names the cause, with the evidence: a log line, a trace, or a test that shows the race.
- The fix has a test that fails without it under load, for example the case run with a busy loop beside it or a delay put into the trap's setup. The PR quotes the FAIL line with the fix reverted, from a worktree copy without .git.
- tests/binary_dispatch_test.sh passes 20 times in a row locally (`make test TESTS=tests/binary_dispatch_test.sh` in a loop), and the PR quotes the count.
- shellcheck and scripts/select-tests.sh --run pass.
