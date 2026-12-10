---
story: step-cache
pr: 1735
kind: fix
---

# _step keeps its answer in .swarm/step-cache

The lead's stop hook runs `swarm.sh _step`, which is now the binary's `_step` entry.
It keeps the step it worked out in `.swarm/step-cache`: the key, the time its run ended and the step's two lines.
`tests/diff_run.sh` masks the key as `<key>` and the time as `<ns>`.

## hook_stop_none files

```diff
 written <root>/proj/.swarm/lead/stop-step
+written <root>/proj/.swarm/step-cache
```

## hook_stop_none file:<root>/proj/.swarm/step-cache

```diff
^
+<key>
+<ns>
+done
+nothing is open; start the next epic with /epic <title>
```

## hook_stop_step files

```diff
 written <root>/proj/.swarm/lead/stop-step
+written <root>/proj/.swarm/step-cache
```

## hook_stop_step file:<root>/proj/.swarm/step-cache

```diff
^
+<key>
+<ns>
+story a-story
+a-story is ready and belongs to no epic
```
