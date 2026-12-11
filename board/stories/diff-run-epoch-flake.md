---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/diff_fixtures_status.sh, tests/diff_run.sh:normalize]
estimate_lines: 40
easy: true
---

# diff_run_test.sh's fx_test_running_lead fixture no longer differs by one epoch second

tests/diff_run_test.sh failed test-shard 5 twice on https://github.com/ashourixyz/swarm-dev/pull/1823 (head ac2393e1) because fx_test_running_lead's two runs differed by one epoch second; it timed out the same shard on https://github.com/ashourixyz/swarm-dev/pull/1838, and the merge queue requeued https://github.com/ashourixyz/swarm-dev/pull/1805 on a diff_run_test.sh flake. It is also the file builders' local runs killed most at the 600 s limit this release (61 times).

Find the field in fx_test_running_lead that carries the run's current time (or an age computed from it), and either pin the clock for both trees in the fixture or have diff_run.sh's normalize replace that field, so a second's drift between the two runs is not a difference.

**Done when:**
- fx_test_running_lead gives the same output for both trees when the runs start a second or more apart (prove it with a sleep between them in a test).
- A real difference in the fixture's output still fails the run.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
