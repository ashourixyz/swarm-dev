---
story: tidy-ended-trees
kind: stage
---

# usage names the local branches tidy --yes deletes

`swarm.sh tidy --yes` now deletes the local branch of a board or release worktree it removes because its PR ended, so swarm.sh's usage no longer says that every local branch stays.
The fixture is `usage`.

## usage stdout

```diff
-#   swarm.sh tidy [--yes]                                   list, and with --yes close, empty panes and retired agents' panes; then list, and with --yes remove (git worktree remove, then prune), the worktrees under <repo>-wt/ whose story is off the board, with no herdr pane in them, no open PR on their branch, nothing uncommitted and HEAD on origin (origin/<branch> or the base), saying why it keeps each other one; local branches stay
+#   swarm.sh tidy [--yes]                                   list, and with --yes close, empty panes and retired agents' panes; then list, and with --yes remove (git worktree remove, then prune), the worktrees under <repo>-wt/ whose story is off the board, with no herdr pane in them, no open PR on their branch, nothing uncommitted and HEAD on origin (origin/<branch> or the base), saying why it keeps each other one; local branches stay, but for an ended board or release PR's (.swarm/pr-ends.tsv)
```
