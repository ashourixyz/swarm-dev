---
story: load-aware-starts
pr: 1443
kind: stage
---

# config prints the new max_load setting

The story adds `max_load`, a load average per core over which `story --strict` holds a new build.
It is a new setting file, `bin/settings/315-max_load`, so `swarm.sh config` prints one more line, between `plan_parallel` and `stack_on_clash`.
Its default is `off`, so nothing else the fixtures run changes.

## config stdout

```diff
 plan_parallel = 3    (default)
+max_load = off    (default)
 stack_on_clash = off    (default)
```
