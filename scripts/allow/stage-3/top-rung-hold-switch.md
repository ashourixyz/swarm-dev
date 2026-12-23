---
story: top-rung-hold-switch
kind: stage
---

# The top-rung hold runs in the binary

`_top-rung-hold` gains its marker (bin/ported/_top-rung-hold), so fx_top_rung_hold_body now runs the binary's entry (internal/leadblock's Hold).
A tree without the marker runs nothing there, so the base printed no line.
fx_top_rung_hold_refused, which runs `_top-rung-hold` through swarm.sh on both trees, and the tell fixtures that hold a story at the top rung are the same.

## top_rung_hold_body stdout

```diff
^
+_top-rung-hold b1: exit=1
```

## top_rung_hold_body stderr

```diff
^
+swarm: tell: b1 was not told: it is held for the lead already (escalated_from:); the lead decides it
```
