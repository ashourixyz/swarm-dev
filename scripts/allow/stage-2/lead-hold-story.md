---
story: lead-hold-story
pr: 1776
kind: fix
---

# usage names the lead's hold

bin/swarm.sh's usage gains two lines after the conductor's `hold`: `hold --lead <slug> <why>`, the lead's hold, and `hold --release <slug>`, which lifts it.
No other fixture's output changes: with no lead hold in events.tsv, next, status and unblock --startable print what they did.

## usage stdout

```diff
 #   swarm.sh hold <slug> <why>                              log that a conductor held a ready story back this wave, and why (what it clashes with and the shared files, or the other reason), as a hold line with outcome ok (<why>); refused for a story whose PR was closed unmerged, which is the lead's
+#   swarm.sh hold --lead <slug> <why>                       the lead's hold: keep a story on the board out of unblock --startable, story, restart and step-up until hold --release, logged as a hold line with outcome lead (<why>); a close of its builder counts no attempt and starts no step-up, and next and status list it as a lead-hold: line
+#   swarm.sh hold --release <slug>                          lift the lead's hold on a story, logged as a hold line with outcome released; refused for a story under none
```
