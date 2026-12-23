---
story: stepped-up-since-go
kind: stage
---

# _stepped-up-since runs in the binary

`_stepped-up-since` gains its marker (bin/ported/_stepped-up-since), so fx_stepped_up_since_body now runs the binary's entry.
A tree without the marker runs nothing there, so the base printed no line.
fx_close_stepped_up, whose close a step-up takes the place of, is the same on both trees.

## stepped_up_since_body stdout

```diff
^
+_stepped-up-since b1: exit=0
```
