---
story: tidy-worktrees
pr: 1307
kind: stage
---

# tidy also lists and removes worktrees whose story has left the board

The usage text's `tidy` line now says what its worktree half does: it lists, and with `--yes` removes, the worktrees under `<repo>-wt/` that hold nothing to lose.
No fixture runs `tidy` itself, so the usage line is the only difference.

## usage stdout

```diff
-#   swarm.sh tidy [--yes]                                   list, and with --yes close, empty panes and retired agents' panes
+#   swarm.sh tidy [--yes]                                   list, and with --yes close, empty panes and retired agents' panes; then list, and with --yes remove (git worktree remove, then prune), the worktrees under <repo>-wt/ whose story is off the board, with no herdr pane in them, no open PR on their branch, nothing uncommitted and HEAD on origin (origin/<branch> or the base), saying why it keeps each other one; local branches stay
```
