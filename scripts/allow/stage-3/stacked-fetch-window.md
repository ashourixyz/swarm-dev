---
story: stacked-fetch-window
kind: fix
---

# A stacked child whose fetch ran out of status's time says so

When status's window cuts the child's own fetch and the repo has no `origin/story/<child>` from an earlier fetch, the Stacked line names the time limit, where it read `could not check`.
Both fixtures cut the child's fetch in a repo with no such ref.

## stacked_git_cut stdout

```diff
-  child: could not check story/child on origin
+  child: could not fetch story/child in status's time
```

## stacked_git_late_ls_remote stdout

```diff
-  child: could not check story/child on origin
+  child: could not fetch story/child in status's time
```
