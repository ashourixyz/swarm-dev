---
story: top-rung-since-go
kind: stage
---

# _top-rung-since runs in the binary

`_top-rung-since` gains its marker (bin/ported/_top-rung-since), so fx_top_rung_since_body now runs the binary's entry.
A tree without the marker runs nothing there, so the base printed no line.
fx_ladder_reads, which runs `_top-rung-since` through swarm.sh on both trees, is the same.

## top_rung_since_body stdout

```diff
^
+_top-rung-since b1: as wanted exit=0
```
