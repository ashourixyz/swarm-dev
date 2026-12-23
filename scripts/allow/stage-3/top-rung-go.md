---
story: top-rung-go
kind: stage
---

# _top-rung runs in the binary

`_top-rung` gains its marker (bin/ported/_top-rung), so fx_top_rung_body now runs the binary's entry.
A tree without the marker runs nothing there, so the base printed no line.
fx_ladder_reads, which runs `_top-rung` through swarm.sh on both trees, is the same.

## top_rung_body stdout

```diff
^
+_top-rung b1: exit=0
```
