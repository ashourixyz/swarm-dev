---
story: tidy-keeps-new-board
pr: 2419
kind: fix
---

# tidy keeps a board-pr worktree whose PR is not opened yet

tidy removed a board-pr worktree that board-pr start had just made: its board/<name> branch sat at origin's base with nothing pushed, so it read as clean and on origin.
Now a worktree on a board/<name> branch with no origin/board/<name> ref is kept, saying its board PR is not opened yet, before tidy reads herdr's panes or the open PRs.
In fx_tidy_worktrees and fx_tidy_worktrees_yes (close-tidy-fixtures, added after this fix), bprnew is such a worktree with a pane open in it, so the tag kept it for the pane and names that reason instead.

## tidy_worktrees stdout

```diff
-  keep    bprnew  pane w:4 is open in it
+  keep    bprnew  its board PR is not opened yet
```

## tidy_worktrees_yes stdout

```diff
-  keep    bprnew  pane w:4 is open in it
+  keep    bprnew  its board PR is not opened yet
```
