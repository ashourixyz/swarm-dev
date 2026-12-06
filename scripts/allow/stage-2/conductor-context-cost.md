---
story: conductor-context-cost
pr: 1404
kind: stage
---

# config lists wake_action_floor

The new setting `wake_action_floor` (bin/settings/315-wake_action_floor) is a config key, off by default.
`swarm.sh config` prints each setting in its file's order, so it prints one more line, after plan_parallel.

## config stdout

```diff
 plan_parallel = 3    (default)
+wake_action_floor = off    (default)
```
