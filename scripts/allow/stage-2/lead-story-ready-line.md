---
story: lead-story-ready-line
pr: 1802
kind: fix
---

# next names a ready lead story and the epics it holds

next's front lines gain a `lead <slug> is ready and holds <epics>` line for each ready lead story that holds an epic open.
On the next_board fixture, lead-step is ready in e-core, and e-wait depends on e-core, so it holds both.

## next_board stdout

```diff
 conduct e-core
 conduct e-split-a
+lead lead-step is ready and holds e-core e-wait, exit: do its steps, then swarm.sh finish lead-step
```
