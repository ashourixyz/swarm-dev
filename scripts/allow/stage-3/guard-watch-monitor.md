---
story: guard-watch-monitor
pr: 2495
kind: fix
---

# The guard refuses an agent's gh pr checks watch behind timeout

The guard's gh pr checks loop rule once read only a bare gh, so an agent's `timeout 1200 gh pr checks 1 --watch` passed.
Now the rule reads past env, timeout, nohup, time or exec before gh, so the call is refused as a gh pr checks loop, with its incident line.
fx_guard_agent_checks_timeout (tests/diff_fixtures_guard.sh, added by pg-guard-fixtures) shows it against the stage's from tag.

## guard_agent_checks_timeout stderr

```diff
^
+merge-guard: blocked (gh pr checks loop). Wait on CI with `swarm.sh wait-pr <PR URL>` in the background: it exits on red, on a conflict and at a deadline.
```

## guard_agent_checks_timeout exit

```diff
-0
+2
```

## guard_agent_checks_timeout files

```diff
^
+written <root>/proj/.swarm/events.tsv
```

## guard_agent_checks_timeout file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	incident	-	-	guard-blocked: gh pr checks loop ~~ slug=x role=code version=<version>
```
