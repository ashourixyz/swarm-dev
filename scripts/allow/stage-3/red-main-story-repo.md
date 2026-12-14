---
story: red-main-story-repo
kind: fix
---

# usage says drop takes an unstarted fix-main story

bin/swarm.sh's usage line for `drop` now says it also takes a fix-main story that no build has started off the board.
No other fixture's output changes: each fixture's board is in its project's repo, where fix_main writes the `repo:` line as before, and no fixture drops a fix-main story.

## usage stdout

```diff
-#   swarm.sh drop <slug> <reason>                           take an escalated story off the board; the lead commits that in a board PR
+#   swarm.sh drop <slug> <reason>                           take an escalated story off the board, which the lead commits in a board PR, or a fix-main story no build has started
```
