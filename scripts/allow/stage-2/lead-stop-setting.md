---
story: lead-stop-setting
pr: 1319
kind: fix
---

# the lead's Stop hook keeps the step it read

With `lead_stop` on, which is the default, `hooks/lead-stop.sh` keeps the step it read in `.swarm/lead/stop-step`, and reuses it for 60 seconds.
The file holds only the step's line, so both lead-stop fixtures write it, with the line `next` named.
Its time is the read's start, which the differential run does not compare.
The fixtures are in tests/diff_fixtures_hooks.sh.

## hook_stop_none files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/lead/stop-step
```

## hook_stop_none file:<root>/proj/.swarm/lead/stop-step

```diff
^
+done
```

## hook_stop_step files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/lead/stop-step
```

## hook_stop_step file:<root>/proj/.swarm/lead/stop-step

```diff
^
+story a-story
```
