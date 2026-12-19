---
story: tidy-switch
kind: stage
---

# tidy runs in Go

Every form of tidy now runs in the binary, and tidy's bash is gone.
Every tidy fixture that runs tidy through swarm.sh is the same on both trees, with no hunk here.
The one difference is fx_tidy_worktrees_body, which runs the binary's tidy --yes alone.
A tree without bin/ported/tidy runs no tidy there and only prints the fixture's line, as its header says.
So against such a tree the body's run is all new: it removes the worktree gone, and makes the calls bash's tidy --yes makes in fx_tidy_worktrees_yes, which is the same on both trees.
stdout, stderr and exit are the same.

## tidy_worktrees_body files

```diff
^
+deleted <root>/proj-wt/gone/.gitignore
+deleted <root>/proj-wt/gone/big.bin
+deleted <root>/proj-wt/gone/docs/stories/aboard.md
```

## tidy_worktrees_body calls:fg

```diff
^
+herdr agent list
+herdr pane list
+herdr pane list
+gh pr list -R <root>/proj.git --state open --limit 1000 --json headRefName --jq .\[\].headRefName
```
