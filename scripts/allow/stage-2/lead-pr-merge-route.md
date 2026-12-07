---
story: lead-pr-merge-route
pr: 1415
kind: fix
---

# merge --lead gives a PR outside any story a merge route for the lead

swarm.sh's usage gains one line for `swarm.sh merge --lead [--head <sha>] <pr-url>`, the new route for a
green PR the lead opened that no story or epic lists. No other fixture runs merge with --lead or with a
bad flag, so usage is the one fixture whose output changes.

## usage stdout

```diff
+#   swarm.sh merge --lead [--head <sha>] <pr-url>           merge a green PR the lead opened that no story or epic lists, under merge = agent alone, as the lead's own: held as a story PR is for a protected path and dropped base lines, and as a board PR is for a costs: line; refused when it is on a story/<slug> branch, or when its base has code its head lacks; it waits for CI on the merge commit, with no reconcile
```
