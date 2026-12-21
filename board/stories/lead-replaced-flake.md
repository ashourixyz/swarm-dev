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

**The cause, traced on 2026-12-21** by port-reconcile's review-mark-go builder on a copy without .git: the USR1 lands while the earlier run is inside `lead_bases > /dev/null` (lead_wake, bin/lib/lifecycle.sh). bash runs the trap with that redirect still on fd 1, so lead_signal's replaced: line goes to /dev/null, and the run then exits 143. The trap's stack was lead_signal, lead_exchange, lead_bases, lead_wake, lead_poll, wait_lead, with LEAD_ENDED unset. `open_story_prs > "${LEAD_PRS}.new"` and `resend_pass >/dev/null 2>&1` open the same window. Plain main failed 1 in 14 local runs at a load of about 10.5. The suggested fix: lead_traps saves the real stdout once (for example `exec 7>&1`), and lead_signal writes the replaced: line to that fd. Check the same for every line lead_signal and lead_exit write. A test can hold the race by sending USR1 while a stand-in for lead_bases sleeps with its stdout sent to /dev/null.

Confirm that cause, then make an earlier run that a newer one stops always print the replaced: line, or fix the test if it is the test's own setup that races. The likely spots are: the window before lead_traps sets the USR1 trap (the test may signal a run that has written .swarm/lead/pid but has not yet set its traps), a TERM sent to the group, and a read child that holds the trap back. Fix it where all callers route through. Do not just loosen the test.

This is the swarm's own loop (wait --lead), so it is loop: true. Name in the PR the port story that picks up this bash (port-lead-wait's lw-* stories), as AGENTS.md asks of a loop fix in place.

**Done when:**
- The PR names the cause, with the evidence: a log line, a trace, or a test that shows the race.
- The fix has a test that fails without it under load, for example the case run with a busy loop beside it or a delay put into the trap's setup. The PR quotes the FAIL line with the fix reverted, from a worktree copy without .git.
- tests/binary_dispatch_test.sh passes 20 times in a row locally (`make test TESTS=tests/binary_dispatch_test.sh` in a loop), and the PR quotes the count.
- shellcheck and scripts/select-tests.sh --run pass.
