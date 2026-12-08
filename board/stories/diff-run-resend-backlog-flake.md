---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [tests/diff_fixtures_*.sh:fx_resend_backlog, tests/diff_run_test.sh:two copies compare clean]
estimate_lines: 80
easy: false
---

# diff_run's "two copies compare clean" still fails now and then, on the resend_backlog fixture

https://github.com/ashourixyz/swarm-dev/pull/1630 fixed the hook_idle_stale cause of this flake. It still fails after that fix: the merge-queue run for https://github.com/ashourixyz/swarm-dev/pull/1461 (run 48164038013, job 147827609418, test-shard (3)), whose head ea03aea contains 1630's merge commit 5997cc8, failed with:

```
FAIL two copies compare clean: exit 1, not 0
  | MISSING resend_backlog (a): no call 'herdr agent read w:p1' in calls:fg or a step
  | MISSING resend_backlog (a): no call 'herdr pane send-keys w:p1' in calls:fg or a step
  | MISSING resend_backlog (b): no call 'herdr agent read w:p1' in calls:fg or a step
  | MISSING resend_backlog (b): no call 'herdr pane send-keys w:p1' in calls:fg or a step
```

Both trees missed the same two calls, so the fixture's run, not a change between trees, is what varies: find what in fx_resend_backlog (its timing, a wait, a background step or the herdr stub's state) lets the command finish without those calls, and make the fixture deterministic. Do not loosen the compare or drop the expected calls.

**Done when:**
- The cause is named in the PR with the evidence, and the fixture no longer depends on it.
- A loop of the resend_backlog fixture under load (at most 4 CPUs, as AGENTS.md says), enough runs to have shown the miss before the fix, shows none after it; the PR quotes both counts.
- The fix proved on a worktree copy without .git: with it removed, the loop shows the miss again; the PR quotes the FAIL lines.
- scripts/select-tests.sh --run passes.
