---
story: frame-go-wire
kind: stage
---

# version no longer reads SWARM_SLEEP_SCALE

`bin/swarm.sh` checked `SWARM_SLEEP_SCALE`, a scale tests set for waits, before any command, `version` included.
The binary checks it now, as it builds the frame of a command that needs a project.
`version` needs none and waits on nothing the scale changes, so with a bad scale it prints its line and exits 0.

## frame_stops stdout

```diff
 == in none: SWARM_SLEEP_SCALE=0 SWARM_LATEST_URL=file://<root>/gone bash <tree>/bin/swarm.sh version
-exit 1
+swarm-dev <version>
+exit 0
```

## frame_stops stderr

```diff
-swarm: SWARM_SLEEP_SCALE: '0' is not a number of at least 0.001
```
