---
story: next-epic-order-idle
pr: 1948
kind: fix
---

# The idle check reads each epic's board state, so an unreadable one now fails it

next's idle check gained an epic order-only line, and to write it the check reads each epic's front matter through its board-state file.
The lead_queue_idle_fails fixture makes epic e's board-state file a folder, so that read now fails, and wait --lead warns that the idle check failed and keeps the idle: lines the last poll saw.
Before this PR the check read no epic's state, so the fixture's run printed no warning.
The fixture came later, in https://github.com/ashourixyz/swarm-dev/pull/1968, so this PR's own run never saw it.
The hunk is tests/diff_run.sh --draft's, run on this PR's merge commit against its parent, and the stage run from v0.45.0 to v0.47.2 shows the same one.

## lead_queue_idle_fails stderr

```diff
^
+warning: the idle check failed (touches_rows.py --idle); the idle: lines the last poll saw stand
```
