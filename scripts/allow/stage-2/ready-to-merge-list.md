---
story: ready-to-merge-list
pr: 1433
kind: stage
---

# usage names swarm.sh stalls --ready

The story adds `swarm.sh stalls --ready`, which lists the open story PRs that passed review on their head and wait only on a merge, with who merges each.
swarm.sh's usage gains its line after the `stalls` line.

## usage stdout

```diff
 #   swarm.sh stalls                                         read-only, with no time limit: one line per stall, with its age and exit, in next's idle: and wait --lead's unmerged: forms: a ready story with no build past queue_minutes, a blocked story whose depends_on have all merged, a ready story whose PR's head passed review and nobody merged or handed on, and a conductor herdr shows idle with such ready stories; no line when nothing stalls
+#   swarm.sh stalls --ready                                 read-only: in place of the stalls, one line per open story PR whose review passed on its head and that waits only on a merge (ready or in review), with its head and who merges it: the swarm (merge = agent, or an HLD that grants merge) or the user and why
```
