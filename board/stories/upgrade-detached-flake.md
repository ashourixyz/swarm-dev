---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [tests/upgrade_detached_test.sh]
estimate_lines: 80
easy: false
---

# tests/upgrade_detached_test.sh's time-limit cases fail now and then in the merge queue

On 2026-12-09 this file failed test-shard (12) in the merge queue twice in an hour, on two PRs that do not touch upgrade: https://github.com/ashourixyz/swarm-dev/pull/1639 (run 48234774522) and https://github.com/ashourixyz/swarm-dev/pull/1653 (run 48243013384). main passes it. The first run's FAIL lines:

```
FAIL tests/upgrade_detached_test.sh 159s
FAIL a start that hangs past the run's end is cut off there: the run ends within its end and a few seconds: want '1|yes|||yes', got '1|yes|118678 118883 119189 119190 121415 122002 122018 182016|122018|no, 68s'
FAIL its last line says it reached its time limit and names the agents it had not moved: want 'upgrade stopped (time limit): 0 moved, 3 left (exit 1); not moved: b1 b2 conduct-e', got 'will move: conduct-e b1 b2'
FAIL b1, cut off mid-restart, is left with how to resume it; the conductor is told to carry on; the project is let go: want '1|1|no|no', got '0|0|yes|yes'
FAIL a second upgrade after the time limit starts at once: want '0|0|yes', got '0|1|no, got: swarm.sh upgrade already runs here (pid 118678, log /tmp/tmp.vbFChtpaFs/tmp.7y6oo0/tmp.s0bTNSgu0k/my proj/.swarm/upgrade-0.40.0.log); this one started nothin
```

The cases that fail are the time-limit ones: a hung start cut off at the run's end, the last line naming the agents not moved, the cut-off agent's resume line, and a second upgrade starting at once after the limit. Each reads as the upgrade run still going (or still holding its pid) when the test checks, so the test's wait for the run to end is likely shorter than the run takes on a loaded runner.

Find what the test waits on, and make it wait for the run's own end (its pid gone, or its log's last line) rather than a fixed time, without lengthening the upgrade's own time limit or loosening what each case checks.

**Done when:**
- The cause is named in the PR with the evidence.
- The file passes under load (at most 4 CPUs, with another make test running) in enough runs to have shown the failure before; the PR quotes both counts.
- The fix proved on a worktree copy without .git: with it removed, the loop shows the failure again; the PR quotes the FAIL lines.
- scripts/select-tests.sh --run passes.
