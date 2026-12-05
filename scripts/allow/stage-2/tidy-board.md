---
story: tidy-board
pr: 1312
kind: stage
---

# tidy --board lists stale stories and epics for the retro

The usage text gains a line for `tidy --board`, which lists the stories and epics for the lead to go through with the user.
No fixture runs `tidy`, so the new usage line is the only difference.

## usage stdout

```diff
 #   swarm.sh tidy [--yes]                                   list, and with --yes close, empty panes and retired agents' panes; then list, and with --yes remove (git worktree remove, then prune), the worktrees under <repo>-wt/ whose story is off the board, with no herdr pane in them, no open PR on their branch, nothing uncommitted and HEAD on origin (origin/<branch> or the base), saying why it keeps each other one; local branches stay
+#   swarm.sh tidy --board                                   list, changing nothing and with no gh call, the stories and epics to go through with the user, one line each with its reasons and the day git last changed it: a later or blocked story unchanged for TIDY_BOARD_DAYS (30), a story whose epic: is off the board, a story whose depends_on is neither on the board nor in its git history, and an active epic whose stories have all left the board
```
