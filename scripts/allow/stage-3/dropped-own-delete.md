---
story: dropped-own-delete
kind: fix
---

# The dropped-lines check clears a base line inside code the PR's own commit deleted

In these fixtures the PR's own commit deletes `docs/stories/s.md`, main adds `fix: true` to it, and the PR's merge of main keeps the deletion.
With no story named, the check printed that line and exited 1.
Now it prints nothing and exits 0.

## dropped_no_story stdout

```diff
-ef33188 docs/stories/s.md: fix: true
```

## dropped_no_story exit

```diff
-1
+0
```

## dropped_entry_scan stdout

```diff
-ef33188 docs/stories/s.md: fix: true
```

## dropped_entry_scan exit

```diff
-1
+0
```
