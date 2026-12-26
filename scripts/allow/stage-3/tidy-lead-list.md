---
story: tidy-lead-list
kind: stage
---

# usage names plain tidy's superseded leads

Plain `swarm.sh tidy` ends with the processes that run under a superseded lead's Claude process, so swarm.sh's usage gains a line for it after `swarm.sh tidy [--yes]`'s.
The fixture is `usage`.

## usage stdout

```diff
 #   swarm.sh tidy [--yes]                                   list, and with --yes close, empty panes and retired agents' panes; then list, and with --yes remove (git worktree remove, then prune), the worktrees under <repo>-wt/ whose story is off the board, with no herdr pane in them, no open PR on their branch, nothing uncommitted and HEAD on origin (origin/<branch> or the base), saying why it keeps each other one; local branches stay
+#   swarm.sh tidy                                           without --yes, also list last, stopping none, what runs under each superseded lead's Claude process (.swarm/lead/leads.tsv, matched by pid and start): each wait --lead and watch with all under it as target, a running merge and any other process as keep, by pid and kind, never its command line; a process that may serve another session is shared, and nothing under it is listed
```
