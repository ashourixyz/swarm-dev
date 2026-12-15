---
story: collect-exit-steps
pr: 2083
kind: fix
---

# next's reported-conductor lines name the report and swarm.sh close

`next`'s idle front line for a report the lead has not collected said `exit: collect it`, and conduct_ready's refusal said `collect it first`.
There is no collect command.
Both lines now name the report's path and end on `swarm.sh close <name>`, the command that collects it.

## next_report_reported stdout

```diff
-idle: conductor conduct-f has reported (<time>), exit: collect it
+idle: conductor conduct-f has reported (<time>), exit: read <root>/proj/.swarm/conduct-f.report.md and relay it, then swarm.sh close conduct-f
 wait conduct-e
 the conductor conduct-e is still working (it has not written its report)
-no conductor started: conduct-f has reported; collect it first
+no conductor started: conduct-f has reported; read <root>/proj/.swarm/conduct-f.report.md and relay it, then swarm.sh close conduct-f
```

## next_report_uncollected stdout

```diff
-idle: conductor conduct-f has reported (<time>), exit: collect it
+idle: conductor conduct-f has reported (<time>), exit: read <root>/proj/.swarm/conduct-f.report.md and relay it, then swarm.sh close conduct-f
 wait conduct-e
```

## next_step_collect stdout

```diff
 == next
-idle: conductor conduct-e1 has reported (<time>), exit: collect it
+idle: conductor conduct-e1 has reported (<time>), exit: read <root>/proj/.swarm/conduct-e1.report.md and relay it, then swarm.sh close conduct-e1
 collect conduct-e1
```

## next_step_built_stale stdout

```diff
 == next
-idle: conductor conduct-e1 has reported (<time>), exit: collect it
+idle: conductor conduct-e1 has reported (<time>), exit: read <root>/proj/.swarm/conduct-e1.report.md and relay it, then swarm.sh close conduct-e1
 conduct e1
```
