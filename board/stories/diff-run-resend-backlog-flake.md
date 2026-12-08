---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [tests/diff_fixtures_*.sh:fx_restart_took_none, tests/diff_run.sh:masks, tests/diff_run_test.sh:two copies compare clean]
estimate_lines: 80
easy: false
---

# diff_run's compare flake: the restart_took_none fixture leaks a real commit hash

The resend_backlog cause this story first named was already fixed by https://github.com/ashourixyz/swarm-dev/pull/1620 (merged before this build started): its stub ps now hides every swarm.sh line. Check that once (the failing run's head a10e437 predates it) and say so in the PR; do not change resend_backlog.

The flake has a third cause. The merge-queue run for https://github.com/ashourixyz/swarm-dev/pull/1634 (run 48171219162, job 147849415296, diff-run-shard (3), head ec4d56d) failed with:

```
DIFF restart_took_none file:<root>/proj/.swarm/briefs/s1.md
@@ -68,7 +68,7 @@
-### The diff since 518c03a1fc89ee2d00cd3e8df242a33a0baf962c, committed or not, ...
+### The diff since 204891e108ace7ee18d429e82986f55d478d403a, committed or not, ...
DIFF restart_took_none calls:fg
```

The brief restart writes names a real commit hash (its base), which differs between the two trees, and the herdr prompt that carries the brief differs with it. It passed in the other 11 recent diff-run runs, so something makes the hash differ only sometimes. Find what (the fixture's project setup, which commit it resolves as the base, or a mask diff_run applies only in some cases), and make the fixture's output the same on both trees. Mask a commit hash only if the fixture cannot pin it, and never loosen the compare for other fixtures.

**Done when:**
- The cause is named in the PR with the evidence.
- A loop of the restart_took_none fixture through tests/diff_run.sh, head against head, at most 4 CPUs, shows no difference in enough runs to have shown it before the fix; the PR quotes both counts.
- The fix proved on a worktree copy without .git: with it removed, the loop shows the difference again; the PR quotes the FAIL lines.
- scripts/select-tests.sh --run passes.
