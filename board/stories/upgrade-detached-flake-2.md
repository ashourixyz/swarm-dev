---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/upgrade_detached_test.sh, bin/lib/lifecycle.sh:upgrade_wait_work]
estimate_lines: 80
easy: false
---

# upgrade_detached_test.sh's time-limit cases still flake after the first fix

https://github.com/ashourixyz/swarm-dev/pull/1662 made the run stop at its time limit when its alarm's USR1 is lost, and the test passed 7 CI runs in a row after it. It then failed twice more on 2026-12-09: on the release PR https://github.com/ashourixyz/swarm-dev/pull/1664 (run 48270554269, job 148187013556, test-shard (12)) and on main's push run for the release merge e05c10a.

```
FAIL a start that hangs past the run's end is cut off there: the run ends within its end and a few seconds: want '1|yes|||yes', got '1|yes|113200 113417 113704 113706 115860 116361 116392 182082|116392|no, 71s'
FAIL its last line says it reached its time limit and names the agents it had not moved: want 'upgrade stopped (time limit): 0 moved, 3 left (exit 1); not moved: b1 b2 conduct-e', got 'will move: conduct-e b1 b2'
```

The run still went on for 71 s past its limit, with processes of the run alive (the pid list), and its log never reached the time-limit line. Find what keeps it running on a loaded runner after 1662's change: a round that blocks in a call that ignores the clock, a child that holds the run open, or the test's own wait. Then make the run end at its limit, or the test wait for the run's real end, whichever the evidence shows. Do not raise the upgrade's time limit or loosen what a case checks.

This changes only `tests/` and, if the cause is in the run, `bin/lib/lifecycle.sh`; a `fix: true` story ships as a patch, v0.41.1.

**Done when:**
- The cause is named in the PR, with the evidence from a reproduction.
- The file passes under load (at most 4 CPUs, another make test running beside it) in enough runs to have shown the failure before the fix; the PR quotes both counts.
- The fix proved on a worktree copy without .git: with it removed, the loop fails again; the PR quotes the FAIL lines.
- scripts/select-tests.sh --run passes.
