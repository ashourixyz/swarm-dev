---
story: ladder-step-switch
kind: stage
---

# _ladder-step runs in Go

`swarm.sh _ladder-step` now runs in the binary, and close, tell and the red scan run it in process in place of the bridge.
The step-up it starts is the same `swarm.sh _step-up`, its bash started by its path on PATH as bash's `"${BASH}"` started it, so every ladder, tell, close, watch and wait fixture prints, exits, writes and calls what it did, but for the one here.

- ladder_step_body runs the binary's `_ladder-step` alone, and only on a tree with bin/ported/_ladder-step.
  On a tree without it, it runs nothing, as tests/diff_fixtures_ladder.sh's lf_body says, so against such a tree its one line is new.

## ladder_step_body stdout

```diff
^
+_ladder-step b1: exit=1
```
